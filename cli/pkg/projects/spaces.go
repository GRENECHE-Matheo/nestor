package projects

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	kit "kit.getarcane.app"

	"getarcane.dev/cli/v3/internal/client"
	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

type spaceListOptions struct {
	archived string
	limit    int
	start    int
	all      bool
}

func newSpacesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "spaces",
		Short: "Manage hosting spaces on one agent",
		Long: "Manage persistent groups of projects on one selected agent. Requested budgets and explicit CPU/RAM reservations are separate. " +
			"Reservations occupy policy capacity without applying container limits. Storage quotas and remote URLs are not configured.",
	}
	cmd.AddCommand(
		newSpacesListCmd(),
		newSpaceProjectsCmd(),
		newSpaceGetCmd(),
		newSpaceReservationCmd(),
		newSpaceApplicationCmd(),
		newSpaceReserveCmd(),
		newSpaceReleaseCmd(),
		newSpaceCreateCmd(),
		newSpaceUpdateCmd(),
		newSpaceMembershipCmd("attach"),
		newSpaceMembershipCmd("detach"),
		newSpaceArchiveCmd("archive"),
		newSpaceArchiveCmd("unarchive"),
		newSpaceDeleteCmd(),
	)
	cmdutil.SetScope(cmdutil.ScopeDestination, cmd)
	return cmd
}

func newSpacesListCmd() *cobra.Command {
	var opts spaceListOptions
	cmd := &cobra.Command{
		Use:          "list",
		Aliases:      []string{"ls"},
		Short:        "List hosting spaces",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			archived := opts.archived
			if opts.all && !cmd.Flags().Changed("archived") {
				archived = "all"
			}
			return runSpacesList(cmd, c, cmdutil.ListSpec[types.HostingSpace]{
				Resource: "hosting spaces",
				Endpoint: clitypes.ProjectHostingSpaces(c.EnvID()),
				Params:   cmdutil.ListParams{Resource: "hosting-spaces", Limit: opts.limit, FallbackDefault: 20, Start: opts.start, All: opts.all},
				Query:    url.Values{"archived": {archived}},
				Headers:  []string{"ID", "NAME", "USAGE", "ARCHIVED", "REVISION", "PROJECTS"},
				Row: func(space types.HostingSpace) []string {
					return []string{space.ID, space.Name, space.Usage, strconv.FormatBool(space.ArchivedAt != nil), strconv.FormatInt(space.Revision, 10), strconv.FormatInt(space.ProjectCount, 10)}
				},
			})
		},
	}
	cmd.Flags().IntVarP(&opts.limit, "limit", "n", 20, "Number of spaces to show (1 to 100)")
	cmd.Flags().IntVar(&opts.start, "start", 0, cmdutil.StartFlagUsage)
	cmd.Flags().BoolVarP(&opts.all, "all", "a", false, "Fetch every page, including archived spaces unless --archived is set")
	cmdutil.EnumVarP(cmd, cmd.Flags(), &opts.archived, "archived", "", "false", "Archived filter", "false", "true", "all")
	return cmd
}

func newSpaceProjectsCmd() *cobra.Command {
	var opts spaceListOptions
	cmd := &cobra.Command{
		Use:          "projects <space-id>",
		Short:        "List projects attached to a hosting space",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return runSpacesList(cmd, c, cmdutil.ListSpec[types.HostingSpaceProject]{
				Resource: "space projects",
				Endpoint: clitypes.ProjectHostingSpaceProjects(c.EnvID(), args[0]),
				Params:   cmdutil.ListParams{Resource: "hosting-space-projects", Limit: opts.limit, FallbackDefault: 20, Start: opts.start, All: opts.all},
				Headers:  []string{"ID", "NAME", "ATTACHED"},
				Row: func(project types.HostingSpaceProject) []string {
					return []string{project.ID, project.Name, project.AttachedAt.Format(time.RFC3339)}
				},
			})
		},
	}
	cmd.Flags().IntVarP(&opts.limit, "limit", "n", 20, "Number of projects to show (1 to 100)")
	cmd.Flags().IntVar(&opts.start, "start", 0, cmdutil.StartFlagUsage)
	cmd.Flags().BoolVarP(&opts.all, "all", "a", false, "Fetch every page of attached projects")
	return cmd
}

