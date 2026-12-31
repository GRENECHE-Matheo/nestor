package hosting

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/cache"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

type (
	Spaces struct {
		db     *database.DB
		docker *dockerInternal.DockerClientService
		// What containers without a limit use, by container ID. Docker takes over a second to measure one, so changes
		// that follow each other reuse the measures.
		uses *cache.Cache[string, containerUse]
	}
)

const spaceSelection = "hosting_spaces.*, (SELECT COUNT(*) FROM hosting_space_projects WHERE space_id = hosting_spaces.id) AS project_count"

var (
	errSpaceNotFound = common.Classify(common.ErrNotFound, errors.New("hosting space not found"))
	errSpaceRevision = common.Classify(common.ErrConflict, errors.New("hosting space changed; refresh its revision and try again"))
	errSpaceNotEmpty = common.Classify(common.ErrConflict, errors.New("hosting space must be empty before archiving or deleting it"))
	errSpaceArchived = common.Classify(common.ErrConflict, errors.New("hosting space is archived; unarchive it before attaching a project"))
	errProjectLinked = common.Classify(common.ErrConflict, errors.New("project is already attached to another hosting space"))
)

func NewSpaces(db *database.DB, docker *dockerInternal.DockerClientService) *Spaces {
	return &Spaces{
		db: db, docker: docker,
		uses: &cache.Cache[string, containerUse]{Capacity: hostingInventoryLimit, TTL: hostingObservationMaxAge},
	}
}

func (s *Spaces) Create(ctx context.Context, request types.CreateHostingSpace, ownerID string) (types.HostingSpace, error) {
	input := types.CreateHostingSpace{ //exhaustruct:enforce
		Name:             request.Name,
		Description:      request.Description,
		Usage:            cmp.Or(request.Usage, "development"),
		CPUBudget:        request.CPUBudget,
		MemoryBudgetMiB:  request.MemoryBudgetMiB,
		StorageBudgetMiB: request.StorageBudgetMiB,
	}
	if err := validateSpace(input); err != nil {
		return types.HostingSpace{}, err
	}
	record := Space{ //exhaustruct:enforce
		BaseModel:        database.BaseModel{CreatedAt: time.Now().UTC(), UpdatedAt: nil, ID: ""},
		Name:             input.Name,
		Description:      input.Description,
		Usage:            input.Usage,
		OwnerID:          ownerID,
		Revision:         1,
		ArchivedAt:       nil,
		CPUBudget:        input.CPUBudget,
		MemoryBudgetMiB:  input.MemoryBudgetMiB,
		StorageBudgetMiB: input.StorageBudgetMiB,
		ProjectCount:     0,
		TrialEndsAt:      nil,
		TrialWarnAt:      nil,
		TrialEndedAt:     nil,
	}
	if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
		return types.HostingSpace{}, spaceNameError(s.db.DB, err)
	}
	return record.DTO(), nil
}

// spaceNameError says when a space could not be written because another one has its name.
func spaceNameError(db *gorm.DB, err error) error {
	if database.IsDuplicateKeyError(db, err) {
		return common.Classify(common.ErrConflict, &types.FieldError{Field: "name", Err: errors.New("hosting space name is already in use")})
	}
	return fmt.Errorf("write hosting space: %w", err)
}

func (s *Spaces) List(ctx context.Context, params pagination.Params, archived string) ([]types.HostingSpace, pagination.Response, error) {
	if err := validateSpacePagination(params); err != nil {
		return nil, pagination.Response{}, err
	}
	query := s.db.WithContext(ctx).Model(&Space{}).Select(spaceSelection).Order("hosting_spaces.name").Order("hosting_spaces.id")
	switch archived {
	case "", "false":
		query = query.Where("archived_at IS NULL")
	case "true":
		query = query.Where("archived_at IS NOT NULL")
	case "all":
	default:
		return nil, pagination.Response{}, common.Classify(common.ErrValidation, &types.FieldError{
			Field: "archived", Err: errors.New("archived must be false, true or all"),
		})
	}
	var records []Space
	page, err := pagination.PaginateAndSortDB(pagination.QueryParams{Params: params}, query, &records)
	if err != nil {
		return nil, pagination.Response{}, fmt.Errorf("list hosting spaces: %w", err)
	}
	spaces := make([]types.HostingSpace, 0, len(records))
	for _, record := range records {
		spaces = append(spaces, record.DTO())
	}
	return spaces, page, nil
}

func (s *Spaces) Get(ctx context.Context, id string) (types.HostingSpace, error) {
	record, err := loadSpace(s.db.WithContext(ctx), id)
	if err != nil {
		return types.HostingSpace{}, err
	}
	return record.DTO(), nil
}

