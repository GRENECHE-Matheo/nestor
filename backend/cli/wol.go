package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"getarcane.dev/arcane/v3/pkg/wol"
)

// wolCmd sends a Wake-on-LAN packet. Nestor runs it in a short-lived helper container on the host network when its own
// container cannot reach the home network's broadcast address (see internal/computer).
var wolCmd = &cobra.Command{
	Use:   "wol <mac> [broadcast address...]",
	Short: "Wake a computer on the local network with a Wake-on-LAN packet",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mac, err := wol.ParseMAC(args[0])
		if err != nil {
			return err
		}
		targets := args[1:]
		if len(targets) == 0 {
			targets = []string{wol.LimitedBroadcast}
		}
		if sendErr := wol.Send(mac, targets); sendErr != nil {
			return sendErr
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Wake-on-LAN packet sent to %s\n", wol.Format(mac))
		return err
	},
}

func init() {
	rootCmd.AddCommand(wolCmd)
}
