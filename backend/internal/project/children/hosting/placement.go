package hosting

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"gorm.io/gorm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/docker/compat"
	"kit.getarcane.app/sys/cgroup"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// ApplyLimits sets a container's CPU and memory limits without restarting it and keeps them in its project's
	// Compose file. Zero means no limit.
	ApplyLimits func(ctx context.Context, containerID string, limits types.ContainerResourceLimits, user types.Actor) (types.ContainerResources, error)

	// Placement puts apps in spaces. The apps of a space share it equally, as limits Docker enforces on their
	// containers; the server policy follows what the server holds, so nobody has to configure it.
	Placement struct {
		spaces *Spaces
		apply  ApplyLimits
		mu     sync.Mutex
	}

	// placementApp is a Nestor project as the spaces screen sees it.
	placementApp struct {
		resources  *mobyContainer.Resources
		membership *Membership
		id         string
		name       string
		container  string
		reason     string
		// The memory the app uses now; zero when it is stopped.
		used int64
	}

	// placementChange is a limit to set on an app's container once the ledger holds it.
	placementChange struct {
		projectID   string
		cpu, memory int64
	}

	// placementEdit turns a space's share and apps into the ones it should have.
	placementEdit func(share hostingShare, members []Membership) (hostingShare, []Membership, error)
)

const (
	shareCPUStep       = nanoCPUsPerCPU / 100
	shareMemoryMinimum = 16 * bytesPerMiB
	reasonNotRunning   = "not-running"
	reasonSeveral      = "several-containers"
	reasonNestor       = "nestor"
)

var (
	errShareTooSmall  = common.Classify(common.ErrConflict, errors.New("the space's share is too small for its apps: each needs at least 0.01 CPU and 16 MiB"))
	errShareMissing   = common.Classify(common.ErrConflict, errors.New("give the space a share before adding apps to it"))
	errServerFull     = common.Classify(common.ErrConflict, errors.New("the server does not have room for this share"))
	errAppUnplaceable = common.Classify(common.ErrConflict, errors.New("this app cannot join a space"))
)

func NewPlacement(spaces *Spaces, apply ApplyLimits) *Placement {
	return &Placement{spaces: spaces, apply: apply, mu: sync.Mutex{}}
}

