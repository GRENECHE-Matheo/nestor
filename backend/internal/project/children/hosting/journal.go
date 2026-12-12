package hosting

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"gorm.io/gorm"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

const (
	applicationPrepared  = "prepared"
	applicationCancelled = "cancelled"
)

var (
	errApplicationNotFound = common.Classify(common.ErrNotFound, errors.New("hosting application preparation not found"))
	errApplicationPending  = common.Classify(common.ErrConflict, errors.New("a prepared hosting application holds this allocation; cancel it before changing the hosting ledger"))
	errApplicationRequest  = common.Classify(common.ErrConflict, errors.New("this hosting operation ID already belongs to a different preparation request"))
	errApplicationRevision = common.Classify(common.ErrConflict, errors.New("hosting application revision changed; refresh the operation and retry"))
)

// MatchApplication handles a retry without observing Docker or replacing the stored snapshot.
func (s *Spaces) MatchApplication(ctx context.Context, spaceID string, request types.PrepareHostingApplication) (*types.HostingApplication, error) {
	if err := validatePreparationRequest(spaceID, request); err != nil {
		return nil, err
	}
	return matchApplication(s.db.WithContext(ctx), spaceID, request)
}

func (s *Spaces) FindApplication(ctx context.Context, spaceID, operationID string) (types.HostingApplication, error) {
	if err := validateOperationID(operationID); err != nil {
		return types.HostingApplication{}, err
	}
	var record Application
	err := s.db.WithContext(ctx).Where("id = ? AND space_id = ?", operationID, spaceID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return types.HostingApplication{}, errApplicationNotFound
	}
	if err != nil {
		return types.HostingApplication{}, fmt.Errorf("read hosting application preparation: %w", err)
	}
	return record.DTO(), nil
}

func (s *Spaces) ListApplications(ctx context.Context, spaceID string, params pagination.Params) ([]types.HostingApplication, pagination.Response, error) {
	if err := validateSpacePagination(params); err != nil {
		return nil, pagination.Response{}, err
	}
	query := s.db.WithContext(ctx).Model(&Application{}).Where("space_id = ?", spaceID).
		Order("created_at DESC").Order("id DESC")
	var records []Application
	page, err := pagination.PaginateAndSortDB(pagination.QueryParams{Params: params}, query, &records)
	if err != nil {
		return nil, pagination.Response{}, fmt.Errorf("list hosting application history: %w", err)
	}
	applications := make([]types.HostingApplication, 0, len(records))
	for _, record := range records {
		applications = append(applications, record.DTO())
	}
	return applications, page, nil
}

