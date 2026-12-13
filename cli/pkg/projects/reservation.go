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

func newSpaceReservationCmd() *cobra.Command {
	return &cobra.Command{
		Use:          "reservation <space-id>",
		Short:        "Read a space's admitted CPU/RAM reservation",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpaceReservation]{
				Method:         http.MethodGet,
				Path:           clitypes.ProjectHostingSpaceReservation(c.EnvID(), args[0]),
				FailureMessage: "failed to get hosting reservation",
				Render:         renderHostingReservation,
			})
		},
	}
}

func newSpaceReserveCmd() *cobra.Command {
	var request types.ReserveHostingSpace
	cmd := &cobra.Command{
		Use:   "reserve <space-id>",
		Short: "Reserve or resize CPU/RAM capacity for an active, empty space",
		Long: "Atomically update the space's requested CPU/RAM budgets and its reservation within the hosting capacity policy. " +
			"The space must be active and empty. Container limits are not applied, and projects cannot be attached while a reservation exists.",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces reservation")
			}
			if request.PolicyRevision < 1 {
				return errors.New("--policy-revision must be positive; read the current value with projects hosting-capacity get")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpaceReservation]{
				Method:         http.MethodPut,
				Path:           clitypes.ProjectHostingSpaceReservation(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to reserve hosting capacity",
				Render:         renderHostingReservation,
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	cmd.Flags().Int64Var(&request.PolicyRevision, "policy-revision", 0, "Expected current hosting policy revision (required)")
	cmd.Flags().Float64Var(&request.CPUBudget, "cpu", 0, "Requested CPU reservation in cores, fractions allowed (required)")
	cmd.Flags().Int64Var(&request.MemoryBudgetMiB, "memory-mib", 0, "Requested memory reservation in MiB (required)")
	for _, name := range []string{"revision", "policy-revision", "cpu", "memory-mib"} {
		_ = cmd.MarkFlagRequired(name)
	}
	return cmd
}

func newSpaceReleaseCmd() *cobra.Command {
	var request types.HostingSpaceRevision
	cmd := &cobra.Command{
		Use:          "release <space-id>",
		Short:        "Release an empty space's CPU/RAM reservation",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if request.Revision < 1 {
				return errors.New("--revision must be positive; read the current value with spaces reservation")
			}
			c, err := cmdutil.ClientFromCommand(cmd)
			if err != nil {
				return err
			}
			return cmdutil.Run(cmd, c, cmdutil.Spec[types.HostingSpaceReservation]{
				Method:         http.MethodDelete,
				Path:           clitypes.ProjectHostingSpaceReservation(c.EnvID(), args[0]),
				Body:           request,
				FailureMessage: "failed to release hosting reservation",
				Render:         renderHostingReservation,
			})
		},
	}
	cmd.Flags().Int64Var(&request.Revision, "revision", 0, "Expected current space revision (required)")
	_ = cmd.MarkFlagRequired("revision")
	return cmd
}

func renderHostingReservation(data types.HostingSpaceReservation) error {
	output.Header("Hosting Reservation")
	output.KeyValue("Space ID", data.SpaceID)
	output.KeyValue("Space Revision", data.SpaceRevision)
	output.KeyValue("Budgets Enforced", data.BudgetsEnforced)
	if data.Reservation == nil {
		output.KeyValue("Reservation", "none")
		return nil
	}
	output.KeyValue("Reserved CPU", formatHostingCPU(data.Reservation.CPUNano))
	output.KeyValue("Reserved Memory", output.Bytes(data.Reservation.MemoryBytes))
	output.KeyValue("Policy Revision", data.Reservation.PolicyRevision)
	output.KeyValue("Created At", data.Reservation.CreatedAt.Format(time.RFC3339))
	if data.Reservation.UpdatedAt != nil {
		output.KeyValue("Updated At", data.Reservation.UpdatedAt.Format(time.RFC3339))
	}
	output.Info("This reservation occupies capacity in the policy ledger. It does not apply container limits or a storage quota.")
	return nil
}