func (s *Spaces) ListProjects(ctx context.Context, id string, params pagination.Params) ([]types.HostingSpaceProject, pagination.Response, error) {
	if err := validateSpacePagination(params); err != nil {
		return nil, pagination.Response{}, err
	}
	if _, err := loadSpace(s.db.WithContext(ctx), id); err != nil {
		return nil, pagination.Response{}, err
	}
	query := s.db.WithContext(ctx).Table("hosting_space_projects").
		Select("projects.id, projects.name, hosting_space_projects.attached_at").
		Joins("JOIN projects ON projects.id = hosting_space_projects.project_id").
		Where("hosting_space_projects.space_id = ?", id).
		Order("projects.name").Order("projects.id")
	var projects []types.HostingSpaceProject
	page, err := pagination.PaginateAndSortDB(pagination.QueryParams{Params: params}, query, &projects)
	if err != nil {
		return nil, pagination.Response{}, fmt.Errorf("list hosting space projects: %w", err)
	}
	return projects, page, nil
}

func (s *Spaces) Update(ctx context.Context, id string, request types.UpdateHostingSpace) (types.HostingSpace, error) {
	return s.mutate(ctx, id, request.Revision, func(tx *gorm.DB, _ Capacity, record Space) (bool, error) {
		input := types.CreateHostingSpace{ //exhaustruct:enforce
			Name:             kit.Ternary(request.Name != nil, kit.FromPtr(request.Name), record.Name),
			Description:      kit.Ternary(request.Description != nil, kit.FromPtr(request.Description), record.Description),
			Usage:            kit.Ternary(request.Usage != nil, kit.FromPtr(request.Usage), record.Usage),
			CPUBudget:        kit.Ternary(request.CPUBudget != nil, kit.FromPtr(request.CPUBudget), record.CPUBudget),
			MemoryBudgetMiB:  kit.Ternary(request.MemoryBudgetMiB != nil, kit.FromPtr(request.MemoryBudgetMiB), record.MemoryBudgetMiB),
			StorageBudgetMiB: kit.Ternary(request.StorageBudgetMiB != nil, kit.FromPtr(request.StorageBudgetMiB), record.StorageBudgetMiB),
		}
		if err := validateSpace(input); err != nil {
			return false, err
		}
		if input.Name == record.Name && input.Description == record.Description && input.Usage == record.Usage &&
			input.CPUBudget == record.CPUBudget && input.MemoryBudgetMiB == record.MemoryBudgetMiB && input.StorageBudgetMiB == record.StorageBudgetMiB {
			return false, nil
		}
		if input.CPUBudget != record.CPUBudget || input.MemoryBudgetMiB != record.MemoryBudgetMiB {
			reservation, reservationErr := loadReservation(tx, id)
			if reservationErr != nil {
				return false, reservationErr
			}
			if reservation != nil {
				return false, common.Classify(common.ErrConflict, errors.New("resize this space through its reservation before changing CPU or memory budgets"))
			}
		}
		err := tx.Model(&Space{}).Where("id = ?", id).Updates(map[string]any{
			"name": input.Name, "description": input.Description, "usage": input.Usage,
			"cpu_budget": input.CPUBudget, "memory_budget_mib": input.MemoryBudgetMiB, "storage_budget_mib": input.StorageBudgetMiB,
		}).Error
		if err != nil {
			return false, spaceNameError(tx, err)
		}
		return true, err
	})
}

func (s *Spaces) Attach(ctx context.Context, id, projectID string, revision int64) (types.HostingSpace, error) {
	return s.mutate(ctx, id, revision, func(tx *gorm.DB, _ Capacity, record Space) (bool, error) {
		if pendingErr := rejectPreparedApplication(tx.Where("project_id = ?", projectID)); pendingErr != nil {
			return false, pendingErr
		}
		if record.ArchivedAt != nil {
			return false, errSpaceArchived
		}
		reservation, reservationErr := loadReservation(tx, id)
		if reservationErr != nil {
			return false, reservationErr
		}
		if reservation != nil {
			return false, common.Classify(common.ErrConflict, errors.New("project attachment to a reserved space requires the future resource application workflow"))
		}
		var existing Membership
		err := tx.Where("project_id = ?", projectID).First(&existing).Error
		switch {
		case err == nil && existing.SpaceID == id:
			return false, nil
		case err == nil:
			return false, errProjectLinked
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return false, fmt.Errorf("read hosting project attachment: %w", err)
		}
		membership := Membership{ //exhaustruct:enforce
			ProjectID:      projectID,
			SpaceID:        id,
			AttachedAt:     time.Now().UTC(),
			CPUNano:        0,
			MemoryBytes:    0,
			Weight:         defaultAppWeight,
			PreviousLimits: map[string]ServiceLimits{},
			CopyOf:         "",
		}
		if createErr := tx.Create(&membership).Error; createErr != nil {
			if database.IsDuplicateKeyError(tx, createErr) {
				return false, errProjectLinked
			}
			if database.IsForeignKeyError(tx, createErr) {
				return false, common.ErrProjectNotFound
			}
			return false, fmt.Errorf("attach project to hosting space: %w", createErr)
		}
		return true, nil
	})
}

