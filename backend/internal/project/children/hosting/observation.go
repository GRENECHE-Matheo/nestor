package hosting

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobySystem "github.com/moby/moby/api/types/system"
	mobyClient "github.com/moby/moby/client"
	"golang.org/x/sync/errgroup"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/docker/compat"
	"kit.getarcane.app/docker/streams/stats"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	hostingInventory struct {
		// What each Compose project counts for in cpu and memory.
		projects    map[string]hostingShare
		ids         []string
		cpu, memory int64
		// The part of cpu and memory estimated from what running containers without a limit use now.
		estimatedCPU, estimatedMemory int64
		measured, uncounted           int64
	}

	// hostingShare is the part of a space an app holds, keyed by its Compose project name.
	hostingShare struct {
		cpu, memory int64
	}

	// observedContainer is a container as the inventory counts it, with its Compose project if an app owns it.
	observedContainer struct {
		project string
		placementContainer
	}

	// containerUse is the CPU and memory a container used when it was measured.
	containerUse struct {
		cpu, memory int64
	}

	// unlimitedContainer is a running container with no CPU or memory limit below the engine totals.
	unlimitedContainer struct {
		id, project string
		cpu, memory bool
	}
)

const (
	hostingObservationMaxAge = 30 * time.Second
	hostingInventoryLimit    = 256
	inventoryTries           = 4
	inventoryPause           = 250 * time.Millisecond
	// A running container without a limit counts as what it uses now plus a margin: twice its CPU (at least
	// 0.05 CPU, and half the server for all of them at most) and a quarter more memory plus 32 MiB. It is an
	// estimate, not a limit Docker enforces.
	estimatedCPUFloorNano = nanoCPUsPerCPU / 20
	estimatedMemoryMargin = 32 * bytesPerMiB
	// Docker takes a second to measure a container's CPU, so a server's containers are measured together.
	hostingStatsConcurrency = 64
	// Compose reads CPU limits as 32-bit floats: after a redeploy a limit can differ from its share by a few billionths.
	shareCPUTolerance = int64(1_000_000)
	memberShares      = `SELECT p.name, p.compose_project_name, m.cpu_nano, m.memory_bytes
FROM hosting_space_projects m JOIN projects p ON p.id = m.project_id WHERE m.cpu_nano > 0 AND m.memory_bytes > 0`
)

var errInventoryChanged = common.Classify(common.ErrConflict, errors.New("the hosting container inventory changed during observation"))

