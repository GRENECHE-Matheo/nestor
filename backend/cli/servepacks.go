package cli

import (
	"github.com/spf13/cobra"

	"getarcane.dev/arcane/v3/pkg/packserver"
)

// servePacksCmd serves the Minecraft resource packs on a port of their own. Nestor runs it in a small container of its
// own image that sees only the packs folder, read-only, so players on the Internet reach the packs and nothing else
// (see internal/minecraft).
var servePacksCmd = &cobra.Command{
	Use:   "serve-packs",
	Short: "Serve the Minecraft resource packs of a folder, and nothing else",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, _ := cmd.Flags().GetString("dir")
		listen, _ := cmd.Flags().GetString("listen")
		return packserver.Serve(cmd.Context(), listen, dir)
	},
}

func init() {
	servePacksCmd.Flags().String("dir", "/packs", "folder of the packs")
	servePacksCmd.Flags().String("listen", ":8080", "address to listen on")
	rootCmd.AddCommand(servePacksCmd)
}
