package projects

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

func newHostingCapacityCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hosting-capacity",
		Short: "Read or configure one agent's hosting capacity policy",
		Long: "Configure a CPU/RAM envelope and explicit reserves for the host and existing containers. " +
			"Available capacity is computed within this policy; it is not measured free CPU or memory, and no container limits are applied.",
	}
	cmd.AddCommand(newHostingCapacityGetCmd(), newHostingCapacityConfigureCmd())
	cmdutil.SetScope(cmdutil.ScopeDestination, cmd)
	return cmd
}

func newHostingCapacityGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "get",
		Short:        "Read the hosting capacity policy and admission readiness",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingCapacity]{
				Method:         http.MethodGet,
				Path:           clitypes.ProjectHostingCapacity(c.EnvID()),
				FailureMessage: "failed to get hosting capacity",
				Render:         renderHostingCapacity,
			})
		},
	}
}

func newHostingCapacityConfigureCmd() *cobra.Command {
	var opts struct {
		cpuCapacity              float64
		hostCPUReserve           float64
		externalCPUReserve       float64
		memoryCapacityMiB        int64
		hostMemoryReserveMiB     int64
		externalMemoryReserveMiB int64
		revision                 int64
	}
	cmd := &cobra.Command{
		Use:          "configure",
		Short:        "Configure a hosting capacity policy at an expected revision",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.revision < 1 {
				return errors.New("--revision must be positive; read the current value with projects hosting-capacity get")
			}
			request := types.ConfigureHostingCapacity{ //exhaustruct:enforce
				ExternalCPUReserve:       &opts.externalCPUReserve,
				ExternalMemoryReserveMiB: &opts.externalMemoryReserveMiB,
				Revision:                 opts.revision,
				CPUCapacity:              opts.cpuCapacity,
				MemoryCapacityMiB:        opts.memoryCapacityMiB,
				HostCPUReserve:           opts.hostCPUReserve,
				HostMemoryReserveMiB:     opts.hostMemoryReserveMiB,
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingCapacity]{
				Method:         http.MethodPut,
				Path:           clitypes.ProjectHostingCapacity(c.EnvID()),
				Body:           request,
				FailureMessage: "failed to configure hosting capacity",
				Render:         renderHostingCapacity,
			})
		},
	}
	cmd.Flags().Int64Var(&opts.revision, "revision", 0, "Expected current policy revision (required)")
	cmd.Flags().Float64Var(&opts.cpuCapacity, "cpu-capacity", 0, "CPU envelope in cores, fractions allowed (required)")
	cmd.Flags().Int64Var(&opts.memoryCapacityMiB, "memory-capacity-mib", 0, "Memory envelope in MiB (required)")
	cmd.Flags().Float64Var(&opts.hostCPUReserve, "host-cpu-reserve", 0, "CPU allowance kept for the host, in cores (required)")
	cmd.Flags().Int64Var(&opts.hostMemoryReserveMiB, "host-memory-reserve-mib", 0, "Memory allowance kept for the host, in MiB (required)")
	cmd.Flags().Float64Var(&opts.externalCPUReserve, "external-cpu-reserve", 0, "CPU allowance for existing containers; provide 0 explicitly when applicable (required)")
	cmd.Flags().Int64Var(&opts.externalMemoryReserveMiB, "external-memory-reserve-mib", 0, "Memory allowance for existing containers, in MiB; provide 0 explicitly when applicable (required)")
	for _, name := range []string{
		"revision", "cpu-capacity", "memory-capacity-mib", "host-cpu-reserve", "host-memory-reserve-mib",
		"external-cpu-reserve", "external-memory-reserve-mib",
	} {
		_ = cmd.MarkFlagRequired(name)
	}
	return cmd
}

func renderHostingCapacity(data types.HostingCapacity) error {
	output.Header("Hosting Capacity Policy")
	output.KeyValue("Configured", data.Configured)
	output.KeyValue("Policy Revision", data.Revision)
	if data.UpdatedAt != nil {
		output.KeyValue("Updated At", data.UpdatedAt.Format(time.RFC3339))
	}
	output.KeyValue("Admission Ready", data.AdmissionReady)
	output.KeyValue("Budgets Enforced", data.BudgetsEnforced)
	if err := output.Table([]string{"POLICY", "CPU CORES", "MEMORY"}, [][]string{
		{"Envelope", formatHostingCPU(data.CPUCapacityNano), output.Bytes(data.MemoryCapacityBytes)},
		{"Host reserve", formatHostingCPU(data.HostCPUReserveNano), output.Bytes(data.HostMemoryReserveBytes)},
		{"Existing-container reserve", formatHostingCPU(data.ExternalCPUReserveNano), output.Bytes(data.ExternalMemoryReserveBytes)},
		{"Hosting reservations", formatHostingCPU(data.ReservedCPUNano), output.Bytes(data.ReservedMemoryBytes)},
		{"Available within policy", formatHostingCPU(data.AvailableCPUNano), output.Bytes(data.AvailableMemoryBytes)},
	}); err != nil {
		return err
	}
	output.Info("Available means unreserved inside this policy, not measured free CPU or memory. Reservations do not apply container limits.")
	if data.Observation != nil {
		output.KeyValue("Observed At", data.Observation.ObservedAt.Format(time.RFC3339))
		output.KeyValue("Host CPU Total", data.Observation.CPUCount)
		output.KeyValue("Host RAM Total", output.Bytes(data.Observation.MemoryTotalBytes))
		output.KeyValue("Existing Containers", data.Observation.ContainerCount)
		output.KeyValue("Existing Containers CPU", formatHostingCPU(data.Observation.ExternalCPUNano))
		output.KeyValue("Existing Containers RAM", output.Bytes(data.Observation.ExternalMemoryBytes))
		if data.Observation.MeasuredCount > 0 {
			output.KeyValue("Estimated From Use", fmt.Sprintf("%d containers: %s CPU, %s", data.Observation.MeasuredCount,
				formatHostingCPU(data.Observation.EstimatedCPUNano), output.Bytes(data.Observation.EstimatedMemoryBytes)))
		}
	} else {
		output.KeyValue("Observation", "unavailable")
	}
	if len(data.Reasons) == 0 {
		return nil
	}
	rows := make([][]string, len(data.Reasons))
	for i, reason := range data.Reasons {
		rows[i] = []string{reason.Resource, reason.Code, reason.Message}
	}
	return output.Table([]string{"RESOURCE", "REASON", "DETAIL"}, rows)
}

func formatHostingCPU(nano int64) string {
	if nano%1_000_000_000 == 0 {
		return strconv.FormatInt(nano/1_000_000_000, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%09d", nano/1_000_000_000, nano%1_000_000_000), "0")
}
