package hosting

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/containerd/errdefs"
	mobyClient "github.com/moby/moby/client"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker/compat"
	"kit.getarcane.app/docker/streams/stats"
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

	// Placement puts apps in spaces. The apps of a space split its share, as limits Docker enforces on their containers;
	// the server policy follows what the server holds, so nobody has to configure it.
	Placement struct {
		spaces *Spaces
		apply  ApplyLimits
		server MeasureServer
		warn   WarnUser
		stop   StopApp
		keep   KeepCopy
		left   CopiesLeft
		latest atomic.Pointer[usageMeasure]
		// What Follow keeps from one round to the next.
		rounds balanceRounds
		mu     sync.Mutex
	}

	// PlacementDependencies are what the server does for the spaces.
	PlacementDependencies struct {
		Apply  ApplyLimits
		Server MeasureServer
		Warn   WarnUser
		Stop   StopApp
		Keep   KeepCopy
		Left   CopiesLeft
	}

	// placementApp is a Nestor project as the spaces screen sees it.
	placementApp struct {
		membership *Membership
		id         string
		name       string
		// Its Compose project, as its containers are labeled.
		compose    string
		reason     string
		containers []placementContainer
	}

	// placementState is the server and its apps as they are when a change starts.
	placementState struct {
		apps map[string]placementApp
		// What each Compose project counts for among the apps in no space.
		counted     map[string]hostingShare
		observation types.HostingCapacityObservation
	}

	// placementChange is a limit to set on a container of an app once the ledger holds it.
	placementChange struct {
		app       string
		container string
		limits    hostingShare
	}

	// placementEdit turns a space's share and apps into the ones it should have.
	placementEdit func(share hostingShare, members []Membership) (hostingShare, []Membership, error)
)

const (
	reasonNotRunning = "not-running"
	reasonNestor     = "nestor"
)

var (
	errShareMissing = common.Classify(common.ErrConflict, errors.New("give the space a share before adding apps to it"))
	errServerFull   = common.Classify(common.ErrConflict, &types.FieldError{
		Field: "server", Err: errors.New("the server does not have room for this share"),
	})
	errAppUnplaceable = common.Classify(common.ErrConflict, &types.FieldError{Field: "app", Err: errors.New("this app cannot join a space")})
)

func NewPlacement(spaces *Spaces, deps PlacementDependencies) *Placement {
	return &Placement{ //exhaustruct:enforce
		spaces: spaces, apply: deps.Apply, server: deps.Server, warn: deps.Warn, stop: deps.Stop, keep: deps.Keep, left: deps.Left, latest: atomic.Pointer[usageMeasure]{}, mu: sync.Mutex{},
		rounds: balanceRounds{ //exhaustruct:enforce
			cpu: map[string]cpuReading{}, watched: map[string]usageWatch{}, refused: map[string]time.Time{}, server: nil,
		},
	}
}

