package sharing

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

// RegisterSharing adds the « Partage de fichiers » routes. Only an administrator may use them: choosing a folder of the
// server gives access to whatever it holds.
func RegisterSharing(api huma.API, service *SharingService) {
	h := &SharingHandler{service: service}

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "get-file-sharing",
		Method:      http.MethodGet,
		Path:        "/file-sharing",
		Summary:     "Get the shared folders",
		Description: "The folders of the server that the home network can open, and who may",
		Tags:        []string{"File sharing"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsRead, h.GetFileSharing)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "update-file-sharing",
		Method:      http.MethodPut,
		Path:        "/file-sharing",
		Summary:     "Change the shared folders",
		Description: "Replaces the shares and the people, then applies them in the background. No file is ever removed",
		Tags:        []string{"File sharing"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsCreate, h.UpdateFileSharing)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "start-file-sharing",
		Method:      http.MethodPost,
		Path:        "/file-sharing/start",
		Summary:     "Share the folders again",
		Tags:        []string{"File sharing"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsDeploy, h.StartFileSharing)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "stop-file-sharing",
		Method:      http.MethodPost,
		Path:        "/file-sharing/stop",
		Summary:     "Stop sharing for now",
		Tags:        []string{"File sharing"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsDown, h.StopFileSharing)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "list-server-folders",
		Method:      http.MethodGet,
		Path:        "/file-sharing/folders",
		Summary:     "List the folders of the server",
		Description: "The folders inside one of the server, to choose one to share; where to start when no path is given",
		Tags:        []string{"File sharing"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsCreate, h.ListServerFolders)
}