// PrepareApplication stores a checked snapshot and pins the existing reservation.
// The parent supplies its fresh plan after rechecking the source under the project lock.
func (s *Spaces) PrepareApplication(ctx context.Context, spaceID string, request types.PrepareHostingApplication, plan types.HostingApplicationPlan) (types.HostingApplication, error) {
	if err := validatePreparationRequest(spaceID, request); err != nil {
		return types.HostingApplication{}, err
	}
	var result types.HostingApplication
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		policy, lockErr := lockCapacity(tx)
		if lockErr != nil {
			return lockErr
		}
		existing, matchErr := matchApplication(tx, spaceID, request)
		if matchErr != nil {
			return matchErr
		}
		if existing != nil {
			result = *existing
			return nil
		}
		space, spaceErr := lockSpace(tx, spaceID, request.Revision)
		if spaceErr != nil {
			return spaceErr
		}
		if policy.Revision != request.PolicyRevision || !policy.Configured {
			return errCapacityRevision
		}
		if _, _, capacityErr := availableCapacity(policy); capacityErr != nil {
			return capacityErr
		}
		if space.ArchivedAt != nil || space.ProjectCount != 0 {
			return common.Classify(common.ErrConflict, errors.New("hosting application preparation requires an active empty space"))
		}
		if pendingErr := rejectPreparedApplication(tx.Where("space_id = ? OR project_id = ?", spaceID, request.ProjectID)); pendingErr != nil {
			return pendingErr
		}
		reservation, readErr := loadReservation(tx, spaceID)
		if readErr != nil {
			return readErr
		}
		if reservation == nil {
			return common.Classify(common.ErrConflict, errors.New("reserve the hosting space before preparing an application"))
		}
		if _, _, amountsErr := reservedAmounts(policy, reservation); amountsErr != nil {
			return amountsErr
		}
		if identityErr := uniquePlanningProject(tx, request.ProjectID, plan.ComposeProject); identityErr != nil {
			return identityErr
		}
		var memberships int64
		if countErr := tx.Model(&Membership{}).Where("project_id = ?", request.ProjectID).Count(&memberships).Error; countErr != nil {
			return fmt.Errorf("read hosting project attachment for preparation: %w", countErr)
		}
		if memberships != 0 {
			return errProjectLinked
		}
		if planErr := validatePreparationPlan(spaceID, request, plan, *reservation); planErr != nil {
			return planErr
		}
		if advanceErr := advanceSpaceRevision(tx, spaceID, request.Revision); advanceErr != nil {
			return advanceErr
		}
		record := Application{ //exhaustruct:enforce
			BaseModel:   database.BaseModel{CreatedAt: time.Now().UTC(), UpdatedAt: nil, ID: request.OperationID},
			CancelledAt: nil, SpaceID: spaceID, ProjectID: request.ProjectID, ReservationID: reservation.ID,
			ProjectName: plan.ProjectName, ComposeProject: plan.ComposeProject, ComposeFile: plan.ComposeFile,
			ServiceName: plan.ServiceName, ContainerID: plan.ContainerID, ContainerFingerprint: plan.ContainerFingerprint,
			EngineFingerprint: plan.EngineFingerprint, SourceSHA256: plan.SourceSHA256, ProposedSourceSHA256: plan.ProposedSourceSHA256,
			State: applicationPrepared, Revision: 1, RequestedSpaceRevision: request.Revision, SpaceRevision: request.Revision + 1,
			PolicyRevision: request.PolicyRevision, CPUNano: plan.CPUNano, MemoryBytes: plan.MemoryBytes, MemorySwapBytes: plan.MemorySwapBytes,
		}
		if createErr := tx.Create(&record).Error; createErr != nil {
			if database.IsDuplicateKeyError(tx, createErr) {
				return errApplicationPending
			}
			return fmt.Errorf("persist hosting application preparation: %w", createErr)
		}
		if readErr = tx.Where("id = ?", record.ID).First(&record).Error; readErr != nil {
			return fmt.Errorf("read persisted hosting application preparation: %w", readErr)
		}
		result = record.DTO()
		return nil
	})
	return result, err
}

// CancelApplication only releases a preparation hold; it never releases reserved capacity.
func (s *Spaces) CancelApplication(ctx context.Context, spaceID, operationID string, revision int64) (types.HostingApplication, error) {
	if err := validateOperationID(operationID); err != nil {
		return types.HostingApplication{}, err
	}
	if revision < 1 {
		return types.HostingApplication{}, common.Classify(common.ErrValidation, errors.New("application revision must be positive"))
	}
	var result types.HostingApplication
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, lockErr := lockCapacity(tx); lockErr != nil {
			return lockErr
		}
		var record Application
		readErr := tx.Where("id = ? AND space_id = ?", operationID, spaceID).First(&record).Error
		if errors.Is(readErr, gorm.ErrRecordNotFound) {
			return errApplicationNotFound
		}
		if readErr != nil {
			return fmt.Errorf("read hosting application for cancellation: %w", readErr)
		}
		if record.State == applicationCancelled && revision == record.Revision-1 {
			result = record.DTO()
			return nil
		}
		if record.State != applicationPrepared || record.Revision != revision {
			return errApplicationRevision
		}
		if _, spaceErr := lockSpace(tx, spaceID, record.SpaceRevision); spaceErr != nil {
			return spaceErr
		}
		if advanceErr := advanceSpaceRevision(tx, spaceID, record.SpaceRevision); advanceErr != nil {
			return advanceErr
		}
		cancelledAt := time.Now().UTC()
		updated := tx.Model(&Application{}).Where("id = ? AND state = ? AND revision = ?", operationID, applicationPrepared, revision).
			UpdateColumns(map[string]any{
				"state": applicationCancelled, "revision": revision + 1, "cancelled_at": cancelledAt,
				"updated_at": cancelledAt, "space_revision": record.SpaceRevision + 1,
			})
		if updated.Error != nil {
			return fmt.Errorf("cancel hosting application preparation: %w", updated.Error)
		}
		if updated.RowsAffected != 1 {
			return errApplicationRevision
		}
		if readErr = tx.Where("id = ?", operationID).First(&record).Error; readErr != nil {
			return fmt.Errorf("read cancelled hosting application: %w", readErr)
		}
		result = record.DTO()
		return nil
	})
	return result, err
}