// Overview reads the server, what is set aside for the system and the other apps, and every space with its apps.
func (p *Placement) Overview(ctx context.Context) (types.HostingOverview, error) {
	observation, err := p.spaces.observeCapacity(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	apps, err := p.readApps(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	db := p.spaces.db.WithContext(ctx)
	var spaces []Space
	if err = db.Where("archived_at IS NULL").Order("created_at, id").Find(&spaces).Error; err != nil {
		return types.HostingOverview{}, fmt.Errorf("read hosting spaces: %w", err)
	}
	var reservations []Reservation
	if err = db.Find(&reservations).Error; err != nil {
		return types.HostingOverview{}, fmt.Errorf("read hosting reservations: %w", err)
	}
	shares := make(map[string]hostingShare, len(reservations))
	var reservedCPU, reservedMemory int64
	for _, reservation := range reservations {
		shares[reservation.SpaceID] = hostingShare{cpu: reservation.CPUNano, memory: reservation.MemoryBytes}
		reservedCPU += reservation.CPUNano
		reservedMemory += reservation.MemoryBytes
	}
	members := make(map[string][]types.HostingOverviewSpaceApp, len(spaces))
	others := make([]types.HostingOverviewApp, 0, len(apps))
	for _, app := range apps {
		if app.membership == nil {
			others = append(others, types.HostingOverviewApp{ProjectID: app.id, Name: app.name, Reason: app.reason, UsedMemoryBytes: app.used}) //exhaustruct:enforce
			continue
		}
		share := hostingShare{cpu: app.membership.CPUNano, memory: app.membership.MemoryBytes}
		members[app.membership.SpaceID] = append(members[app.membership.SpaceID], types.HostingOverviewSpaceApp{ //exhaustruct:enforce
			ProjectID: app.id, Name: app.name, CPUNano: share.cpu, MemoryBytes: share.memory,
			Limited: app.resources != nil && holdsShare(*app.resources, share), UsedMemoryBytes: app.used,
		})
	}
	result := make([]types.HostingOverviewSpace, 0, len(spaces))
	for _, space := range spaces {
		result = append(result, types.HostingOverviewSpace{ //exhaustruct:enforce
			ID: space.ID, Name: space.Name, Revision: space.Revision, Apps: members[space.ID],
			CPUNano: shares[space.ID].cpu, MemoryBytes: shares[space.ID].memory,
		})
	}
	system := automaticCapacity(observation)
	return types.HostingOverview{ //exhaustruct:enforce
		ObservedAt: observation.ObservedAt, Spaces: result, Apps: others, Reasons: estimateReasons(observation),
		CPUCount: observation.CPUCount, MemoryTotalBytes: observation.MemoryTotalBytes,
		SystemCPUNano: system.hostCPU, SystemMemoryBytes: system.hostMemory,
		OthersCPUNano: observation.ExternalCPUNano, OthersMemoryBytes: observation.ExternalMemoryBytes,
		EstimatedCPUNano: observation.EstimatedCPUNano, EstimatedMemoryBytes: observation.EstimatedMemoryBytes,
		FreeCPUNano:     max(0, system.cpu-system.hostCPU-system.externalCPU-reservedCPU),
		FreeMemoryBytes: max(0, system.memory-system.hostMemory-system.externalMemory-reservedMemory),
	}, nil
}

// SetShare sets how much of the server a space keeps, and gives each of its apps an equal part of it.
func (p *Placement) SetShare(ctx context.Context, spaceID string, request types.SetHostingSpaceShare, user types.Actor) (types.HostingOverview, error) {
	cpu, err := hostingCPUNano(request.CPUs, "cpus", 0.01, false)
	if err != nil {
		return types.HostingOverview{}, err
	}
	memory, err := hostingMemoryBytes(request.MemoryMiB, "memoryMiB", shareMemoryMinimum/bytesPerMiB)
	if err != nil {
		return types.HostingOverview{}, err
	}
	share := hostingShare{cpu: cpu / shareCPUStep * shareCPUStep, memory: memory}
	return p.change(ctx, spaceID, request.Revision, user, nil, func(_ hostingShare, members []Membership) (hostingShare, []Membership, error) {
		return share, members, nil
	})
}

// Place puts an app in a space. The app's current limits are kept, to come back when it leaves.
func (p *Placement) Place(ctx context.Context, spaceID string, request types.PlaceHostingApp, user types.Actor) (types.HostingOverview, error) {
	return p.change(ctx, spaceID, request.Revision, user, nil, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
		if share.cpu == 0 {
			return hostingShare{}, nil, errShareMissing
		}
		if slices.ContainsFunc(members, func(member Membership) bool { return member.ProjectID == request.ProjectID }) {
			return share, members, nil
		}
		joining := Membership{ //exhaustruct:enforce
			ProjectID: request.ProjectID, SpaceID: spaceID, AttachedAt: time.Now().UTC(),
			CPUNano: 0, MemoryBytes: 0, PreviousCPUNano: 0, PreviousMemoryBytes: 0,
		}
		return share, append(members, joining), nil
	})
}

// Remove takes an app out of a space and gives it back the limits it had before joining.
func (p *Placement) Remove(ctx context.Context, spaceID, projectID string, revision int64, user types.Actor) (types.HostingOverview, error) {
	return p.change(ctx, spaceID, revision, user, nil, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
		staying := slices.DeleteFunc(slices.Clone(members), func(member Membership) bool { return member.ProjectID == projectID })
		if len(staying) == len(members) {
			return hostingShare{}, nil, common.Classify(common.ErrNotFound, errors.New("this app is not in the space"))
		}
		return share, staying, nil
	})
}

