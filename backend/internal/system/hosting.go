package system

import (
	"context"
	"fmt"
	"strings"
	"time"

	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/types/v3"
)

const (
	hostingCapabilityReported = "reported"
	hostingCapabilityUnknown  = "unknown"
)

func (s *SystemService) GetHostingCapabilities(ctx context.Context) (types.HostingCapabilities, error) {
	if !s.dockerService.LocalDockerEnabled() {
		return types.HostingCapabilities{}, common.ErrLocalDockerDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, s.dockerService.CallTimeout(dockerInternal.TimeoutDockerAPI))
	defer cancel()
	result, err := s.dockerService.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.SystemInfoResult, error) {
		return cli.Info(ctx, mobyClient.InfoOptions{})
	})
	if err != nil {
		return types.HostingCapabilities{}, common.Classify(common.ErrUnavailable, fmt.Errorf("failed to read hosting capabilities: %w", err))
	}
	info := result.Info
	serverVersion := strings.TrimSpace(info.ServerVersion)
	osType := strings.TrimSpace(info.OSType)
	architecture := strings.TrimSpace(info.Architecture)
	cgroupVersion := strings.TrimSpace(info.CgroupVersion)
	cgroupDriver := strings.TrimSpace(info.CgroupDriver)
	storageDriver := strings.TrimSpace(info.Driver)
	cpuLimit := kit.Ternary(strings.EqualFold(osType, "linux") && info.CPUCfsPeriod && info.CPUCfsQuota, hostingCapabilityReported, hostingCapabilityUnknown)
	memoryLimit := kit.Ternary(info.MemoryLimit, hostingCapabilityReported, hostingCapabilityUnknown)
	swapLimit := kit.Ternary(info.SwapLimit, hostingCapabilityReported, hostingCapabilityUnknown)
	rootless := hostingCapabilityUnknown
	for _, option := range info.SecurityOptions {
		switch strings.TrimSpace(option) {
		case "rootless", "name=rootless":
			rootless = hostingCapabilityReported
		}
	}

	reasons := []types.HostingCapabilityReason{
		{ //exhaustruct:enforce
			Code: "admission_policy_unchecked", Resource: "admission",
			Message: "Resource admission uses a separate hosting capacity policy; this diagnostic does not evaluate it.",
		},
		{ //exhaustruct:enforce
			Code: "limits_unverified", Resource: "limits",
			Message: "Reported limit support has not been verified by running a workload.",
		},
		{ //exhaustruct:enforce
			Code: "storage_capacity_unknown", Resource: "storage",
			Message: "The engine info endpoint does not measure total or available persistent storage.",
		},
		{ //exhaustruct:enforce
			Code: "storage_quota_unconfigured", Resource: "storage",
			Message: "No persistent storage quota provider is configured.",
		},
	}
	if info.NCPU <= 0 {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "cpu_capacity_unknown", Resource: "cpu", Message: "The engine did not report a positive logical CPU count.",
		})
	}
	if info.MemTotal <= 0 {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "memory_capacity_unknown", Resource: "memory", Message: "The engine did not report a positive total memory size.",
		})
	}
	if cpuLimit == hostingCapabilityUnknown {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "cpu_limit_unknown", Resource: "cpu", Message: "Linux CPU period and quota support was not fully reported.",
		})
	}
	if memoryLimit == hostingCapabilityUnknown {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "memory_limit_unknown", Resource: "memory", Message: "Memory limit support was not reported.",
		})
	}
	if swapLimit == hostingCapabilityUnknown {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "swap_limit_unknown", Resource: "swap", Message: "Swap limit support was not reported.",
		})
	}
	if cgroupVersion == "" || cgroupDriver == "" {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "cgroup_details_unknown", Resource: "cgroup", Message: "The cgroup version or driver was not reported.",
		})
	}
	switch {
	case rootless == hostingCapabilityUnknown:
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "rootless_unknown", Resource: "rootless", Message: "Rootless mode was not explicitly reported; rootful mode is not inferred.",
		})
	case cgroupVersion != "2" || cgroupDriver != "systemd":
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "rootless_cgroup_requirements", Resource: "cgroup",
			Message: "Rootless resource limits require cgroup v2, systemd and delegated controllers; these requirements are not established.",
		})
	default:
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "rootless_delegation_unverified", Resource: "cgroup",
			Message: "Controller delegation has not been verified for this rootless engine.",
		})
	}
	if !strings.EqualFold(osType, "linux") {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "platform_unqualified", Resource: "engine", Message: "This diagnostic has not established a Linux host for resource enforcement.",
		})
	}

	// Keep daemon totals distinct from Nestor's own cgroups, which may be on another host.
	return types.HostingCapabilities{ //exhaustruct:enforce
		ObservedAt:            time.Now().UTC(),
		Source:                "docker-info",
		Engine:                "docker-compatible",
		ServerVersion:         kit.Ternary(serverVersion != "", new(serverVersion), nil),
		OSType:                kit.Ternary(osType != "", new(osType), nil),
		Architecture:          kit.Ternary(architecture != "", new(architecture), nil),
		CPUCount:              kit.Ternary(info.NCPU > 0, new(int64(info.NCPU)), nil),
		MemoryTotalBytes:      kit.Ternary(info.MemTotal > 0, new(info.MemTotal), nil),
		CgroupVersion:         kit.Ternary(cgroupVersion != "", new(cgroupVersion), nil),
		CgroupDriver:          kit.Ternary(cgroupDriver != "", new(cgroupDriver), nil),
		Rootless:              rootless,
		CPULimit:              cpuLimit,
		MemoryLimit:           memoryLimit,
		SwapLimit:             swapLimit,
		StorageDriver:         kit.Ternary(storageDriver != "", new(storageDriver), nil),
		StorageTotalBytes:     nil,
		StorageAvailableBytes: nil,
		StorageQuota:          "unconfigured",
		AdmissionReady:        false,
		BudgetsEnforced:       false,
		Reasons:               reasons,
	}, nil
}
