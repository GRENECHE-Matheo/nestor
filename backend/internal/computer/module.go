package computer

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
)

// RegisterComputers adds the « Mes PC » routes. They belong to the manager: the PCs are on its home network.
func RegisterComputers(api huma.API, service *ComputerService) {
	h := &ComputerHandler{service: service}

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-computers",
		Method:      http.MethodGet,
		Path:        "/computers",
		Summary:     "List computers",
		Description: "The PCs Nestor can wake up, each with whether it answers on the network",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, authz.PermComputersRead, h.ListComputers)

	sse.Register(api, huma.Operation{
		OperationID: "stream-computers",
		Method:      http.MethodGet,
		Path:        "/computers/events",
		Summary:     "Stream computer status changes",
		Description: "Live Server-Sent Events stream reporting PC online/offline state changes as they happen",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaRequiredPermission: authz.PermComputersRead},
		Middlewares: append(huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			httpx.SetStreamHeaders(ctx)
			next(ctx)
		}}, middleware.RequirePermission(api, authz.PermComputersRead)...),
	}, map[string]any{"message": ComputerStreamEvent{}}, h.StreamComputers)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "create-computer",
		Method:      http.MethodPost,
		Path:        "/computers",
		Summary:     "Add a computer",
		Description: "Add a PC Nestor can wake up with Wake-on-LAN",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.CreateComputer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "scan-network-computers",
		Method:      http.MethodPost,
		Path:        "/computers/scan",
		Summary:     "Find the devices of the home network",
		Description: "Devices that answered on the home network, with their IP and MAC addresses and their name, to add a PC",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.ScanNetwork)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-computer",
		Method:      http.MethodPut,
		Path:        "/computers/{id}",
		Summary:     "Update a computer",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.UpdateComputer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "delete-computer",
		Method:      http.MethodDelete,
		Path:        "/computers/{id}",
		Summary:     "Remove a computer",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.DeleteComputer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "wake-computer",
		Method:      http.MethodPost,
		Path:        "/computers/{id}/wake",
		Summary:     "Wake a computer",
		Description: "Send a Wake-on-LAN packet on the home network",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, authz.PermComputersControl, h.WakeComputer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "create-computer-link-code",
		Method:      http.MethodPost,
		Path:        "/computers/link-code",
		Summary:     "Make a code that links a PC's Nestor app",
		Description: "One-time code, valid ten minutes, that the Nestor desktop app of a PC uses to join « Mes PC »",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.CreateLinkCode)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "order-computer",
		Method:      http.MethodPost,
		Path:        "/computers/{id}/order",
		Summary:     "Turn a computer off or put it to sleep",
		Description: "Sent to the Nestor app installed on the PC, which only knows these two orders",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, authz.PermComputersControl, h.OrderComputer)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "unlink-computer-agent",
		Method:      http.MethodDelete,
		Path:        "/computers/{id}/agent",
		Summary:     "Unlink a PC's Nestor app",
		Tags:        []string{"Computers"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermSettingsUpdate, h.UnlinkAgent)

	// The app of a PC has no account: it proves itself with a one-time code, then with its own key.
	huma.Register(api, huma.Operation{
		OperationID:  "link-computer-agent",
		Method:       http.MethodPost,
		Path:         "/computers/agent/link",
		Summary:      "Link a PC's Nestor app",
		Description:  "Called by the Nestor desktop app with a one-time code from « Mes PC »; returns the app's key, once",
		Tags:         []string{"Computers"},
		Security:     []map[string][]string{},
		MaxBodyBytes: 4096,
	}, h.LinkAgent)

	huma.Register(api, huma.Operation{
		OperationID:  "poll-computer-agent",
		Method:       http.MethodPost,
		Path:         "/computers/agent/poll",
		Summary:      "Check in from a PC's Nestor app",
		Description:  "Called by the Nestor desktop app with its key: reports the PC's address and waits briefly for an order",
		Tags:         []string{"Computers"},
		Security:     []map[string][]string{},
		MaxBodyBytes: 4096,
	}, h.PollAgent)
}
