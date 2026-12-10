package hosting

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

func RegisterRoutes(api huma.API, h *Handler) {
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-hosting-spaces",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces",
		Summary:     "List hosting spaces on this host",
		Description: "Requires projects:list for the whole environment. Budgets are requested values, not reserved capacity.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsList, h.List)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID:   "create-hosting-space",
		DefaultStatus: http.StatusCreated,
		Method:        http.MethodPost,
		Path:          "/agents/{id}/projects/hosting/spaces",
		Summary:       "Create a hosting space",
		Description:   "Record metadata and requested budgets without reserving capacity or creating runtime resources.",
		Tags:          []string{"Hosting Spaces"},
		Security:      handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Create)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-space",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}",
		Summary:     "Get hosting space metadata and project count",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.Get)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-hosting-space",
		Method:      http.MethodPatch,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}",
		Summary:     "Update hosting space metadata and requested budgets",
		Description: "Requires the current revision. Requested budgets are indicative and do not change running applications.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.Update)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-hosting-space-projects",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/projects",
		Summary:     "List projects attached to a hosting space",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsList, h.ListProjects)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "attach-hosting-space-project",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/projects/{projectId}",
		Summary:     "Attach an existing project to a hosting space",
		Description: "Requires the current revision and environment-wide projects:update. Changes only the association; a project can belong to at most one space.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.Attach)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "detach-hosting-space-project",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/projects/{projectId}",
		Summary:     "Detach a project from a hosting space",
		Description: "Requires the current revision. Removes only the association; the project and its runtime resources remain available.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.Detach)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "archive-hosting-space",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/archive",
		Summary:     "Archive an empty hosting space",
		Description: "Requires the current revision. Refuses a space with projects; no application is stopped or removed.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsArchive, h.Archive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "unarchive-hosting-space",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/unarchive",
		Summary:     "Restore an archived hosting space",
		Description: "Requires the current revision. Restores the space metadata without deploying applications.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsArchive, h.Unarchive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "delete-hosting-space",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}",
		Summary:     "Delete an empty hosting space",
		Description: "Requires the current revision. Refuses a space with projects and does not delete applications or volumes.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsDelete, h.Delete)
}