// Overview reads the server, what is set aside for the system and the other apps, and every space with its apps.
func (p *Placement) Overview(ctx context.Context) (types.HostingOverview, error) {
	observation, counted, err := p.spaces.observeCapacity(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	apps, err := p.readApps(ctx, serverTotal(observation))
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
		floor, counts := appFloor(app.containers), counted[app.compose]
		needs := types.HostingAppNeeds{ //exhaustruct:enforce
			ComposeProject: app.compose, MinCPUNano: floor.cpu, MinMemoryBytes: floor.memory,
			CountedCPUNano: counts.cpu, CountedMemoryBytes: counts.memory,
		}
		if app.membership == nil {
			others = append(others, types.HostingOverviewApp{HostingAppNeeds: needs, ProjectID: app.id, Name: app.name, Reason: app.reason}) //exhaustruct:enforce
			continue
		}
		share := hostingShare{cpu: app.membership.CPUNano, memory: app.membership.MemoryBytes}
		held, _ := holdsShare(app.containers, share)
		members[app.membership.SpaceID] = append(members[app.membership.SpaceID], types.HostingOverviewSpaceApp{ //exhaustruct:enforce
			HostingAppNeeds: needs, ProjectID: app.id, Name: app.name, CPUNano: share.cpu, MemoryBytes: share.memory, Weight: app.membership.Weight,
			Running: slices.ContainsFunc(app.containers, func(container placementContainer) bool { return container.running }), Limited: held,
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

// SetShare sets how much of the server a space keeps, and gives each of its apps its part of it.
func (p *Placement) SetShare(ctx context.Context, spaceID string, request types.SetHostingSpaceShare, user types.Actor) (types.HostingOverview, error) {
	share, err := requestedShare(request.CPUs, request.MemoryMiB)
	if err != nil {
		return types.HostingOverview{}, err
	}
	return p.change(ctx, spaceID, request.Revision, user, false, func(_ hostingShare, members []Membership) (hostingShare, []Membership, error) {
		return share, members, nil
	})
}

// SetParts sets how the apps of a space split its share.
func (p *Placement) SetParts(ctx context.Context, spaceID string, request types.SetHostingAppParts, user types.Actor) (types.HostingOverview, error) {
	weights := make(map[string]int64, len(request.Parts))
	for _, part := range request.Parts {
		weights[part.ProjectID] = part.Weight
	}
	return p.change(ctx, spaceID, request.Revision, user, false, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
		weighted := slices.Clone(members)
		for index := range weighted {
			weight, given := weights[weighted[index].ProjectID]
			if !given || len(weights) != len(members) {
				return hostingShare{}, nil, common.Classify(common.ErrValidation, errors.New("give a part to every app of the space, and only to them"))
			}
			weighted[index].Weight = weight
		}
		return share, weighted, nil
	})
}

// Place puts an app in a space, with an average part of it. The app's current limits are kept, to come back when it
// leaves.
func (p *Placement) Place(ctx context.Context, spaceID string, request types.PlaceHostingApp, user types.Actor) (types.HostingOverview, error) {
	return p.change(ctx, spaceID, request.Revision, user, false, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
		if share.cpu == 0 {
			return hostingShare{}, nil, errShareMissing
		}
		if slices.ContainsFunc(members, func(member Membership) bool { return member.ProjectID == request.ProjectID }) {
			return share, members, nil
		}
		return share, append(members, joiningMember(spaceID, request.ProjectID, members)), nil
	})
}

// joiningMember is an app about to get an average part of a space.
func joiningMember(spaceID, projectID string, members []Membership) Membership {
	joining := Membership{ //exhaustruct:enforce
		ProjectID: projectID, SpaceID: spaceID, AttachedAt: time.Now().UTC(),
		CPUNano: 0, MemoryBytes: 0, Weight: defaultAppWeight, PreviousLimits: map[string]ServiceLimits{}, CopyOf: "",
	}
	if len(members) > 0 {
		var weight int64
		for _, member := range members {
			weight += member.Weight
		}
		joining.Weight = max(1, weight/int64(len(members)))
	}
	return joining
}

func requestedShare(cpus float64, memoryMiB int64) (hostingShare, error) {
	cpu, err := hostingCPUNano(cpus, "cpus", 0.01, false)
	if err != nil {
		return hostingShare{}, err
	}
	memory, err := hostingMemoryBytes(memoryMiB, "memoryMiB", shareMemoryMinimum/bytesPerMiB)
	return hostingShare{cpu: cpu / shareCPUStep * shareCPUStep, memory: memory}, err
}

// Remove takes an app out of a space and gives it back the limits it had before joining.
func (p *Placement) Remove(ctx context.Context, spaceID, projectID string, revision int64, user types.Actor) (types.HostingOverview, error) {
	copies, err := p.spaces.Copies(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	overview, err := p.change(ctx, spaceID, revision, user, false, func(share hostingShare, members []Membership) (hostingShare, []Membership, error) {
		staying := slices.DeleteFunc(slices.Clone(members), func(member Membership) bool { return member.ProjectID == projectID })
		if len(staying) == len(members) {
			return hostingShare{}, nil, common.Classify(common.ErrNotFound, errors.New("this app is not in the space"))
		}
		return share, staying, nil
	})
	p.releaseCopies(ctx, copies, user)
	return overview, err
}

// Delete takes every app out of a space, gives them back their limits, frees the space's share and deletes it.
func (p *Placement) Delete(ctx context.Context, spaceID string, revision int64, user types.Actor) (types.HostingOverview, error) {
	copies, err := p.spaces.Copies(ctx)
	if err != nil {
		return types.HostingOverview{}, err
	}
	overview, err := p.change(ctx, spaceID, revision, user, true, func(hostingShare, []Membership) (hostingShare, []Membership, error) {
		return hostingShare{}, nil, nil
	})
	p.releaseCopies(ctx, copies, user)
	return overview, err
}

// change records a space's new share and apps in one transaction, then sets the limits of the apps whose part
// changed. A limit Docker refuses leaves the app shown as not limited; setting the share again retries it.
func (p *Placement) change(ctx context.Context, spaceID string, revision int64, user types.Actor, deleting bool, edit placementEdit) (types.HostingOverview, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changes, err := p.record(ctx, func(tx *gorm.DB, state placementState) ([]placementChange, error) {
		return p.settle(tx, spaceID, revision, state, deleting, edit)
	})
	if err != nil {
		return types.HostingOverview{}, err
	}
	if applyErr := p.applyAll(ctx, changes, user); applyErr != nil {
		return types.HostingOverview{}, common.Classify(common.ErrConflict, fmt.Errorf("some limits could not be set: %w", applyErr))
	}
	return p.Overview(ctx)
}

// record reads the server and its apps, then records a change in one transaction. It returns the limits left to set.
func (p *Placement) record(ctx context.Context, write func(tx *gorm.DB, state placementState) ([]placementChange, error)) ([]placementChange, error) {
	observation, counted, err := p.spaces.observeCapacity(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := p.readApps(ctx, serverTotal(observation))
	if err != nil {
		return nil, err
	}
	state := placementState{apps: make(map[string]placementApp, len(apps)), counted: counted, observation: observation} //exhaustruct:enforce
	for _, app := range apps {
		state.apps[app.id] = app
	}
	var changes []placementChange
	err = p.spaces.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		changes, err = write(tx, state)
		return err
	})
	return changes, err
}

// applyAll sets every limit it can, and returns why the others could not be set.
func (p *Placement) applyAll(ctx context.Context, changes []placementChange, user types.Actor) error {
	var failures []error
	for _, change := range changes {
		limits := types.ContainerResourceLimits{MemoryMB: change.limits.memory / bytesPerMiB, CPUs: float64(change.limits.cpu) / float64(nanoCPUsPerCPU)} //exhaustruct:enforce
		if _, err := p.apply(ctx, change.container, limits, user); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", change.app, err))
		}
	}
	return errors.Join(failures...)
}

// settle writes the space's share, the parts of its apps and the server policy they fit in.
func (p *Placement) settle(tx *gorm.DB, spaceID string, revision int64, state placementState, deleting bool, edit placementEdit) ([]placementChange, error) {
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
	parts, err := splitShare(share, kept, state.apps)
	if err != nil {
		return nil, err
	}
	// Once they hold their part, the apps of the space no longer count among the others.
	observation := state.observation
	for _, member := range kept {
		counted := state.counted[state.apps[member.ProjectID].compose]
		observation.ExternalCPUNano -= counted.cpu
		observation.ExternalMemoryBytes -= counted.memory
	}
	if policy, err = p.fitPolicy(tx, policy, observation, share.cpu-oldCPU, share.memory-oldMemory); err != nil {
		return nil, err
	}
	if storeErr := storeReservation(tx, policy, spaceID, old, share); storeErr != nil {
		return nil, storeErr
	}
	var changes []placementChange
	keptIDs := make(map[string]bool, len(kept))
	for index, member := range kept {
		keptIDs[member.ProjectID] = true
		app := state.apps[member.ProjectID]
		switch {
		case app.membership != nil && app.membership.SpaceID != spaceID:
			return nil, errProjectLinked
		case app.membership == nil && (app.id == "" || app.reason != ""):
			return nil, errAppUnplaceable
		}
		given, giveErr := givePart(tx, member, app, parts[index])
		if giveErr != nil {
			return nil, giveErr
		}
		changes = append(changes, given...)
	}
	for _, member := range members {
		if keptIDs[member.ProjectID] {
			continue
		}
		if deleteErr := tx.Delete(&member).Error; deleteErr != nil {
			return nil, fmt.Errorf("take the app out of the space: %w", deleteErr)
		}
		changes = append(changes, formerLimits(member, state.apps[member.ProjectID])...)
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

// givePart records an app's part of its space and returns the limits to set on its containers. The first part an app
// gets also records the limits it had until then.
func givePart(tx *gorm.DB, member Membership, app placementApp, part hostingShare) ([]placementChange, error) {
	if member.CPUNano == 0 {
		member.PreviousLimits = make(map[string]ServiceLimits, len(app.containers))
		for _, container := range app.containers {
			member.PreviousLimits[container.service] = ServiceLimits{CPUNano: container.limits.cpu, MemoryBytes: container.limits.memory}
		}
	}
	_, full := holdsShare(app.containers, part)
	settled := full && member.CPUNano == part.cpu && member.MemoryBytes == part.memory
	member.CPUNano, member.MemoryBytes = part.cpu, part.memory
	if err := tx.Save(&member).Error; err != nil {
		return nil, fmt.Errorf("record the app's part of the space: %w", err)
	}
	// An app without containers now gets its part when it runs again and its share is set.
	if settled || len(app.containers) == 0 {
		return nil, nil
	}
	active := activeContainers(app.containers)
	return limitChanges(app.name, active, splitPart(part, active)), nil
}

// limitChanges returns the limits to change on an app's containers, starting with those that give memory back.
func limitChanges(app string, containers []placementContainer, limits []hostingShare) []placementChange {
	var less, more []placementChange
	for index, container := range containers {
		change := placementChange{app: app, container: container.id, limits: limits[index]}
		switch {
		case container.limits == limits[index]:
		case container.limits.memory == 0 || limits[index].memory < container.limits.memory:
			less = append(less, change)
		default:
			more = append(more, change)
		}
	}
	return append(less, more...)
}

// formerLimits returns the limits to set for an app that leaves its space to be as it was before joining.
func formerLimits(member Membership, app placementApp) []placementChange {
	if member.CPUNano == 0 {
		return nil
	}
	var changes []placementChange
	for _, container := range app.containers {
		previous := member.PreviousLimits[container.service]
		limits := hostingShare{cpu: previous.CPUNano, memory: previous.MemoryBytes}
		if container.limits != limits {
			changes = append(changes, placementChange{app: app.name, container: container.id, limits: limits})
		}
	}
	return changes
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

// serverTotal is all the CPU and memory of the server.
func serverTotal(observation types.HostingCapacityObservation) hostingShare {
	return hostingShare{cpu: observation.CPUCount * nanoCPUsPerCPU, memory: observation.MemoryTotalBytes}
}

// readApps lists Nestor's projects with their space and their containers.
func (p *Placement) readApps(ctx context.Context, server hostingShare) ([]placementApp, error) {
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
	containers, err := p.readContainers(ctx, server)
	if err != nil {
		return nil, err
	}
	self, selfErr := cgroup.CurrentContainerID()
	apps := make([]placementApp, 0, len(records))
	for _, record := range records {
		compose := cmp.Or(kit.FromPtr(record.ComposeProjectName), projects.NormalizeProjectName(record.Name))
		app := placementApp{ //exhaustruct:enforce
			membership: nil, id: record.ID, name: record.Name, compose: compose, reason: "", containers: containers[compose],
		}
		if membership, placed := byProject[record.ID]; placed {
			app.membership = &membership
		}
		switch {
		case len(app.containers) == 0:
			app.reason = reasonNotRunning
		case selfErr == nil && slices.ContainsFunc(app.containers, func(container placementContainer) bool { return container.id == self }):
			app.reason = reasonNestor
		}
		apps = append(apps, app)
	}
	return apps, nil
}

// readContainers reads the containers of every Compose project, with their limits and the memory they use now.
func (p *Placement) readContainers(ctx context.Context, server hostingShare) (map[string][]placementContainer, error) {
	return p.spaces.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (map[string][]placementContainer, error) {
		unreadable := common.Classify(common.ErrUnavailable, errors.New("the server's apps could not be read"))
		listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true, Filters: make(mobyClient.Filters).Add("label", "com.docker.compose.project")})
		if err != nil {
			return nil, unreadable
		}
		read := make([]*placementContainer, len(listed.Items))
		group, groupCtx := errgroup.WithContext(ctx)
		group.SetLimit(hostingStatsConcurrency)
		for index, item := range listed.Items {
			project, service := appContainer(item.Labels)
			if project == "" {
				continue
			}
			group.Go(func() error {
				inspected, inspectErr := compat.ContainerInspectWithCompatibility(groupCtx, cli, item.ID, mobyClient.ContainerInspectOptions{})
				if errdefs.IsNotFound(inspectErr) {
					return nil
				}
				if inspectErr != nil || inspected.Container.HostConfig == nil {
					return unreadable
				}
				cpu, memory := containerLimits(inspected.Container.HostConfig.Resources, server.cpu, server.memory)
				container := placementContainer{ //exhaustruct:enforce
					id: item.ID, service: service, limits: hostingShare{cpu: cpu, memory: memory},
					used: hostingShare{cpu: 0, memory: 0}, held: 0, cpuTime: 0, recentCPU: 0, readAt: time.Time{}, startedAt: time.Time{},
					running: inspected.Container.State != nil && inspected.Container.State.Running,
				}
				if container.running {
					read, sampleErr := readStats(groupCtx, cli, item.ID, mobyClient.ContainerStatsOptions{Stream: false, IncludePreviousSample: false})
					if errdefs.IsNotFound(sampleErr) {
						return nil
					}
					if sampleErr != nil {
						return unreadable
					}
					container.used.memory = int64(min(stats.BuildSample(read).MemoryUsageBytes, uint64(server.memory)))
					container.cpuTime, container.readAt = time.Duration(read.CPUStats.CPUUsage.TotalUsage), read.Read
					container.held = min(heldMemory(read.MemoryStats), server.memory)
					container.startedAt, _ = time.Parse(time.RFC3339Nano, inspected.Container.State.StartedAt)
				}
				read[index] = &container
				return nil
			})
		}
		if waitErr := group.Wait(); waitErr != nil {
			return nil, waitErr
		}
		containers := make(map[string][]placementContainer, len(listed.Items))
		for index, item := range listed.Items {
			if read[index] != nil {
				project, _ := appContainer(item.Labels)
				containers[project] = append(containers[project], *read[index])
			}
		}
		for _, app := range containers {
			levelServices(app)
		}
		return containers, nil
	})
}
