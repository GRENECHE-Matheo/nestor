package cli

import (
	"encoding/json"

	"github.com/spf13/cobra"

	"getarcane.dev/arcane/v3/pkg/lanscan"
)

// lanScanCmd lists the devices of the home network as JSON. Nestor runs it in a short-lived helper container on the
// host network when its own container cannot see the home network (see internal/computer).
var lanScanCmd = &cobra.Command{
	Use:   "lan-scan",
	Short: "List the devices of the local network (IP address, MAC address, name) as JSON",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		devices, err := lanscan.Scan(cmd.Context())
		if err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(devices)
	},
}

func init() {
	rootCmd.AddCommand(lanScanCmd)
}
