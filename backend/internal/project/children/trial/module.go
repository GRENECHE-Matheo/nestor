package trial

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

func RegisterRoutes(api huma.API, h *Handler) {
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "check-project-trial",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/trial",
		Summary:     "Check whether a copy of a project can run beside it",
		Description: "Reads the project's files and what the server has left, and tells how the last copy asked for goes. Nothing is created or changed. " +
			"Requires the permissions that starting the copy does.",
		Tags:     []string{"Projects"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Check)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "start-project-trial",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/trial",
		Summary:     "Run a temporary copy of a project beside it",
		Description: "Copies the project from a backup, taken now unless one is given, with ports, networks and volumes of its own, and puts it in a temporary hosting space " +
			"whose apps stop by themselves at the end. The project itself is left as it is, and a copy that does not start is removed. " +
			"Answers once the copy is being made; the check of the same path then tells how it goes. " +
			"Requires environment-wide projects:read, projects:update, projects:create, projects:deploy, projects:backup, projects:restore, projects:delete, " +
			"volumes:create, containers:read and containers:update.",
		Tags:     []string{"Projects"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Start)
}
