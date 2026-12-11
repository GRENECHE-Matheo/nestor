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
}
