package projects

import (
	"fmt"

	"github.com/spf13/cobra"

	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

func newPrepareHostingCmd() *cobra.Command {
	var request types.PrepareHostingProject
	cmd := &cobra.Command{
		Use:   "prepare-hosting",
		Short: "Prepare a Compose file for a local hosting project without deploying it",
		Long: "Validate a single-service hosting configuration and write its Compose YAML to stdout. No project is created or started. " +
			"CPU and memory are container limits, not reserved capacity. Storage budgets are indicative and remote access is not configured.",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			prepared, err := c.PostJSON[types.HostingProjectPreparation](cmd.Context(), clitypes.ProjectHostingPreview(c.EnvID()), request)
			if err != nil {
				return fmt.Errorf("failed to prepare hosting project: %w", err)
			}
			if cmdutil.JSONOutputEnabled(cmd) {
				return cmdutil.PrintJSON(prepared.Data)
			}
			if _, printErr := fmt.Fprintln(output.Stderr(), "Preparation only: no project was created or started, no resources were reserved, and no remote URL was configured."); printErr != nil {
				return printErr
			}
			if prepared.Data.StorageBudgetMiB > 0 {
				if _, printErr := fmt.Fprintf(output.Stderr(), "Storage budget: %d MiB (indicative only; no disk quota is enforced).\n", prepared.Data.StorageBudgetMiB); printErr != nil {
					return printErr
				}
			}
			_, err = fmt.Fprint(output.Stdout(), prepared.Data.ComposeContent)
			return err
		},
	}
	cmd.Flags().StringVar(&request.Name, "name", "", "Compose project name")
	cmd.Flags().StringVar(&request.Image, "image", "", "Container image reference")
	cmd.Flags().Float64Var(&request.CPUs, "cpus", 1, "CPU limit in cores, fractions allowed; does not reserve cores")
	cmd.Flags().Int64Var(&request.MemoryMiB, "memory-mib", 512, "Memory limit in MiB")
	cmd.Flags().IntVar(&request.ContainerPort, "container-port", 0, "Application TCP port; 0 leaves it unspecified")
	cmd.Flags().IntVar(&request.HostPort, "host-port", 0, "Publish the container port on 127.0.0.1 only; 0 publishes no host port")
	cmd.Flags().StringVar(&request.VolumeTarget, "volume-target", "", "Absolute container path for a project-local named data volume")
	cmd.Flags().Int64Var(&request.StorageBudgetMiB, "storage-budget-mib", 0, "Indicative storage budget in MiB for the data volume; no quota is enforced")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("image")
	cmdutil.SetScope(cmdutil.ScopeDestination, cmd)
	return cmd
}
