package phone

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
)

// RegisterPhones adds the routes of linked phones. An account manages its own phones from a signed-in browser, never
// with a key: a stolen key must not be able to link another phone.
func RegisterPhones(api huma.API, service *PhoneService) {
	h := &PhoneHandler{service: service}
	sessionOnly := []map[string][]string{{"BearerAuth": {}}}

	huma.Register(api, huma.Operation{
		OperationID: "list-my-phones",
		Method:      http.MethodGet,
		Path:        "/phones",
		Summary:     "List my phones",
		Description: "The phones linked to the current user, with when each was last seen",
		Tags:        []string{"Phones"},
		Security:    sessionOnly,
	}, h.ListPhones)

	huma.Register(api, huma.Operation{
		OperationID: "create-phone-link-code",
		Method:      http.MethodPost,
		Path:        "/phones/link-code",
		Summary:     "Make a code that links a phone",
		Description: "A one-time code, valid for ten minutes, to scan or type in the Nestor app of a phone",
		Tags:        []string{"Phones"},
		Security:    sessionOnly,
	}, h.CreateLinkCode)

	huma.Register(api, huma.Operation{
		OperationID: "unlink-my-phone",
		Method:      http.MethodDelete,
		Path:        "/phones/{id}",
		Summary:     "Unlink one of my phones",
		Description: "The key of the phone stops working at once",
		Tags:        []string{"Phones"},
		Security:    sessionOnly,
	}, h.UnlinkPhone)

	// The app of a phone has no account yet: it proves itself with a one-time code, then with its own key.
	huma.Register(api, huma.Operation{
		OperationID:  "link-phone",
		Method:       http.MethodPost,
		Path:         "/phones/link",
		Summary:      "Link a phone",
		Description:  "Called by the Nestor app of a phone with a one-time code; returns the phone's key, once",
		Tags:         []string{"Phones"},
		Security:     []map[string][]string{},
		MaxBodyBytes: 4096,
	}, h.LinkPhone)

	huma.Register(api, huma.Operation{
		OperationID: "get-current-phone",
		Method:      http.MethodGet,
		Path:        "/phones/current",
		Summary:     "What the calling phone may do",
		Description: "Called by a linked phone with its key: its name, its owner's, its rights and the owner's home page",
		Tags:        []string{"Phones"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, h.CurrentPhone)

	huma.Register(api, huma.Operation{
		OperationID: "list-phone-alerts",
		Method:      http.MethodGet,
		Path:        "/phones/current/alerts",
		Summary:     "What needs attention on the server",
		Description: "For the Nestor app of a phone: a nearly full disk, an app short of memory. Empty when the owner may not see it.",
		Tags:        []string{"Phones"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, h.CurrentAlerts)

	huma.Register(api, huma.Operation{
		OperationID: "unlink-current-phone",
		Method:      http.MethodDelete,
		Path:        "/phones/current",
		Summary:     "Unlink the calling phone",
		Tags:        []string{"Phones"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, h.UnlinkCurrentPhone)
}