func runSpacesList[T any](cmd *cobra.Command, c *client.Client, spec cmdutil.ListSpec[T]) error {
	if !spec.Params.All {
		limit := cmdutil.EffectiveLimit(cmd, spec.Params.Resource, "limit", spec.Params.Limit, spec.Params.FallbackDefault)
		if limit < 1 || limit > 100 || spec.Params.Start < 0 {
			return errors.New("--limit must be between 1 and 100 and --start must be nonnegative")
		}
		return cmdutil.RunList(cmd, c, spec)
	}
	if cmd.Flags().Changed("limit") || cmd.Flags().Changed("start") {
		return errors.New("--all cannot be combined with --limit or --start")
	}

	var items []T
	var grandTotal int64
	for start := 0; ; start += 100 {
		query := url.Values{"limit": {"100"}, "start": {strconv.Itoa(start)}}
		endpoint := cmdutil.AppendQuery(cmdutil.AppendQuery(spec.Endpoint, spec.Query), query)
		response, err := c.Request(cmd.Context(), http.MethodGet, endpoint, nil)
		if err != nil {
			return fmt.Errorf("failed to list %s: %w", spec.Resource, err)
		}
		body, readErr := cmdutil.ReadJSONBody(response)
		_ = response.Body.Close()
		if readErr != nil {
			return fmt.Errorf("failed to list %s: %w", spec.Resource, readErr)
		}
		var page types.Paginated[T]
		if decodeErr := json.Unmarshal(body, &page); decodeErr != nil {
			return fmt.Errorf("failed to decode %s: %w", spec.Resource, decodeErr)
		}
		if !page.Success {
			return fmt.Errorf("failed to list %s: server did not report success", spec.Resource)
		}
		items = append(items, page.Data...)
		grandTotal = page.Pagination.GrandTotalItems
		if !page.Pagination.HasNextPage {
			break
		}
		if len(page.Data) == 0 {
			return fmt.Errorf("failed to list %s: server returned an empty page with more results", spec.Resource)
		}
	}
	if cmdutil.JSONOutputEnabled(cmd) {
		return cmdutil.PrintJSON(types.Paginated[T]{ //exhaustruct:enforce
			Data:               items,
			FailedEnvironments: nil,
			Success:            true,
			Pagination: types.PaginationResponse{ //exhaustruct:enforce
				TotalPages:      1,
				TotalItems:      int64(len(items)),
				CurrentPage:     1,
				ItemsPerPage:    len(items),
				GrandTotalItems: grandTotal,
				HasNextPage:     false,
			},
		})
	}
	rows := make([][]string, len(items))
	for i, item := range items {
		rows[i] = spec.Row(item)
	}
	return cmdutil.PrintTable(cmd, spec.Headers, rows, cmdutil.TableSummary{Resource: spec.Resource, Total: int64(len(items)), Paginated: true})
}

func newSpaceGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "get <space-id>",
		Short:        "Get a hosting space and its current revision",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpace]{
				Method:         http.MethodGet,
				Path:           clitypes.ProjectHostingSpace(c.EnvID(), args[0]),
				FailureMessage: "failed to get hosting space",
				Render:         renderHostingSpace,
			})
		},
	}
}

func newSpaceCreateCmd() *cobra.Command {
	var request types.CreateHostingSpace
	cmd := &cobra.Command{
		Use:          "create",
		Short:        "Create a hosting space with optional planning budgets",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpace]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingSpaces(c.EnvID()),
				Body:           request,
				FailureMessage: "failed to create hosting space",
				Render:         renderHostingSpace,
			})
		},
	}
	cmd.Flags().StringVar(&request.Name, "name", "", "Space name")
	cmd.Flags().StringVar(&request.Description, "description", "", "Space description")
	cmdutil.EnumVarP(cmd, cmd.Flags(), &request.Usage, "usage", "", "development", "Intended usage", "development", "test", "production")
	cmd.Flags().Float64Var(&request.CPUBudget, "cpu-budget", 0, "Indicative CPU budget in cores; 0 means unspecified, no reservation")
	cmd.Flags().Int64Var(&request.MemoryBudgetMiB, "memory-budget-mib", 0, "Indicative memory budget in MiB; 0 means unspecified, not enforced")
	cmd.Flags().Int64Var(&request.StorageBudgetMiB, "storage-budget-mib", 0, "Indicative storage budget in MiB; 0 means unspecified, no quota")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newSpaceUpdateCmd() *cobra.Command {
	var opts types.CreateHostingSpace
	var revision int64
	cmd := &cobra.Command{
		Use:          "update <space-id>",
		Short:        "Update hosting space metadata at an expected revision",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces get")
			}
			request := types.UpdateHostingSpace{ //exhaustruct:enforce
				Name:             kit.Ternary(cmd.Flags().Changed("name"), &opts.Name, nil),
				Description:      kit.Ternary(cmd.Flags().Changed("description"), &opts.Description, nil),
				Usage:            kit.Ternary(cmd.Flags().Changed("usage"), &opts.Usage, nil),
				CPUBudget:        kit.Ternary(cmd.Flags().Changed("cpu-budget"), &opts.CPUBudget, nil),
				MemoryBudgetMiB:  kit.Ternary(cmd.Flags().Changed("memory-budget-mib"), &opts.MemoryBudgetMiB, nil),
				StorageBudgetMiB: kit.Ternary(cmd.Flags().Changed("storage-budget-mib"), &opts.StorageBudgetMiB, nil),
				Revision:         revision,
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpace]{
				Method:         http.MethodPatch,
				Path:           clitypes.ProjectHostingSpace(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to update hosting space",
				Render:         renderHostingSpace,
			})
		},
	}
	cmd.Flags().Int64Var(&revision, "revision", 0, "Expected current space revision (required)")
	cmd.Flags().StringVar(&opts.Name, "name", "", "New space name")
	cmd.Flags().StringVar(&opts.Description, "description", "", "New description; use an empty string to clear it")
	cmdutil.EnumVarP(cmd, cmd.Flags(), &opts.Usage, "usage", "", "", "Intended usage", "development", "test", "production")
	cmd.Flags().Float64Var(&opts.CPUBudget, "cpu-budget", 0, "New requested CPU budget; 0 clears it; reserved spaces must use spaces reserve")
	cmd.Flags().Int64Var(&opts.MemoryBudgetMiB, "memory-budget-mib", 0, "New requested memory budget in MiB; reserved spaces must use spaces reserve")
	cmd.Flags().Int64Var(&opts.StorageBudgetMiB, "storage-budget-mib", 0, "New indicative storage budget in MiB; 0 clears it, no quota")
	_ = cmd.MarkFlagRequired("revision")
	cmd.MarkFlagsOneRequired("name", "description", "usage", "cpu-budget", "memory-budget-mib", "storage-budget-mib")
	return cmd
}