func (s *Spaces) Detach(ctx context.Context, id, projectID string, revision int64) (types.HostingSpace, error) {
	return s.mutate(ctx, id, revision, func(tx *gorm.DB, _ Capacity, _ Space) (bool, error) {
		if pendingErr := rejectPreparedApplication(tx.Where("project_id = ?", projectID)); pendingErr != nil {
			return false, pendingErr
		}
		result := tx.Where("space_id = ? AND project_id = ?", id, projectID).Delete(&Membership{})
		return result.RowsAffected > 0, result.Error
	})
}

func (s *Spaces) Archive(ctx context.Context, id string, revision int64) (types.HostingSpace, error) {
	return s.mutate(ctx, id, revision, func(tx *gorm.DB, capacity Capacity, record Space) (bool, error) {
		if record.ProjectCount > 0 {
			return false, errSpaceNotEmpty
		}
		if record.ArchivedAt != nil {
			return false, nil
		}
		if _, releaseErr := releaseReservation(tx, capacity, id); releaseErr != nil {
			return false, releaseErr
		}
		return true, tx.Model(&Space{}).Where("id = ?", id).Update("archived_at", time.Now().UTC()).Error
	})
}

func (s *Spaces) Unarchive(ctx context.Context, id string, revision int64) (types.HostingSpace, error) {
	return s.mutate(ctx, id, revision, func(tx *gorm.DB, _ Capacity, record Space) (bool, error) {
		if record.ArchivedAt == nil {
			return false, nil
		}
		return true, tx.Model(&Space{}).Where("id = ?", id).Update("archived_at", nil).Error
	})
}

func (s *Spaces) Delete(ctx context.Context, id string, revision int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		capacity, capacityErr := lockCapacity(tx)
		if capacityErr != nil {
			return capacityErr
		}
		record, err := lockSpace(tx, id, revision)
		if err != nil {
			return err
		}
		if pendingErr := rejectPreparedApplication(tx.Where("space_id = ?", id)); pendingErr != nil {
			return pendingErr
		}
		if record.ProjectCount > 0 {
			return errSpaceNotEmpty
		}
		if _, releaseErr := releaseReservation(tx, capacity, id); releaseErr != nil {
			return releaseErr
		}
		if deleteErr := tx.Where("id = ? AND revision = ?", id, revision).Delete(&Space{}).Error; deleteErr != nil {
			if database.IsForeignKeyError(tx, deleteErr) {
				return errSpaceNotEmpty
			}
			return fmt.Errorf("delete hosting space: %w", deleteErr)
		}
		return nil
	})
}

func (s *Spaces) mutate(ctx context.Context, id string, revision int64, change func(*gorm.DB, Capacity, Space) (bool, error)) (types.HostingSpace, error) {
	var result types.HostingSpace
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		capacity, capacityErr := lockCapacity(tx)
		if capacityErr != nil {
			return capacityErr
		}
		record, err := lockSpace(tx, id, revision)
		if err != nil {
			return err
		}
		if pendingErr := rejectPreparedApplication(tx.Where("space_id = ?", id)); pendingErr != nil {
			return pendingErr
		}
		changed, err := change(tx, capacity, record)
		if err != nil {
			return err
		}
		if changed {
			if advanceErr := advanceSpaceRevision(tx, id, revision); advanceErr != nil {
				return advanceErr
			}
		}
		current, err := loadSpace(tx, id)
		if err != nil {
			return err
		}
		result = current.DTO()
		return nil
	})
	return result, err
}

func advanceSpaceRevision(tx *gorm.DB, id string, revision int64) error {
	if revision == math.MaxInt64 {
		return common.Classify(common.ErrConflict, errors.New("hosting space revision limit reached"))
	}
	updated := tx.Model(&Space{}).Where("id = ? AND revision = ?", id, revision).Updates(map[string]any{
		"revision": revision + 1, "updated_at": time.Now().UTC(),
	})
	if updated.Error != nil {
		return fmt.Errorf("advance hosting space revision: %w", updated.Error)
	}
	if updated.RowsAffected != 1 {
		return errSpaceRevision
	}
	return nil
}

