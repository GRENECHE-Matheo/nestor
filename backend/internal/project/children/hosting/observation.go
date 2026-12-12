package hosting

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	mobySystem "github.com/moby/moby/api/types/system"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker/compat"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/types/v3"
)

type (
	hostingInventory struct {
		ids         []string
		cpu, memory int64
	}

	inventoryLimitError struct {
		reason types.HostingCapabilityReason
	}
)

const (
	hostingObservationMaxAge = 30 * time.Second
	hostingInventoryLimit    = 256
)

func (s *Spaces) observeCapacity(ctx context.Context) (types.HostingCapacityObservation, error) {
	if !s.docker.LocalDockerEnabled() {
		return types.HostingCapacityObservation{}, common.Classify(common.ErrUnavailable, errors.New("the hosting engine is unavailable"))
	}
	ctx, cancel := context.WithTimeout(ctx, min(hostingObservationMaxAge, s.docker.CallTimeout(dockerInternal.TimeoutDockerAPI)))
	defer cancel()
	observedAt := time.Now().UTC()
	observation, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (types.HostingCapacityObservation, error) {
		before, infoErr := cli.Info(ctx, mobyClient.InfoOptions{})
		if infoErr != nil {
			return types.HostingCapacityObservation{}, infoErr
		}
		if capabilityErr := validateAdmissionEngine(before.Info); capabilityErr != nil {
			return types.HostingCapacityObservation{}, capabilityErr
		}
		inventory, inventoryErr := observeHostingInventory(ctx, cli, before.Info)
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
		return types.HostingCapacityObservation{ //exhaustruct:enforce
			ObservedAt:          observedAt,
			EngineFingerprint:   kit.SHA256Hex(strings.TrimSpace(before.Info.ID)),
			CPUCount:            int64(before.Info.NCPU),
			MemoryTotalBytes:    before.Info.MemTotal,
			ExternalCPUNano:     inventory.cpu,
			ExternalMemoryBytes: inventory.memory,
			ContainerCount:      int64(len(inventory.ids)),
		}, nil
	})
	if err != nil {
		if errors.Is(err, common.ErrConflict) {
			return types.HostingCapacityObservation{}, err
		}
		return types.HostingCapacityObservation{}, common.Classify(common.ErrUnavailable, errors.New("the hosting engine could not be observed"))
	}
	return observation, nil
}

func (e *inventoryLimitError) Error() string {
	return e.reason.Message
}

func observeHostingInventory(ctx context.Context, cli *mobyClient.Client, info mobySystem.Info) (hostingInventory, error) {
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
	ids := make([]string, 0, len(listed.Items))
	var externalCPU, externalMemory int64
	for _, container := range listed.Items {
		if container.ID == "" {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory has an unknown identity"))
		}
		inspected, inspectErr := compat.ContainerInspectWithCompatibility(ctx, cli, container.ID, mobyClient.ContainerInspectOptions{})
		if inspectErr != nil {
			return hostingInventory{}, inspectErr
		}
		if inspected.Container.ID != container.ID || inspected.Container.HostConfig == nil {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory could not be established"))
		}
		host := inspected.Container.HostConfig
		if host.NanoCPUs <= 0 && (host.CPUQuota != 0 || host.CPUPeriod != 0) {
			return hostingInventory{}, common.Classify(common.ErrConflict, &inventoryLimitError{
				reason: types.HostingCapabilityReason{ //exhaustruct:enforce
					Code: "container_cpu_limit_unsupported", Resource: "cpu",
					Message: fmt.Sprintf("Container %s uses CPU quota/period without an announced NanoCPUs limit; this admission phase cannot account for it.", container.ID),
				},
			})
		}
		// Nestor's live "No limit" uses the host total. It cannot coexist with a strict host reserve.
		if host.NanoCPUs <= 0 || host.NanoCPUs >= int64(info.NCPU)*nanoCPUsPerCPU {
			return hostingInventory{}, common.Classify(common.ErrConflict, &inventoryLimitError{
				reason: types.HostingCapabilityReason{ //exhaustruct:enforce
					Code: "container_cpu_unbounded", Resource: "cpu",
					Message: fmt.Sprintf("Container %s has no CPU limit below the engine total (including No limit). "+
						"Set an explicit smaller limit before Hosting admission; this container cannot be counted as zero.", container.ID),
				},
			})
		}
		if host.Memory <= 0 || host.Memory >= info.MemTotal {
			return hostingInventory{}, common.Classify(common.ErrConflict, &inventoryLimitError{
				reason: types.HostingCapabilityReason{ //exhaustruct:enforce
					Code: "container_memory_unbounded", Resource: "memory",
					Message: fmt.Sprintf("Container %s has no memory limit below the engine total (including No limit). "+
						"Set an explicit smaller limit before Hosting admission; this container cannot be counted as zero.", container.ID),
				},
			})
		}
		if host.NanoCPUs > math.MaxInt64-externalCPU || host.Memory > math.MaxInt64-externalMemory {
			return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("existing container resource limits exceed the accounting range"))
		}
		externalCPU += host.NanoCPUs
		externalMemory += host.Memory
		ids = append(ids, container.ID)
	}
	slices.Sort(ids)
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory contains duplicate identities"))
	}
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
	if !slices.Equal(ids, afterIDs) {
		return hostingInventory{}, common.Classify(common.ErrConflict, errors.New("the hosting container inventory changed during observation"))
	}
	return hostingInventory{ //exhaustruct:enforce
		ids: ids, cpu: externalCPU, memory: externalMemory,
	}, nil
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