func newSpaceMembershipCmd(action string) *cobra.Command {
	var request types.HostingSpaceRevision
	method := http.MethodPut
	short := "Attach a project to a hosting space"
	if action == "detach" {
		method = http.MethodDelete
		short = "Detach a project from a hosting space"
	}
	cmd := &cobra.Command{
		Use:          action + " <space-id> <project-id>",
		Short:        short,
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces get")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpace]{
				Method:         method,
				Path:           clitypes.ProjectHostingSpaceProject(c.EnvID(), args[0], args[1]),
				Body:           request,
				FailureMessage: "failed to " + action + " project",
				Render:         renderHostingSpace,
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	_ = cmd.MarkFlagRequired("revision")
	return cmd
}

func newSpaceArchiveCmd(action string) *cobra.Command {
	var request types.HostingSpaceRevision
	short := "Archive an empty hosting space"
	if action == "unarchive" {
		short = "Restore an archived hosting space"
	}
	cmd := &cobra.Command{
		Use:          action + " <space-id>",
		Short:        short,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces get")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpace]{
				Method:         http.MethodPost,
				Path:           clitypes.ProjectHostingSpaceAction(c.EnvID(), args[0], action),
				Body:           request,
				FailureMessage: "failed to " + action + " hosting space",
				Render:         renderHostingSpace,
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	_ = cmd.MarkFlagRequired("revision")
	return cmd
}

func newSpaceDeleteCmd() *cobra.Command {
	var request types.HostingSpaceRevision
	var force bool
	cmd := &cobra.Command{
		Use:          "delete <space-id>",
		Short:        "Delete the metadata of an empty hosting space",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces get")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.RunDelete(cmd, c, cmdutil.DeleteSpec{
				Force:          force,
				Prompt:         fmt.Sprintf("Delete empty hosting space %s?", args[0]),
				Path:           clitypes.ProjectHostingSpace(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to delete hosting space",
				SuccessMessage: "Hosting space metadata deleted",
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Delete the empty space without confirmation")
	_ = cmd.MarkFlagRequired("revision")
	return cmd
}

func renderHostingSpace(space types.HostingSpace) error {
	output.Header("Hosting Space")
	output.KeyValue("ID", space.ID)
	output.KeyValue("Name", space.Name)
	output.KeyValue("Description", space.Description)
	output.KeyValue("Usage", space.Usage)
	output.KeyValue("Owner (metadata)", space.OwnerID)
	output.KeyValue("Revision", space.Revision)
	output.KeyValue("Archived", space.ArchivedAt != nil)
	output.KeyValue("Projects", space.ProjectCount)
	output.KeyValue("CPU budget", space.CPUBudget)
	output.KeyValue("RAM budget (MiB)", space.MemoryBudgetMiB)
	output.KeyValue("Disk budget (MiB)", space.StorageBudgetMiB)
	output.KeyValue("Budgets enforced", space.BudgetsEnforced)
	output.Info("These are requested budgets; 0 means unspecified. Use spaces reservation <id> to read admitted capacity.")
	output.Info("Space budgets do not apply container limits or a disk quota.")
	return nil
}