func matchApplication(db *gorm.DB, spaceID string, request types.PrepareHostingApplication) (*types.HostingApplication, error) {
	var record Application
	err := db.Where("id = ?", request.OperationID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read hosting preparation retry: %w", err)
	}
	if record.SpaceID != spaceID || record.ProjectID != request.ProjectID ||
		record.RequestedSpaceRevision != request.Revision || record.PolicyRevision != request.PolicyRevision {
		return nil, errApplicationRequest
	}
	result := record.DTO()
	return &result, nil
}

func rejectPreparedApplication(db *gorm.DB) error {
	var count int64
	if err := db.Model(&Application{}).Where("state = ?", applicationPrepared).Count(&count).Error; err != nil {
		return fmt.Errorf("read prepared hosting application holds: %w", err)
	}
	if count != 0 {
		return errApplicationPending
	}
	return nil
}

func validatePreparationRequest(spaceID string, request types.PrepareHostingApplication) error {
	if err := validateOperationID(request.OperationID); err != nil {
		return err
	}
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(spaceID) != spaceID ||
		strings.TrimSpace(request.ProjectID) == "" || strings.TrimSpace(request.ProjectID) != request.ProjectID || len(request.ProjectID) > 128 ||
		request.Revision < 1 || request.PolicyRevision < 1 {
		return common.Classify(common.ErrValidation, errors.New("space, project and current positive revisions are required"))
	}
	if request.Revision > math.MaxInt64-2 {
		return common.Classify(common.ErrConflict, errors.New("hosting space revision must leave room to prepare and cancel an application"))
	}
	return nil
}

func validateOperationID(operationID string) error {
	parsed, err := uuid.Parse(operationID)
	if err != nil || parsed == uuid.Nil() || parsed.String() != operationID {
		return common.Classify(common.ErrValidation, &types.FieldError{Field: "operationId", Err: errors.New("operationId must be a nonzero canonical lowercase UUID")})
	}
	return nil
}

func validatePreparationPlan(spaceID string, request types.PrepareHostingApplication, plan types.HostingApplicationPlan, reservation Reservation) error {
	if plan.SpaceID != spaceID || plan.ProjectID != request.ProjectID || plan.SpaceRevision != request.Revision ||
		plan.PolicyRevision != request.PolicyRevision || plan.EngineFingerprint != reservation.EngineFingerprint ||
		plan.CPUNano != reservation.CPUNano || plan.MemoryBytes != reservation.MemoryBytes || plan.MemorySwapBytes != reservation.MemoryBytes ||
		plan.BudgetsEnforced || plan.RuntimeChanged || plan.ComposeChanged || time.Since(plan.PlannedAt) < 0 ||
		!time.Now().Before(plan.ExpiresAt) || plan.ExpiresAt.Sub(plan.PlannedAt) != hostingObservationMaxAge {
		return common.Classify(common.ErrConflict, errors.New("hosting preparation requires a fresh matching application plan"))
	}
	if plan.ProjectName == "" || plan.ComposeProject == "" || plan.ServiceName == "" || !filepath.IsAbs(plan.ComposeFile) ||
		filepath.Clean(plan.ComposeFile) != plan.ComposeFile || kit.SHA256Hex(plan.ComposeContent) != plan.ProposedSourceSHA256 {
		return common.Classify(common.ErrConflict, errors.New("hosting application plan identity is incomplete"))
	}
	for _, value := range []string{plan.ContainerID, plan.ContainerFingerprint, plan.EngineFingerprint, plan.SourceSHA256, plan.ProposedSourceSHA256} {
		if _, err := hex.DecodeString(value); err != nil || len(value) != 64 || strings.ToLower(value) != value {
			return common.Classify(common.ErrConflict, errors.New("hosting application plan fingerprints are invalid"))
		}
	}
	return nil
}
