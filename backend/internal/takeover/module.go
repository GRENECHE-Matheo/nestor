package takeover

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

// RegisterTakeover adds the routes to take over apps started outside Nestor. Taking one over writes a project and
// replaces its containers: it needs the right to create projects.
func RegisterTakeover(api huma.API, service *TakeoverService) {
	h := &TakeoverHandler{service: service}

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-takeover-apps",
		Method:      http.MethodGet,
		Path:        "/takeover/apps",
		Summary:     "Apps that run outside Nestor",
		Description: "Apps started by another tool or by hand, which Nestor can take over",
		Tags:        []string{"Takeover"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.ListApps)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-takeover-plan",
		Method:      http.MethodGet,
		Path:        "/takeover/containers/{id}",
		Summary:     "What taking an app over does",
		Description: "The project Nestor would write for the app of a container, and what it would change",
		Tags:        []string{"Takeover"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermContainersRead, h.GetPlan)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "take-over-app",
		Method:      http.MethodPost,
		Path:        "/takeover/containers/{id}",
		Summary:     "Take an app over",
		Description: "Nestor keeps the app of a container as one of its projects, with the same containers, storage and networks",
		Tags:        []string{"Takeover"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Take)
}
