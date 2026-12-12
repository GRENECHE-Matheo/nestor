package projects

import (
	"errors"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

func newSpaceApplicationCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "application",
		Short: "Prepare the application of a reserved hosting budget",
	}
	cmd.AddCommand(newSpaceApplicationPlanCmd())
	return cmd
}

func newSpaceApplicationPlanCmd() *cobra.Command {
	var request types.PlanHostingApplication
	cmd := &cobra.Command{
		Use:   "plan <space-id>",
		Short: "Inspect a project and prepare CPU, RAM and swap limits from its space reservation",
		Long: "Read one existing project and container on the selected agent and prepare a read-only plan. " +
			"Its observation expires 30 seconds after planning begins. No files, containers, memberships or reservations are changed. " +
			"This is not an application token or a verified runtime guarantee.",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 || request.PolicyRevision < 1 {
				return errors.New("--revision and --policy-revision must be positive; read the current space and capacity policy first")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingApplicationPlan]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingApplicationPlan(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to plan hosting resource application",
				Render:         renderHostingApplicationPlan,
			})
		},
	}
	cmd.Flags().StringVar(&request.ProjectID, "project", "", "Existing project ID on the selected agent (required)")
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	cmd.Flags().Int64Var(&request.PolicyRevision, "policy-revision", 0, "Expected current capacity policy revision (required)")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("revision")
	_ = cmd.MarkFlagRequired("policy-revision")
	return cmd
}

func renderHostingApplicationPlan(plan types.HostingApplicationPlan) error {
	output.Header("Hosting application plan")
	output.KeyValue("Space", plan.SpaceID)
	output.KeyValue("Space revision", plan.SpaceRevision)
	output.KeyValue("Policy revision", plan.PolicyRevision)
	output.KeyValue("Project", plan.ProjectID)
	output.KeyValue("Service", plan.ServiceName)
	output.KeyValue("Container", plan.ContainerID)
	output.KeyValue("CPU (cores)", formatHostingCPU(plan.CPUNano))
	output.KeyValue("RAM", output.Bytes(plan.MemoryBytes))
	output.KeyValue("RAM + swap", output.Bytes(plan.MemorySwapBytes))
	output.KeyValue("Source SHA-256", plan.SourceSHA256)
	output.KeyValue("Proposed source SHA-256", plan.ProposedSourceSHA256)
	output.KeyValue("Expires", plan.ExpiresAt.Format(time.RFC3339))
	output.Info("Preparation only. Use --json to inspect the proposed Compose content; no runtime limits were applied or verified.")
	return nil
}