// observeCapacity measures the server and what the apps in no space hold or use, with the part of it each Compose
// project counts for.
func (s *Spaces) observeCapacity(ctx context.Context) (types.HostingCapacityObservation, map[string]hostingShare, error) {
	if !s.docker.LocalDockerEnabled() {
		return types.HostingCapacityObservation{}, nil, common.Classify(common.ErrUnavailable, errors.New("the hosting engine is unavailable"))
	}
	ctx, cancel := context.WithTimeout(ctx, min(hostingObservationMaxAge, s.docker.CallTimeout(dockerInternal.TimeoutDockerAPI)))
	defer cancel()
	observedAt := time.Now().UTC()
	shares, err := s.memberShares(ctx)
	if err != nil {
		return types.HostingCapacityObservation{}, nil, err
	}
	var counted map[string]hostingShare
	observation, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (types.HostingCapacityObservation, error) {
		before, infoErr := cli.Info(ctx, mobyClient.InfoOptions{})
		if infoErr != nil {
			return types.HostingCapacityObservation{}, infoErr
		}
		if capabilityErr := validateAdmissionEngine(before.Info); capabilityErr != nil {
			return types.HostingCapacityObservation{}, capabilityErr
		}
		inventory, inventoryErr := s.observeInventory(ctx, cli, before.Info, shares)
		// Containers come and go, such as the ones that copy data: one that did meanwhile does not make the server unreadable.
		for try := 1; errors.Is(inventoryErr, errInventoryChanged) && try < inventoryTries; try++ {
			select {
			case <-ctx.Done():
				return types.HostingCapacityObservation{}, ctx.Err()
			case <-time.After(inventoryPause):
			}
			inventory, inventoryErr = s.observeInventory(ctx, cli, before.Info, shares)
		}
		if inventoryErr != nil {
			return types.HostingCapacityObservation{}, inventoryErr
		}
		after, finalInfoErr := cli.Info(ctx, mobyClient.InfoOptions{})
		if finalInfoErr != nil {
			return types.HostingCapacityObservation{}, finalInfoErr
		}
		if capabilityErr := validateAdmissionEngine(after.Info); capabilityErr != nil {
			return types.HostingCapacityObservation{}, capabilityErr
		}
		if before.Info.ID != after.Info.ID || before.Info.NCPU != after.Info.NCPU || before.Info.MemTotal != after.Info.MemTotal {
			return types.HostingCapacityObservation{}, common.Classify(common.ErrConflict, errors.New("hosting engine identity or capacity changed during observation"))
		}
		counted = inventory.projects
		return types.HostingCapacityObservation{ //exhaustruct:enforce
			ObservedAt:           observedAt,
			EngineFingerprint:    kit.SHA256Hex(strings.TrimSpace(before.Info.ID)),
			CPUCount:             int64(before.Info.NCPU),
			MemoryTotalBytes:     before.Info.MemTotal,
			ExternalCPUNano:      inventory.cpu,
			ExternalMemoryBytes:  inventory.memory,
			EstimatedCPUNano:     inventory.estimatedCPU,
			EstimatedMemoryBytes: inventory.estimatedMemory,
			ContainerCount:       int64(len(inventory.ids)),
			MeasuredCount:        inventory.measured,
			UncountedCount:       inventory.uncounted,
		}, nil
	})
	if err != nil {
		if errors.Is(err, common.ErrConflict) {
			return types.HostingCapacityObservation{}, nil, err
		}
		return types.HostingCapacityObservation{}, nil, common.Classify(common.ErrUnavailable, errors.New("the hosting engine could not be observed"))
	}
	return observation, counted, nil
}

// memberShares returns the share of every app placed in a space. The containers of an app that holds its share are
// counted in its space's reservation, not with the other apps.
func (s *Spaces) memberShares(ctx context.Context) (map[string]hostingShare, error) {
	var rows []struct {
		ComposeProjectName *string
		Name               string
		CPUNano            int64
		MemoryBytes        int64
	}
	if err := s.db.WithContext(ctx).Raw(memberShares).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read hosting app shares: %w", err)
	}
	shares := make(map[string]hostingShare, len(rows))
	for _, row := range rows {
		shares[cmp.Or(kit.FromPtr(row.ComposeProjectName), projects.NormalizeProjectName(row.Name))] = hostingShare{cpu: row.CPUNano, memory: row.MemoryBytes}
	}
	return shares, nil
}

