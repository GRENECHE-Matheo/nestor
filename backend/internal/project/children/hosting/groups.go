package hosting

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

const (
	groupsSelection = `SELECT s.id, s.name, s.revision, s.trial_ends_at, s.trial_ended_at, COALESCE(r.cpu_nano, 0) AS cpu_nano, COALESCE(r.memory_bytes, 0) AS memory_bytes
FROM hosting_spaces s LEFT JOIN hosting_reservations r ON r.space_id = s.id WHERE s.archived_at IS NULL ORDER BY s.created_at, s.id`
	groupAppsSelection = `SELECT m.space_id, m.copy_of, p.id, p.name, p.compose_project_name
FROM hosting_space_projects m JOIN projects p ON p.id = m.project_id ORDER BY p.name, p.id`
)

// Groups lists the spaces with their share and their apps as Nestor recorded them. Nothing is measured, so the home page
// can ask for it all the time.
func (p *Placement) Groups(ctx context.Context) ([]types.HostingGroup, error) {
	db := p.spaces.db.WithContext(ctx)
	var spaces []struct {
		TrialEndsAt  *time.Time
		TrialEndedAt *time.Time
		ID           string
		Name         string
		Revision     int64
		CPUNano      int64
		MemoryBytes  int64
	}
	if err := db.Raw(groupsSelection).Scan(&spaces).Error; err != nil {
		return nil, fmt.Errorf("read hosting groups: %w", err)
	}
	var records []struct {
		ComposeProjectName *string
		SpaceID            string
		CopyOf             string
		ID                 string
		Name               string
	}
	if err := db.Raw(groupAppsSelection).Scan(&records).Error; err != nil {
		return nil, fmt.Errorf("read the apps of the hosting groups: %w", err)
	}
	apps := make(map[string][]types.HostingGroupApp, len(spaces))
	for _, record := range records {
		apps[record.SpaceID] = append(apps[record.SpaceID], types.HostingGroupApp{ //exhaustruct:enforce
			ProjectID: record.ID, Name: record.Name,
			ComposeProject: cmp.Or(kit.FromPtr(record.ComposeProjectName), projects.NormalizeProjectName(record.Name)), CopyOf: record.CopyOf,
		})
	}
	groups := make([]types.HostingGroup, 0, len(spaces))
	for _, space := range spaces {
		groups = append(groups, types.HostingGroup{ //exhaustruct:enforce
			ID: space.ID, Name: space.Name, Problem: "", Apps: apps[space.ID], Revision: space.Revision,
			CPUNano: space.CPUNano, MemoryBytes: space.MemoryBytes, TrialEndsAt: space.TrialEndsAt, TrialEndedAt: space.TrialEndedAt,
		})
	}
	return groups, nil
}

// withOnly keeps what an account limited to the given projects may know: the groups that have one of them, without the
// other apps.
func withOnly(groups []types.HostingGroup, projectIDs []string) []types.HostingGroup {
	kept := make([]types.HostingGroup, 0, len(groups))
	for _, group := range groups {
		apps := slices.DeleteFunc(slices.Clone(group.Apps), func(app types.HostingGroupApp) bool {
			return !slices.Contains(projectIDs, app.ProjectID)
		})
		if len(apps) == 0 {
			continue
		}
		kept = append(kept, types.HostingGroup{ //exhaustruct:enforce
			ID: group.ID, Name: group.Name, Problem: group.Problem, Apps: apps, Revision: group.Revision,
			CPUNano: group.CPUNano, MemoryBytes: group.MemoryBytes, TrialEndsAt: group.TrialEndsAt, TrialEndedAt: group.TrialEndedAt,
		})
	}
	return kept
}

// withoutShares keeps the names only, for the people who may open the apps but not see how they are set.
func withoutShares(groups []types.HostingGroup) []types.HostingGroup {
	kept := make([]types.HostingGroup, 0, len(groups))
	for _, group := range groups {
		kept = append(kept, types.HostingGroup{ //exhaustruct:enforce
			ID: group.ID, Name: group.Name, Problem: "", Apps: group.Apps, Revision: group.Revision, CPUNano: 0, MemoryBytes: 0,
			TrialEndsAt: group.TrialEndsAt, TrialEndedAt: group.TrialEndedAt,
		})
	}
	return kept
}

// SaveGroup creates a space, or changes the given one, with its name, its share and its apps at once: all of it is
// recorded, or nothing is. An app that was in another space leaves it.
func (p *Placement) SaveGroup(ctx context.Context, spaceID string, request types.SaveHostingGroup, user types.Actor) (types.HostingGroup, error) {
	copies, err := p.spaces.Copies(ctx)
	if err != nil {
		return types.HostingGroup{}, err
	}
	group, err := p.saveGroup(ctx, spaceID, request, "", user)
	p.releaseCopies(ctx, copies, user)
	return group, err
}

