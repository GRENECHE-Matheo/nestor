package minecraft

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

// RegisterMinecraft adds the Minecraft routes: reading needs the right to see containers, changes the right to run
// commands in them, since they go through the server console.
func RegisterMinecraft(api huma.API, service *MinecraftService) {
	h := &MinecraftHandler{service: service}

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-minecraft-servers",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers",
		Summary:     "List Minecraft servers",
		Description: "Minecraft Java servers of the host, with who is online",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.ListServers)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-access",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}/access",
		Summary:     "Whitelist and operators of a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetAccess)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "add-minecraft-whitelist",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/whitelist",
		Summary:     "Allow a player to join",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.AddToWhitelist)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "remove-minecraft-whitelist",
		Method:      http.MethodDelete,
		Path:        "/minecraft/servers/{id}/whitelist/{name}",
		Summary:     "Take a player off the whitelist",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.RemoveFromWhitelist)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "add-minecraft-operator",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/operators",
		Summary:     "Make a player an operator",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.AddOperator)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "remove-minecraft-operator",
		Method:      http.MethodDelete,
		Path:        "/minecraft/servers/{id}/operators/{name}",
		Summary:     "Take operator rights back",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.RemoveOperator)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-server",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}",
		Summary:     "Get a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetServer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "start-minecraft-server",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/start",
		Summary:     "Start a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersStart, h.Start)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "stop-minecraft-server",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/stop",
		Summary:     "Stop a Minecraft server; with players online, only once confirmed",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersStop, h.Stop)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "restart-minecraft-server",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/restart",
		Summary:     "Restart a Minecraft server; with players online, only once confirmed",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRestart, h.Restart)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "resume-minecraft-server",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/resume",
		Summary:     "Resume a paused Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersPause, h.Resume)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-logs",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}/logs",
		Summary:     "Last lines of a Minecraft server log",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersLogs, h.GetLogs)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "run-minecraft-command",
		Method:      http.MethodPost,
		Path:        "/minecraft/servers/{id}/command",
		Summary:     "Run a command in a Minecraft server console",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.RunCommand)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-settings",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}/settings",
		Summary:     "Settings of a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetSettings)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "save-minecraft-settings",
		Method:      http.MethodPut,
		Path:        "/minecraft/servers/{id}/settings",
		Summary:     "Change settings of a Minecraft server, applied at its next start",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersUpdate, h.SaveSettings)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "download-minecraft-backup",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}/backup",
		Summary:     "Download a copy of a Minecraft server's world",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersExec, h.DownloadBackup)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-pack",
		Method:      http.MethodGet,
		Path:        "/minecraft/servers/{id}/pack",
		Summary:     "Resource pack of a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetPack)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID:  "upload-minecraft-pack",
		Method:       http.MethodPost,
		Path:         "/minecraft/servers/{id}/pack",
		Summary:      "Give a Minecraft server a resource pack",
		Description:  "Nestor keeps the .zip, offers it to the players and sets the server; it applies at the next start",
		Tags:         []string{"Minecraft"},
		Security:     handlerutil.DefaultOperationSecurity(),
		MaxBodyBytes: maxPackBytes + 1<<20,
	}, authz.PermContainersUpdate, h.UploadPack)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "remove-minecraft-pack",
		Method:      http.MethodDelete,
		Path:        "/minecraft/servers/{id}/pack",
		Summary:     "Remove the resource pack Nestor keeps for a Minecraft server",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersUpdate, h.RemovePack)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-minecraft-pack-sharing",
		Method:      http.MethodGet,
		Path:        "/minecraft/pack-sharing",
		Summary:     "How the resource packs are shared on the Internet",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetPackSharing)

	// Sharing creates a container that publishes a port of the host, and may stop the one that used it.
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "set-minecraft-pack-sharing",
		Method:      http.MethodPut,
		Path:        "/minecraft/pack-sharing",
		Summary:     "Share the resource packs on the Internet, on a port of their own",
		Tags:        []string{"Minecraft"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersCreate, h.SetPackSharing)

	// The players' game downloads the pack without an account: only the packs Nestor keeps, by exact file name.
	huma.Register(api, huma.Operation{
		OperationID: "download-minecraft-pack",
		Method:      http.MethodGet,
		Path:        "/minecraft/packs/{file}",
		Summary:     "Download a resource pack (for the players' game)",
		Tags:        []string{"Minecraft"},
		Security:    []map[string][]string{},
	}, h.DownloadPack)
}