func (s *Spaces) observeInventory(ctx context.Context, cli *mobyClient.Client, info mobySystem.Info, shares map[string]hostingShare) (hostingInventory, error) {
	listed, listErr := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true, Limit: hostingInventoryLimit + 1})
	if listErr != nil {
		return hostingInventory{}, listErr
	}
	if listed.Items == nil {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory is missing"))
	}
	if len(listed.Items) > hostingInventoryLimit {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("hosting admission supports at most 256 existing containers"))
	}
	cpuTotal := int64(info.NCPU) * nanoCPUsPerCPU
	inventory := hostingInventory{ids: make([]string, 0, len(listed.Items)), projects: make(map[string]hostingShare, len(listed.Items))}
	containers := make([]observedContainer, 0, len(listed.Items))
	placed := make(map[string][]placementContainer, len(shares))
	for _, container := range listed.Items {
		if container.ID == "" {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory has an unknown identity"))
		}
		inspected, inspectErr := compat.ContainerInspectWithCompatibility(ctx, cli, container.ID, mobyClient.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) {
			return hostingInventory{}, errInventoryChanged
		}
		if inspectErr != nil {
			return hostingInventory{}, inspectErr
		}
		if inspected.Container.ID != container.ID || inspected.Container.HostConfig == nil {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory could not be established"))
		}
		inventory.ids = append(inventory.ids, container.ID)
		project, service := appContainer(kit.FromPtr(inspected.Container.Config).Labels)
		cpu, memory := containerLimits(inspected.Container.HostConfig.Resources, cpuTotal, info.MemTotal)
		observed := observedContainer{ //exhaustruct:enforce
			project: project,
			placementContainer: placementContainer{ //exhaustruct:enforce
				id: container.ID, service: service, limits: hostingShare{cpu: cpu, memory: memory},
				used: hostingShare{cpu: 0, memory: 0}, held: 0, cpuTime: 0, recentCPU: 0, readAt: time.Time{}, startedAt: time.Time{},
				running: inspected.Container.State != nil && inspected.Container.State.Running,
			},
		}
		containers = append(containers, observed)
		if _, member := shares[project]; member {
			placed[project] = append(placed[project], observed.placementContainer)
		}
	}
	var unlimited []unlimitedContainer
	for _, container := range containers {
		if held, _ := holdsShare(placed[container.project], shares[container.project]); held {
			continue
		}
		cpu, memory := container.limits.cpu, container.limits.memory
		if cpu > math.MaxInt64-inventory.cpu || memory > math.MaxInt64-inventory.memory {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("existing container resource limits exceed the accounting range"))
		}
		inventory.cpu += cpu
		inventory.memory += memory
		inventory.projects[container.project] = inventory.projects[container.project].plus(cpu, memory)
		// Nestor's "No limit" uses the engine totals: like no limit at all, it is counted from what the container uses.
		if cpu == 0 || memory == 0 {
			if container.running {
				unlimited = append(unlimited, unlimitedContainer{id: container.id, project: container.project, cpu: cpu == 0, memory: memory == 0})
			} else {
				inventory.uncounted++
			}
		}
	}
	slices.Sort(inventory.ids)
	if len(slices.Compact(slices.Clone(inventory.ids))) != len(inventory.ids) {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory contains duplicate identities"))
	}
	estimates, estimateErr := s.estimateUnlimited(ctx, cli, info, unlimited)
	if estimateErr != nil {
		return hostingInventory{}, estimateErr
	}
	for index, estimate := range estimates {
		if estimate.cpu > math.MaxInt64-inventory.cpu || estimate.memory > math.MaxInt64-inventory.memory {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("existing container resource use exceeds the accounting range"))
		}
		inventory.cpu += estimate.cpu
		inventory.memory += estimate.memory
		inventory.estimatedCPU += estimate.cpu
		inventory.estimatedMemory += estimate.memory
		project := unlimited[index].project
		inventory.projects[project] = inventory.projects[project].plus(estimate.cpu, estimate.memory)
	}
	inventory.measured = int64(len(unlimited))
	relisted, relistErr := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true, Limit: hostingInventoryLimit + 1})
	if relistErr != nil {
		return hostingInventory{}, relistErr
	}
	if relisted.Items == nil {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory is missing"))
	}
	afterIDs := make([]string, 0, len(relisted.Items))
	for _, container := range relisted.Items {
		afterIDs = append(afterIDs, container.ID)
	}
	slices.Sort(afterIDs)
	if !slices.Equal(inventory.ids, afterIDs) {
		return hostingInventory{}, errInventoryChanged
	}
	return inventory, nil
}

// appContainer returns the Compose project and service a container runs for, or nothing for a container of no app and
// for one started for a single task.
func appContainer(labels map[string]string) (project, service string) {
	if labels[api.HookLabel] != "" || labels[projects.JobRunLabel] != "" || labels[api.OneoffLabel] == "True" {
		return "", ""
	}
	return docker.ComposeProjectLabel(labels), docker.ComposeServiceLabel(labels)
}

// containerLimits returns the CPU and memory limits Docker enforces on a container, or zero for a resource
// without a limit below the engine totals.
func containerLimits(resources mobyContainer.Resources, cpuTotal, memoryTotal int64) (cpu, memory int64) {
	cpu = resources.NanoCPUs
	if cpu <= 0 && resources.CPUQuota > 0 && resources.CPUPeriod > 0 && resources.CPUQuota <= math.MaxInt64/nanoCPUsPerCPU {
		cpu = resources.CPUQuota * nanoCPUsPerCPU / resources.CPUPeriod
	}
	if cpu <= 0 || cpu >= cpuTotal {
		cpu = 0
	}
	memory = resources.Memory
	if memory <= 0 || memory >= memoryTotal {
		memory = 0
	}
	return cpu, memory
}