func lockSpace(tx *gorm.DB, id string, revision int64) (Space, error) {
	if revision < 1 {
		return Space{}, common.Classify(common.ErrValidation, &types.FieldError{Field: "revision", Err: errors.New("revision must be positive")})
	}
	// Write before reading: SQLite acquires its writer lock; PostgreSQL locks this row.
	locked := tx.Model(&Space{}).Where("id = ?", id).UpdateColumn("revision", gorm.Expr("revision"))
	if locked.Error != nil {
		return Space{}, fmt.Errorf("lock hosting space: %w", locked.Error)
	}
	if locked.RowsAffected != 1 {
		return Space{}, errSpaceNotFound
	}
	record, err := loadSpace(tx, id)
	if err != nil {
		return Space{}, err
	}
	if record.Revision != revision {
		return Space{}, errSpaceRevision
	}
	return record, nil
}

func loadSpace(db *gorm.DB, id string) (Space, error) {
	var record Space
	err := db.Model(&Space{}).Select(spaceSelection).Where("id = ?", id).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Space{}, errSpaceNotFound
	}
	if err != nil {
		return Space{}, fmt.Errorf("read hosting space: %w", err)
	}
	return record, nil
}

func validateSpacePagination(params pagination.Params) error {
	if params.Limit < 1 || params.Limit > 100 {
		return common.Classify(common.ErrValidation, &types.FieldError{Field: "limit", Err: errors.New("limit must be between 1 and 100")})
	}
	if params.Start < 0 || params.Start > math.MaxInt-100 {
		return common.Classify(common.ErrValidation, &types.FieldError{Field: "start", Err: errors.New("start is outside the supported range")})
	}
	return nil
}

func validateSpace(input types.CreateHostingSpace) error {
	checks := []struct {
		field   string
		message string
		invalid bool
	}{
		{
			field: "name", message: "name must contain 1 to 63 characters, without control characters or surrounding spaces",
			invalid: input.Name == "" || !utf8.ValidString(input.Name) || utf8.RuneCountInString(input.Name) > 63 ||
				strings.TrimSpace(input.Name) != input.Name || strings.ContainsFunc(input.Name, unicode.IsControl),
		},
		{
			field: "description", message: "description must contain at most 2000 characters without null bytes",
			invalid: !utf8.ValidString(input.Description) || utf8.RuneCountInString(input.Description) > 2000 || strings.ContainsRune(input.Description, '\x00'),
		},
		{
			field: "usage", message: "usage must be development, test or production",
			invalid: input.Usage != "development" && input.Usage != "test" && input.Usage != "production",
		},
		{
			field: "cpuBudget", message: "cpuBudget must be zero or a finite value between 0.01 and 9223372036",
			invalid: math.IsNaN(input.CPUBudget) || math.IsInf(input.CPUBudget, 0) || input.CPUBudget < 0 || input.CPUBudget > maxCPUs || (input.CPUBudget > 0 && input.CPUBudget < 0.01),
		},
		{
			field: "memoryBudgetMiB", message: "memoryBudgetMiB must be zero or between 6 and 8796093022207",
			invalid: input.MemoryBudgetMiB < 0 || input.MemoryBudgetMiB > maxResourceMiB || (input.MemoryBudgetMiB > 0 && input.MemoryBudgetMiB < 6),
		},
		{
			field: "storageBudgetMiB", message: "storageBudgetMiB must be between 0 and 8796093022207",
			invalid: input.StorageBudgetMiB < 0 || input.StorageBudgetMiB > maxResourceMiB,
		},
	}
	for _, check := range checks {
		if check.invalid {
			return common.Classify(common.ErrValidation, &types.FieldError{Field: check.field, Err: errors.New(check.message)})
		}
	}
	return nil
}

// HoldsCopies tells whether some apps, or those of a space, are copies on trial.
func (s *Spaces) HoldsCopies(ctx context.Context, spaceID string, projectIDs []string) (bool, error) {
	if spaceID == "" && len(projectIDs) == 0 {
		return false, nil
	}
	var held int64
	if err := s.db.WithContext(ctx).Model(&Membership{}).
		Where("copy_of <> '' AND (space_id = ? OR project_id IN ?) AND space_id IN (SELECT id FROM hosting_spaces WHERE trial_ends_at IS NOT NULL)", spaceID, projectIDs).
		Count(&held).Error; err != nil {
		return false, fmt.Errorf("read which apps are copies: %w", err)
	}
	return held > 0, nil
}

// Copies returns the apps that are a copy on trial, with the app each one is a copy of.
func (s *Spaces) Copies(ctx context.Context) (map[string]string, error) {
	var members []Membership
	if err := s.db.WithContext(ctx).Where("copy_of <> '' AND space_id IN (SELECT id FROM hosting_spaces WHERE trial_ends_at IS NOT NULL)").
		Find(&members).Error; err != nil {
		return nil, fmt.Errorf("read which apps are copies: %w", err)
	}
	copies := make(map[string]string, len(members))
	for _, member := range members {
		copies[member.ProjectID] = member.CopyOf
	}
	return copies, nil
}
