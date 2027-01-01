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
		OperationID: "list-hosting-groups",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/groups",
		Summary:     "Spaces with their share and their apps, for the home page",
		Description: "Read from Nestor's records: unlike the overview, it does not measure the server.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, authz.PermProjectsList, h.Groups)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID:   "create-hosting-group",
		DefaultStatus: http.StatusCreated,
		Method:        http.MethodPost,
		Path:          "/agents/{id}/projects/hosting/groups",
		Summary:       "Create a space with its name, its share and its apps at once",
		Description:   "Apps that are in another space leave it. All of it is recorded, or nothing is.",
		Tags:          []string{"Hosting Spaces"},
		Security:      handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.CreateGroup)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "save-hosting-group",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/groups/{spaceId}",
		Summary:     "Set a space's name, share and apps at once",
		Description: "Apps left out of the list get back the limits they had before joining, and apps that are in another space leave it. " +
			"All of it is recorded, or nothing is.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.SaveGroup)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "set-hosting-group-trial",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/groups/{spaceId}/trial",
		Summary:     "Set when the apps of a space stop by themselves",
		Description: "Makes the space temporary for some days from now, or keeps it for good with zero. At the end its apps are stopped; nothing is deleted. " +
			"Apps that were stopped so are not started again by this.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.SetTrial)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-overview",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/overview",
		Summary:     "The server, its spaces and their apps",
		Description: "What the server holds, what is kept for the system and for apps in no space, each space's share and the part of it each app holds.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsList, h.Overview)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-usage",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/usage",
		Summary:     "What the server and its apps use",
		Description: "Measured every two minutes on the server Nestor runs on. The averages of the last week are kept, by quarter of an hour.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsList, h.Usage)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "set-hosting-space-share",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/share",
		Summary:     "Set a space's share of the server",
		Description: "Its apps split it following their weights, as CPU and memory limits on their containers, without a restart.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.SetShare)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "set-hosting-space-parts",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/parts",
		Summary:     "Set how the apps of a space split its share",
		Description: "Gives every app of the space a weight; equal weights split the share equally. No app gets less memory than it uses now.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.SetParts)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "place-hosting-space-app",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/apps",
		Summary:     "Put an app in a space",
		Description: "The space's share is split again between its apps, and the app keeps its former limits to get them back when it leaves.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.PlaceApp)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "remove-hosting-space-app",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/apps/{projectId}",
		Summary:     "Take an app out of a space",
		Description: "The app gets back the limits it had before joining, and the space's share is split again between the others.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.RemoveApp)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "delete-hosting-space-with-apps",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/apps",
		Summary:     "Delete a space and free its apps",
		Description: "Every app gets back the limits it had before joining, the share is freed and the space is deleted.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.DeleteWithApps)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-capacity",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/capacity",
		Summary:     "Inspect the host capacity policy and current reservations",
		Description: "Requires environment-wide environment-settings:read. Available capacity belongs to the configured ledger, not measured free resources. " +
			"The policy remains readable when engine observation fails.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermEnvironmentSettingsRead, h.GetCapacity)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "configure-hosting-capacity",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/capacity",
		Summary:     "Configure a CPU and memory envelope with host and external reserves",
		Description: "Requires the current policy revision and environment-wide environment-settings:update. Reads the selected engine and existing container limits; " +
			"refuses unknown capacity, insufficient reserves and reductions below active reservations. Does not apply runtime limits.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermEnvironmentSettingsUpdate, h.ConfigureCapacity)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-space-reservation",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/reservation",
		Summary:     "Read a space reservation and its current revision",
		Description: "Returns null when no budget is reserved. A reservation is durable bookkeeping, not a running workload or an applied limit.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetReservation)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "reserve-hosting-space",
		Method:      http.MethodPut,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/reservation",
		Summary:     "Reserve or resize CPU and memory for an active empty space",
		Description: "Requires current space and policy revisions. Updates requested budgets and the reservation atomically after checking the selected engine. " +
			"Concurrent reservations share a database lock on the host policy. No runtime resource is changed.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.Reserve)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "release-hosting-space-reservation",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/reservation",
		Summary:     "Release a space reservation",
		Description: "Requires the current space revision. Releases ledger capacity once, including while the engine is unavailable. " +
			"Repeating with the current revision when no reservation exists has no effect.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.Release)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-hosting-spaces",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces",
		Summary:     "List hosting spaces on this host",
		Description: "Requires projects:list for the whole environment. These budget fields are requested values; read each space reservation separately for admitted capacity.",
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
		Description: "Requires the current revision. CPU and memory budget changes on a reserved space must use the reservation endpoint; " +
			"metadata and indicative storage remain editable. Does not change running applications.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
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
		Description: "Requires the current revision and environment-wide projects:update. Refuses reserved spaces until runtime limits are integrated. " +
			"Changes only the association; a project can belong to at most one space.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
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
		Description: "Requires the current revision. Refuses a space with projects and atomically releases any ledger reservation; no application is stopped or removed.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsArchive, h.Archive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "unarchive-hosting-space",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/unarchive",
		Summary:     "Restore an archived hosting space",
		Description: "Requires the current revision. Restores the space metadata without reserving resources or deploying applications.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsArchive, h.Unarchive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "delete-hosting-space",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}",
		Summary:     "Delete an empty hosting space",
		Description: "Requires the current revision. Refuses a space with projects and atomically releases any ledger reservation. Does not delete applications or volumes.",
		Tags:        []string{"Hosting Spaces"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsDelete, h.Delete)
}
