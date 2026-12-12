package projects

import (
	"errors"
	"net/http"
	"strconv"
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
	cmd.AddCommand(
		newSpaceApplicationPlanCmd(),
		newSpaceApplicationPrepareCmd(),
		newSpaceApplicationListCmd(),
		newSpaceApplicationGetCmd(),
		newSpaceApplicationCheckCmd(),
		newSpaceApplicationCancelCmd(),
	)
	return cmd
}

func newSpaceApplicationListCmd() *cobra.Command {
	var opts spaceListOptions
	cmd := &cobra.Command{
		Use:   "list <space-id>",
		Short: "List a space's prepared and cancelled application journal entries",
		Long: "Find saved operation IDs and journal revisions, including after a restart. " +
			"This reads journal history without observing Docker or revalidating the recorded targets.",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return runSpacesList(cmd, c, cmdutil.ListSpec[types.HostingApplication]{
				Resource: "hosting applications",
				Endpoint: clitypes.ProjectHostingApplications(c.EnvID(), args[0]),
				Params:   cmdutil.ListParams{Resource: "hosting-applications", Limit: opts.limit, FallbackDefault: 20, Start: opts.start, All: opts.all},
				Headers:  []string{"ID", "STATE", "JOURNAL REVISION", "PROJECT", "CREATED"},
				Row: func(application types.HostingApplication) []string {
					return []string{application.ID, application.State, strconv.FormatInt(application.Revision, 10), application.ProjectID, application.CreatedAt.Format(time.RFC3339)}
				},
			})
		},
	}
	cmd.Flags().IntVarP(&opts.limit, "limit", "n", 20, "Number of journal entries to show (1 to 100)")
	cmd.Flags().IntVar(&opts.start, "start", 0, cmdutil.StartFlagUsage)
	cmd.Flags().BoolVarP(&opts.all, "all", "a", false, "Fetch every page of journal history")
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

func newSpaceApplicationPrepareCmd() *cobra.Command {
	var request types.PrepareHostingApplication
	cmd := &cobra.Command{
		Use:   "prepare <space-id>",
		Short: "Save a prepared hosting application in the journal",
		Long: "Inspect the project again and save its exact target, source fingerprints and reserved CPU/RAM limits. " +
			"Choose one operation UUID and keep it for retries: the same request returns its existing journal entry. " +
			"Preparation advances the space revision and holds its reservation until cancellation. " +
			"It applies no file or container changes and does not attach the project.",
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
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingApplication]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingApplicationPrepare(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to prepare hosting resource application",
				Render:         renderHostingApplication,
			})
		},
	}
	cmd.Flags().StringVar(&request.OperationID, "operation", "", "New nonzero lowercase UUID, reused for identical retries (required)")
	cmd.Flags().StringVar(&request.ProjectID, "project", "", "Existing project ID on the selected agent (required)")
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision before preparation (required)")
	cmd.Flags().Int64Var(&request.PolicyRevision, "policy-revision", 0, "Expected current capacity policy revision (required)")
	for _, name := range []string{"operation", "project", "revision", "policy-revision"} {
		_ = cmd.MarkFlagRequired(name)
	}
	return cmd
}

func newSpaceApplicationGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "get <space-id> <operation-id>",
		Short:        "Read a saved hosting application from the journal",
		Long:         "Read the durable journal entry without observing Docker or revalidating its recorded source and target.",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingApplication]{
				Method:         http.MethodGet,
				Path:           clitypes.ProjectHostingApplication(c.EnvID(), args[0], args[1]),
				FailureMessage: "failed to get hosting application",
				Render:         renderHostingApplication,
			})
		},
	}
}

func newSpaceApplicationCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <space-id> <operation-id>",
		Short: "Compare a prepared journal entry with a fresh project and engine observation",
		Long: "Revalidate the prepared application's reservation, project, source and exact container. " +
			"Changed conditions are refused without rewriting the journal or applying limits. " +
			"A matching observation expires after 30 seconds; it does not authorize or perform application.",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingApplicationCheck]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingApplicationCheck(c.EnvID(), args[0], args[1]),
				FailureMessage: "failed to check hosting application",
				Render: func(data types.HostingApplicationCheck) error {
					if renderErr := renderHostingApplication(data.Application); renderErr != nil {
						return renderErr
					}
					output.KeyValue("Matches current observation", data.Matches)
					output.KeyValue("Checked at", data.CheckedAt.Format(time.RFC3339))
					output.KeyValue("Observation expires", data.ExpiresAt.Format(time.RFC3339))
					return nil
				},
			})
		},
	}
}

func newSpaceApplicationCancelCmd() *cobra.Command {
	var request types.HostingApplicationRevision
	cmd := &cobra.Command{
		Use:   "cancel <space-id> <operation-id>",
		Short: "Cancel a prepared journal entry while keeping its space reservation",
		Long: "Mark the prepared journal entry as cancelled at its expected journal revision. " +
			"Keep the original journal revision for retries. The journal is retained and the space revision advances. " +
			"No Compose, Docker or CPU/RAM reservation changes are made.",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the journal revision with application get")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingApplication]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingApplicationCancel(c.EnvID(), args[0], args[1]),
				Body:           request,
				FailureMessage: "failed to cancel hosting application",
				Render:         renderHostingApplication,
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected journal revision, not the space revision (required)")
	_ = cmd.MarkFlagRequired("revision")
	return cmd
}

func renderHostingApplication(application types.HostingApplication) error {
	output.Header("Hosting application journal")
	output.KeyValue("Operation", application.ID)
	output.KeyValue("State", application.State)
	output.KeyValue("Journal revision", application.Revision)
	output.KeyValue("Space", application.SpaceID)
	output.KeyValue("Recorded space revision", application.SpaceRevision)
	output.KeyValue("Policy revision", application.PolicyRevision)
	output.KeyValue("Project", application.ProjectID)
	output.KeyValue("Service", application.ServiceName)
	output.KeyValue("Container", application.ContainerID)
	output.KeyValue("Compose file", application.ComposeFile)
	output.KeyValue("CPU (cores)", formatHostingCPU(application.CPUNano))
	output.KeyValue("RAM", output.Bytes(application.MemoryBytes))
	output.KeyValue("RAM + swap", output.Bytes(application.MemorySwapBytes))
	output.KeyValue("Source SHA-256", application.SourceSHA256)
	output.KeyValue("Proposed source SHA-256", application.ProposedSourceSHA256)
	output.KeyValue("Created at", application.CreatedAt.Format(time.RFC3339))
	if application.CancelledAt != nil {
		output.KeyValue("Cancelled at", application.CancelledAt.Format(time.RFC3339))
	}
	output.Info("Journal only. No runtime limits were applied or verified; get and retry responses describe the saved entry.")
	return nil
}