// estimateUnlimited measures what each running container without a limit uses now and adds the margin.
func (s *Spaces) estimateUnlimited(ctx context.Context, cli *mobyClient.Client, info mobySystem.Info, containers []unlimitedContainer) ([]hostingShare, error) {
	estimates := make([]hostingShare, len(containers))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(hostingStatsConcurrency)
	for index, container := range containers {
		group.Go(func() error {
			use, _, useErr := s.uses.GetOrLoad(container.id, func(id string) (containerUse, bool, error) {
				// Other requests may wait for this measure: it outlives the one that started it.
				measureCtx, cancel := context.WithTimeout(context.WithoutCancel(groupCtx), hostingObservationMaxAge)
				defer cancel()
				read, sampleErr := readStats(measureCtx, cli, id, mobyClient.ContainerStatsOptions{Stream: false, IncludePreviousSample: true})
				sample := stats.BuildSample(read)
				return containerUse{
					cpu:    int64(sample.CPUTenths) * int64(info.NCPU) * nanoCPUsPerCPU / 1000,
					memory: int64(min(sample.MemoryUsageBytes, uint64(info.MemTotal))),
				}, true, sampleErr
			})
			if errdefs.IsNotFound(useErr) {
				return errInventoryChanged
			}
			if useErr != nil {
				return useErr
			}
			if container.cpu {
				estimates[index].cpu = max(2*use.cpu, estimatedCPUFloorNano)
			}
			if container.memory {
				estimates[index].memory = use.memory*5/4 + estimatedMemoryMargin
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	shareProcessor(estimates, int64(info.NCPU)*nanoCPUsPerCPU/2)
	return estimates, nil
}

// shareProcessor brings the CPU of all the estimates down to the given amount. Docker divides the processor between the
// containers that ask for it, so a busy moment, such as a build, is no reason to find the server full.
func shareProcessor(estimates []hostingShare, most int64) {
	var total int64
	for _, estimate := range estimates {
		total += estimate.cpu
	}
	if total <= most {
		return
	}
	for index := range estimates {
		estimates[index].cpu = int64(float64(estimates[index].cpu) / float64(total) * float64(most))
	}
}

func readStats(ctx context.Context, cli *mobyClient.Client, id string, options mobyClient.ContainerStatsOptions) (mobyContainer.StatsResponse, error) {
	response, err := cli.ContainerStats(ctx, id, options)
	if err != nil {
		return mobyContainer.StatsResponse{}, err
	}
	defer func() { _ = response.Body.Close() }()
	var read mobyContainer.StatsResponse
	if decodeErr := json.UnmarshalDecode(jsontext.NewDecoder(response.Body), &read); decodeErr != nil {
		return mobyContainer.StatsResponse{}, decodeErr
	}
	return read, nil
}

func validateAdmissionEngine(info mobySystem.Info) error {
	if strings.TrimSpace(info.ID) == "" || !strings.EqualFold(strings.TrimSpace(info.OSType), "linux") ||
		info.NCPU <= 0 || int64(info.NCPU) > maxCPUs || info.MemTotal <= 0 || !info.CPUCfsPeriod || !info.CPUCfsQuota || !info.MemoryLimit {
		return common.Classify(common.ErrConflict, errors.New("hosting admission requires a known Linux engine, positive CPU and memory totals, and announced CPU and memory limit support"))
	}
	for _, option := range info.SecurityOptions {
		switch strings.TrimSpace(option) {
		case "rootless", "name=rootless":
			if strings.TrimSpace(info.CgroupVersion) != "2" || strings.TrimSpace(info.CgroupDriver) != "systemd" {
				return common.Classify(common.ErrConflict, errors.New("rootless hosting admission requires reported cgroup v2 and systemd support"))
			}
		}
	}
	return nil
}

func (h hostingShare) plus(cpu, memory int64) hostingShare {
	return hostingShare{cpu: h.cpu + cpu, memory: h.memory + memory}
}