// Delete takes every app out of a space, gives them back their limits, frees the space's share and deletes it.
func (p *Placement) Delete(ctx context.Context, spaceID string, revision int64, user types.Actor) (types.HostingOverview, error) {
	return p.change(ctx, spaceID, revision, user, &spaceID, func(hostingShare, []Membership) (hostingShare, []Membership, error) {
		return hostingShare{}, nil, nil
	})
}

// change records a space's new share and apps in one transaction, then sets the limits of the apps whose part
// changed. A limit Docker refuses leaves the app shown as not limited; setting the share again retries it.
func (p *Placement) change(ctx context.Context, spaceID string, revision int64, user types.Actor, deleting *string, edit placementEdit) (types.HostingOverview, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	observation, err := p.spaces.observeCapacity(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	apps, err := p.readApps(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	byID := make(map[string]placementApp, len(apps))
	for _, app := range apps {
		byID[app.id] = app
	}
	var changes []placementChange
	err = p.spaces.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		changes, err = p.settle(tx, spaceID, revision, observation, byID, deleting != nil, edit)
		return err
	})
	if err != nil {
		return types.HostingOverview{}, err
	}
	var failures []error
	for _, change := range changes {
		app := byID[change.projectID]
		limits := types.ContainerResourceLimits{MemoryMB: change.memory / bytesPerMiB, CPUs: float64(change.cpu) / float64(nanoCPUsPerCPU)} //exhaustruct:enforce
		if _, applyErr := p.apply(ctx, app.container, limits, user); applyErr != nil {
			failures = append(failures, fmt.Errorf("%s: %w", app.name, applyErr))
		}
	}
	overview, err := p.Overview(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	if len(failures) > 0 {
		return overview, common.Classify(common.ErrConflict, fmt.Errorf("some limits could not be set: %w", errors.Join(failures...)))
	}
	return overview, nil
}

// settle writes the space's share, the parts of its apps and the server policy they fit in.
func (p *Placement) settle(
	tx *gorm.DB, spaceID string, revision int64, observation types.HostingCapacityObservation,
	apps map[string]placementApp, deleting bool, edit placementEdit,
) ([]placementChange, error) {
	policy, err := lockCapacity(tx)
	if err != nil {
		return nil, err
	}
	space, err := lockSpace(tx, spaceID, revision)
	if err != nil {
		return nil, err
	}
	if space.ArchivedAt != nil {
		return nil, errSpaceArchived
	}
	if pendingErr := rejectPreparedApplication(tx.Where("space_id = ?", spaceID)); pendingErr != nil {
		return nil, pendingErr
	}
	var members []Membership
	if err = tx.Where("space_id = ?", spaceID).Order("attached_at, project_id").Find(&members).Error; err != nil {
		return nil, fmt.Errorf("read hosting space apps: %w", err)
	}
	old, err := loadReservation(tx, spaceID)
	if err != nil {
		return nil, err
	}
	oldCPU, oldMemory, err := reservedAmounts(policy, old)
	if err != nil {
		return nil, err
	}
	share, kept, err := edit(hostingShare{cpu: oldCPU, memory: oldMemory}, members)
	if err != nil {
		return nil, err
	}
	partCPU, partMemory, err := splitShare(share, len(kept))
	if err != nil {
		return nil, err
	}
	if policy, err = p.fitPolicy(tx, policy, observation, share.cpu-oldCPU, share.memory-oldMemory); err != nil {
		return nil, err
	}
	if storeErr := storeReservation(tx, policy, spaceID, old, share); storeErr != nil {
		return nil, storeErr
	}
	var changes []placementChange
	keptIDs := make(map[string]bool, len(kept))
	for _, member := range kept {
		keptIDs[member.ProjectID] = true
		app := apps[member.ProjectID]
		switch {
		case app.membership != nil && app.membership.SpaceID != spaceID:
			return nil, errProjectLinked
		case app.membership == nil && (app.id == "" || app.reason != ""):
			return nil, errAppUnplaceable
		case app.membership == nil:
			member.PreviousCPUNano, member.PreviousMemoryBytes = containerLimits(*app.resources, observation.CPUCount*nanoCPUsPerCPU, observation.MemoryTotalBytes)
		}
		part := hostingShare{cpu: partCPU, memory: partMemory}
		if app.membership != nil && member.CPUNano == part.cpu && member.MemoryBytes == part.memory && app.resources != nil && holdsShare(*app.resources, part) {
			continue
		}
		// Docker stops an app whose memory limit drops below what it uses.
		if part.memory < app.used && (app.membership == nil || part.memory < member.MemoryBytes) {
			return nil, common.Classify(common.ErrConflict, fmt.Errorf("%s uses %d MiB of memory now, more than the %d MiB it would get: give the space a bigger share",
				app.name, roundUp(app.used, bytesPerMiB)/bytesPerMiB, part.memory/bytesPerMiB))
		}
		member.CPUNano, member.MemoryBytes = part.cpu, part.memory
		if saveErr := tx.Save(&member).Error; saveErr != nil {
			return nil, fmt.Errorf("record the app's part of the space: %w", saveErr)
		}
		// An app without its one container now gets its part when it runs again and its share is set.
		if app.container != "" {
			changes = append(changes, placementChange{projectID: member.ProjectID, cpu: part.cpu, memory: part.memory})
		}
	}
	for _, member := range members {
		if keptIDs[member.ProjectID] {
			continue
		}
		if deleteErr := tx.Delete(&member).Error; deleteErr != nil {
			return nil, fmt.Errorf("take the app out of the space: %w", deleteErr)
		}
		if apps[member.ProjectID].container != "" {
			changes = append(changes, placementChange{projectID: member.ProjectID, cpu: member.PreviousCPUNano, memory: member.PreviousMemoryBytes})
		}
	}
	if deleting {
		if deleteErr := tx.Where("id = ?", spaceID).Delete(&Space{}).Error; deleteErr != nil {
			return nil, fmt.Errorf("delete hosting space: %w", deleteErr)
		}
		return changes, nil
	}
	if budgetErr := tx.Model(&Space{}).Where("id = ?", spaceID).UpdateColumns(map[string]any{
		"cpu_budget": float64(share.cpu) / float64(nanoCPUsPerCPU), "memory_budget_mib": share.memory / bytesPerMiB,
	}).Error; budgetErr != nil {
		return nil, fmt.Errorf("record the space's share: %w", budgetErr)
	}
	return changes, advanceSpaceRevision(tx, spaceID, revision)
}

// fitPolicy keeps the server policy on what the server holds now, and checks that a space can take more.
func (p *Placement) fitPolicy(tx *gorm.DB, policy Capacity, observation types.HostingCapacityObservation, addedCPU, addedMemory int64) (Capacity, error) {
	if policy.Configured && policy.EngineFingerprint != observation.EngineFingerprint && (policy.ReservedCPUNano != 0 || policy.ReservedMemoryBytes != 0) {
		return Capacity{}, common.Classify(common.ErrConflict, errors.New("the server's engine changed; empty its spaces before giving them a share again"))
	}
	values := automaticCapacity(observation)
	reservedCPU, reservedMemory := policy.ReservedCPUNano+addedCPU, policy.ReservedMemoryBytes+addedMemory
	if (addedCPU > 0 && reservedCPU > values.cpu-values.hostCPU-values.externalCPU) ||
		(addedMemory > 0 && reservedMemory > values.memory-values.hostMemory-values.externalMemory) {
		return Capacity{}, errServerFull
	}
	desired := Capacity{ //exhaustruct:enforce
		BaseModel: policy.BaseModel, EngineFingerprint: observation.EngineFingerprint, Revision: policy.Revision,
		CPUCapacityNano: values.cpu, MemoryCapacityBytes: values.memory, HostCPUReserveNano: values.hostCPU, HostMemoryReserveBytes: values.hostMemory,
		// A space keeping its share stays valid when the other apps grow: they get what is left.
		ExternalCPUReserveNano:     min(values.externalCPU, values.cpu-values.hostCPU-max(reservedCPU, policy.ReservedCPUNano)),
		ExternalMemoryReserveBytes: min(values.externalMemory, values.memory-values.hostMemory-max(reservedMemory, policy.ReservedMemoryBytes)),
		ReservedCPUNano:            policy.ReservedCPUNano, ReservedMemoryBytes: policy.ReservedMemoryBytes, Configured: true,
	}
	if desired.ExternalCPUReserveNano < 0 || desired.ExternalMemoryReserveBytes < 0 {
		return Capacity{}, errServerFull
	}
	if !policy.Configured || desired.EngineFingerprint != policy.EngineFingerprint || desired.CPUCapacityNano != policy.CPUCapacityNano ||
		desired.MemoryCapacityBytes != policy.MemoryCapacityBytes || desired.HostCPUReserveNano != policy.HostCPUReserveNano ||
		desired.HostMemoryReserveBytes != policy.HostMemoryReserveBytes || desired.ExternalCPUReserveNano != policy.ExternalCPUReserveNano ||
		desired.ExternalMemoryReserveBytes != policy.ExternalMemoryReserveBytes {
		stored, err := storeCapacity(tx, policy, desired)
		if err != nil {
			return Capacity{}, err
		}
		policy = stored
	}
	return policy, nil
}

// storeReservation creates, resizes or frees a space's share in the ledger.
func storeReservation(tx *gorm.DB, policy Capacity, spaceID string, old *Reservation, share hostingShare) error {
	if share.cpu == 0 {
		_, err := releaseReservation(tx, policy, spaceID)
		return err
	}
	previousCPU, previousMemory, err := reservedAmounts(policy, old)
	if err != nil {
		return err
	}
	if old != nil && previousCPU == share.cpu && previousMemory == share.memory {
		return nil
	}
	if updateErr := updateReservedCapacity(tx, policy, policy.ReservedCPUNano-previousCPU+share.cpu, policy.ReservedMemoryBytes-previousMemory+share.memory); updateErr != nil {
		return updateErr
	}
	if old == nil {
		record := Reservation{ //exhaustruct:enforce
			BaseModel: database.BaseModel{CreatedAt: time.Now().UTC(), UpdatedAt: nil, ID: ""}, SpaceID: spaceID,
			EngineFingerprint: policy.EngineFingerprint, CPUNano: share.cpu, MemoryBytes: share.memory, PolicyRevision: policy.Revision,
		}
		if createErr := tx.Create(&record).Error; createErr != nil {
			return fmt.Errorf("create hosting reservation: %w", createErr)
		}
		return nil
	}
	if updateErr := tx.Model(&Reservation{}).Where("id = ?", old.ID).UpdateColumns(map[string]any{
		"cpu_nano": share.cpu, "memory_bytes": share.memory, "policy_revision": policy.Revision, "updated_at": time.Now().UTC(),
	}).Error; updateErr != nil {
		return fmt.Errorf("resize hosting reservation: %w", updateErr)
	}
	return nil
}

// splitShare gives each app of a space an equal part, rounded down to 0.01 CPU and 1 MiB.
func splitShare(share hostingShare, apps int) (int64, int64, error) {
	if apps == 0 {
		return 0, 0, nil
	}
	partCPU := share.cpu / int64(apps) / shareCPUStep * shareCPUStep
	partMemory := share.memory / int64(apps) / bytesPerMiB * bytesPerMiB
	if partCPU < shareCPUStep || partMemory < shareMemoryMinimum {
		return 0, 0, errShareTooSmall
	}
	return partCPU, partMemory, nil
}

// automaticCapacity is the server policy Nestor keeps on its own: the whole server, a tenth of it (at least half a
// CPU and 1 GiB) for Nestor and the system, and what the other apps hold or use now.
func automaticCapacity(observation types.HostingCapacityObservation) capacityValues {
	cpu, memory := observation.CPUCount*nanoCPUsPerCPU, observation.MemoryTotalBytes
	hostCPU := min(cpu, roundUp(max(cpu/10, nanoCPUsPerCPU/2), shareCPUStep))
	hostMemory := min(memory, roundUp(max(memory/10, 1024*bytesPerMiB), bytesPerMiB))
	return capacityValues{ //exhaustruct:enforce
		cpu: cpu, memory: memory, hostCPU: hostCPU, hostMemory: hostMemory,
		externalCPU:    min(cpu-hostCPU, roundUp(observation.ExternalCPUNano, shareCPUStep)),
		externalMemory: min(memory-hostMemory, roundUp(observation.ExternalMemoryBytes, bytesPerMiB)),
	}
}

func roundUp(value, step int64) int64 {
	return (value + step - 1) / step * step
}

// readApps lists Nestor's projects with their space and their one container, when they have exactly one.
func (p *Placement) readApps(ctx context.Context) ([]placementApp, error) {
	db := p.spaces.db.WithContext(ctx)
	var records []struct {
		ComposeProjectName *string
		ID                 string
		Name               string
	}
	if err := db.Table("projects").Select("id", "name", "compose_project_name").Order("name, id").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("read projects for hosting spaces: %w", err)
	}
	var memberships []Membership
	if err := db.Find(&memberships).Error; err != nil {
		return nil, fmt.Errorf("read hosting space apps: %w", err)
	}
	byProject := make(map[string]Membership, len(memberships))
	for _, membership := range memberships {
		byProject[membership.ProjectID] = membership
	}
	self, selfErr := cgroup.CurrentContainerID()
	return p.spaces.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) ([]placementApp, error) {
		listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true, Filters: make(mobyClient.Filters).Add("label", "com.docker.compose.project")})
		if err != nil {
			return nil, common.Classify(common.ErrUnavailable, errors.New("the server's apps could not be read"))
		}
		containers := make(map[string][]string, len(listed.Items))
		for _, item := range listed.Items {
			name := docker.ComposeProjectLabel(item.Labels)
			containers[name] = append(containers[name], item.ID)
		}
		apps := make([]placementApp, 0, len(records))
		for _, record := range records {
			app := placementApp{ //exhaustruct:enforce
				resources: nil, membership: nil, id: record.ID, name: record.Name, container: "", reason: "", used: 0,
			}
			if membership, placed := byProject[record.ID]; placed {
				app.membership = &membership
			}
			ids := containers[cmp.Or(kit.FromPtr(record.ComposeProjectName), projects.NormalizeProjectName(record.Name))]
			switch {
			case len(ids) == 0:
				app.reason = reasonNotRunning
			case len(ids) > 1:
				app.reason = reasonSeveral
			case selfErr == nil && ids[0] == self:
				app.reason = reasonNestor
			default:
				inspected, inspectErr := compat.ContainerInspectWithCompatibility(ctx, cli, ids[0], mobyClient.ContainerInspectOptions{})
				if inspectErr != nil || inspected.Container.HostConfig == nil {
					app.reason = reasonNotRunning
					break
				}
				app.container, app.resources = ids[0], &inspected.Container.HostConfig.Resources
				if inspected.Container.State == nil || !inspected.Container.State.Running {
					break
				}
				if sample, sampleErr := sampleContainer(ctx, cli, ids[0], mobyClient.ContainerStatsOptions{Stream: false, IncludePreviousSample: false}); sampleErr == nil {
					app.used = int64(min(sample.MemoryUsageBytes, math.MaxInt64))
				}
			}
			apps = append(apps, app)
		}
		return apps, nil
	})
}
