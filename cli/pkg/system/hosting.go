package system

import (
	"cmp"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	kit "kit.getarcane.app"

	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

func newHostingCapabilitiesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hosting-capabilities",
		Short: "Read the selected host's reported hosting capabilities",
		Long: "Read resource totals and announced resource controls from the selected host's Docker-compatible daemon. " +
			"Unknown values stay unknown. Reported support does not prove enforcement, and totals are not available hosting budgets.",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingCapabilities]{
				Method:         http.MethodGet,
				Path:           clitypes.SystemHostingCapabilities(c.EnvID()),
				FailureMessage: "failed to get hosting capabilities",
				Render:         renderHostingCapabilities,
			})
		},
	}
	cmdutil.SetScope(cmdutil.ScopeDestination, cmd)
	return cmd
}

func renderHostingCapabilities(data types.HostingCapabilities) error {
	output.Header("Hosting Capabilities")
	output.KeyValue("Observed At", data.ObservedAt.Format(time.RFC3339))
	output.KeyValue("Source", data.Source)
	output.KeyValue("Engine", data.Engine)
	for _, field := range []struct {
		label string
		value *string
	}{
		{label: "Server Version", value: data.ServerVersion},
		{label: "OS", value: data.OSType},
		{label: "Architecture", value: data.Architecture},
		{label: "Cgroup Version", value: data.CgroupVersion},
		{label: "Cgroup Driver", value: data.CgroupDriver},
		{label: "Storage Driver", value: data.StorageDriver},
	} {
		output.KeyValue(field.label, cmp.Or(kit.FromPtr(field.value), "unknown"))
	}

	cpuCount := "unknown"
	if data.CPUCount != nil {
		cpuCount = strconv.FormatInt(*data.CPUCount, 10)
	}
	output.KeyValue("CPU Total", cpuCount)
	for _, field := range []struct {
		label string
		bytes *int64
	}{
		{label: "Memory Total", bytes: data.MemoryTotalBytes},
		{label: "Storage Total", bytes: data.StorageTotalBytes},
		{label: "Storage Available", bytes: data.StorageAvailableBytes},
	} {
		value := "unknown"
		if field.bytes != nil {
			value = output.Bytes(*field.bytes)
		}
		output.KeyValue(field.label, value)
	}
	output.KeyValue("CPU Limit Support", data.CPULimit)
	output.KeyValue("RAM Limit Support", data.MemoryLimit)
	output.KeyValue("Swap Limit Support", data.SwapLimit)
	output.KeyValue("Rootless Mode", data.Rootless)
	output.KeyValue("Storage Quota", data.StorageQuota)
	output.KeyValue("Admission Ready", data.AdmissionReady)
	output.KeyValue("Budgets Enforced", data.BudgetsEnforced)
	output.Info("Totals describe the selected daemon's host; they are not free or admitted capacity.")
	output.Info("reported means announced support; enforcement has not been tested.")

	if len(data.Reasons) == 0 {
		return nil
	}
	rows := make([][]string, len(data.Reasons))
	for i, reason := range data.Reasons {
		rows[i] = []string{reason.Resource, reason.Code, reason.Message}
	}
	return output.Table([]string{"RESOURCE", "REASON", "DETAIL"}, rows)
}
