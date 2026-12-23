package remote

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

// RegisterRemote adds the « Accéder de partout » routes. Even reading takes the right to change the settings: the
// sign-in link would let someone attach the server to their own network.
func RegisterRemote(api huma.API, service *RemoteService) {
	h := &RemoteHandler{service: service}

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-remote-access",
		Method:      http.MethodGet,
		Path:        "/remote-access",
		Summary:     "Get the access from anywhere",
		Description: "Whether the user's devices reach Nestor through their private network, and what is left to do",
		Tags:        []string{"Remote access"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.GetRemoteAccess)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-remote-access",
		Method:      http.MethodPut,
		Path:        "/remote-access",
		Summary:     "Change the access from anywhere",
		Tags:        []string{"Remote access"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.UpdateRemoteAccess)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "connect-remote-access",
		Method:      http.MethodPost,
		Path:        "/remote-access/connect",
		Summary:     "Turn on the access from anywhere",
		Description: "Makes Nestor a device of the user's private network; the answer tells what the user has to accept",
		Tags:        []string{"Remote access"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.ConnectRemoteAccess)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "renew-remote-access",
		Method:      http.MethodPost,
		Path:        "/remote-access/renew",
		Summary:     "Sign in again before the sign-in expires",
		Tags:        []string{"Remote access"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.RenewRemoteAccess)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "disconnect-remote-access",
		Method:      http.MethodDelete,
		Path:        "/remote-access",
		Summary:     "Turn off the access from anywhere",
		Description: "Leaves the private network and forgets the sign-in",
		Tags:        []string{"Remote access"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.DisconnectRemoteAccess)
}