func (p *Placement) saveGroup(ctx context.Context, spaceID string, request types.SaveHostingGroup, copyOf string, user types.Actor) (types.HostingGroup, error) {
	share, err := requestedShare(request.CPUs, request.MemoryMiB)
	if err != nil {
		return types.HostingGroup{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	id := spaceID
	changes, err := p.record(ctx, func(tx *gorm.DB, state placementState) ([]placementChange, error) {
		// The server's row is locked before any space's, like everywhere else.
		if _, lockErr := lockCapacity(tx); lockErr != nil {
			return nil, lockErr
		}
		space, saveErr := saveGroupSpace(tx, spaceID, request, user.ID)
		if saveErr != nil {
			return nil, saveErr
		}
		id = space.ID
		moved, freed, leaveErr := p.leaveSpaces(tx, id, request.ProjectIDs, state)
		if leaveErr != nil {
			return nil, leaveErr
		}
		given, settleErr := p.settle(tx, id, space.Revision, state, false, func(_ hostingShare, members []Membership) (hostingShare, []Membership, error) {
			kept := groupMembers(id, request.ProjectIDs, members, moved)
			for index := range kept {
				kept[index].CopyOf = cmp.Or(kept[index].CopyOf, copyOf)
			}
			return share, kept, nil
		})
		return append(freed, given...), settleErr
	})
	if err != nil {
		return types.HostingGroup{}, err
	}
	applyErr := p.applyAll(ctx, changes, user)
	group, err := p.group(ctx, id)
	if applyErr != nil {
		group.Problem = applyErr.Error()
	}
	return group, err
}

func (p *Placement) group(ctx context.Context, id string) (types.HostingGroup, error) {
	groups, err := p.Groups(ctx)
	if err != nil {
		return types.HostingGroup{}, err
	}
	index := slices.IndexFunc(groups, func(group types.HostingGroup) bool { return group.ID == id })
	if index < 0 {
		return types.HostingGroup{}, errSpaceNotFound
	}
	return groups[index], nil
}

// saveGroupSpace creates the space of a group, or gives the present one its new name.
func saveGroupSpace(tx *gorm.DB, spaceID string, request types.SaveHostingGroup, ownerID string) (Space, error) {
	input := types.CreateHostingSpace{ //exhaustruct:enforce
		Name: request.Name, Description: "", Usage: "development", CPUBudget: 0, MemoryBudgetMiB: 0, StorageBudgetMiB: 0,
	}
	if err := validateSpace(input); err != nil {
		return Space{}, err
	}
	if spaceID != "" {
		space := Space{BaseModel: database.BaseModel{ID: spaceID}, Revision: request.Revision}
		if err := tx.Model(&Space{}).Where("id = ? AND name <> ?", spaceID, request.Name).UpdateColumn("name", request.Name).Error; err != nil {
			return Space{}, spaceNameError(tx, err)
		}
		if request.TrialDays == nil {
			return space, nil
		}
		return space, setTrial(tx, spaceID, trialPeriod(*request.TrialDays))
	}
	trial := trialPeriod(kit.FromPtr(request.TrialDays))
	space := Space{ //exhaustruct:enforce
		BaseModel: database.BaseModel{CreatedAt: time.Now().UTC(), UpdatedAt: nil, ID: ""},
		Name:      input.Name, Description: input.Description, Usage: input.Usage, OwnerID: ownerID, Revision: 1, ArchivedAt: nil,
		CPUBudget: 0, MemoryBudgetMiB: 0, StorageBudgetMiB: 0, ProjectCount: 0,
		TrialEndsAt: trial.endsAt, TrialWarnAt: trial.warnAt, TrialEndedAt: nil,
	}
	if err := tx.Create(&space).Error; err != nil {
		return Space{}, spaceNameError(tx, err)
	}
	return space, nil
}

// leaveSpaces takes apps out of the spaces they are in, other than the given one, so that it can have them. It returns
// what these spaces held them to, and the limits of the apps that stay there.
func (p *Placement) leaveSpaces(tx *gorm.DB, spaceID string, projectIDs []string, state placementState) (map[string]Membership, []placementChange, error) {
	var leaving []Membership
	if err := tx.Where("space_id <> ? AND project_id IN ?", spaceID, projectIDs).Order("space_id, project_id").Find(&leaving).Error; err != nil {
		return nil, nil, fmt.Errorf("read the spaces of the apps: %w", err)
	}
	moved := make(map[string]Membership, len(leaving))
	var spaceIDs []string
	for _, member := range leaving {
		moved[member.ProjectID] = member
		if !slices.Contains(spaceIDs, member.SpaceID) {
			spaceIDs = append(spaceIDs, member.SpaceID)
		}
	}
	var changes []placementChange
	for _, id := range spaceIDs {
		space, err := loadSpace(tx, id)
		if err != nil {
			return nil, nil, err
		}
		freed, err := p.settle(tx, id, space.Revision, state, false, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
			return share, slices.DeleteFunc(slices.Clone(members), func(member Membership) bool {
				_, leaves := moved[member.ProjectID]
				return leaves
			}), nil
		})
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, freed...)
	}
	for id := range moved {
		app := state.apps[id]
		app.membership = nil
		state.apps[id] = app
		// It gets its part of the new space next, not the limits it had before its first one.
		changes = slices.DeleteFunc(changes, func(change placementChange) bool {
			return slices.ContainsFunc(app.containers, func(container placementContainer) bool { return container.id == change.container })
		})
	}
	return moved, changes, nil
}

// groupMembers lists the apps a group should have: those already there keep their weight, those from another space keep
// the limits they had before joining their first one, to get them back one day.
func groupMembers(spaceID string, projectIDs []string, members []Membership, moved map[string]Membership) []Membership {
	kept := slices.DeleteFunc(slices.Clone(members), func(member Membership) bool { return !slices.Contains(projectIDs, member.ProjectID) })
	for _, id := range projectIDs {
		if slices.ContainsFunc(kept, func(member Membership) bool { return member.ProjectID == id }) {
			continue
		}
		joining := joiningMember(spaceID, id, kept)
		if before, held := moved[id]; held {
			joining.CPUNano, joining.MemoryBytes, joining.PreviousLimits, joining.CopyOf = before.CPUNano, before.MemoryBytes, before.PreviousLimits, before.CopyOf
		}
		kept = append(kept, joining)
	}
	return kept
}
