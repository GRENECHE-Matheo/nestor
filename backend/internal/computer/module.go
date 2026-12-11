package computer

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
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
	}, authz.PermSettingsRead, h.ListComputers)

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
	}, authz.PermSettingsUpdate, h.WakeComputer)
}
