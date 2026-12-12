package assistant

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

func RegisterRoutes(api huma.API) {
	h := &handler{service: newService()}
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "assistant-options", Method: http.MethodGet, Path: "/assistant/options",
		Summary: "Available optional chat providers", Tags: []string{"Assistant"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermSettingsRead, h.options)
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "assistant-models", Method: http.MethodPost, Path: "/assistant/models", MaxBodyBytes: 4096,
		Summary: "List chat models for a personal key", Tags: []string{"Assistant"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermSettingsUpdate, h.models)
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "assistant-chat", Method: http.MethodPost, Path: "/assistant/chat", MaxBodyBytes: 16384,
		Summary: "Chat without server access", Tags: []string{"Assistant"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermSettingsUpdate, h.chat)
}
