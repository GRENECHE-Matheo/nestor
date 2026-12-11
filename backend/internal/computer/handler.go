package computer

import (
	"context"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	ComputerHandler struct {
		service *ComputerService
	}

	CreateComputerInput struct {
		Body types.ComputerInput
	}

	UpdateComputerInput struct {
		ID   string `path:"id" doc:"Computer identifier"`
		Body types.ComputerInput
	}

	ComputerIDInput struct {
		ID string `path:"id" doc:"Computer identifier"`
	}
)

func (h *ComputerHandler) ListComputers(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.ComputerList], error) {
	states, err := h.service.List(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ComputerList]{
		Body: types.ApiResponse[types.ComputerList]{Success: true, Data: types.ComputerList{Computers: states}},
	}, nil
}

func (h *ComputerHandler) CreateComputer(ctx context.Context, input *CreateComputerInput) (*handlerutil.Out[types.Computer], error) {
	computer, err := h.service.Create(ctx, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.Computer]{Body: types.ApiResponse[types.Computer]{Success: true, Data: computer}}, nil
}

func (h *ComputerHandler) UpdateComputer(ctx context.Context, input *UpdateComputerInput) (*handlerutil.Out[types.Computer], error) {
	computer, err := h.service.Update(ctx, input.ID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.Computer]{Body: types.ApiResponse[types.Computer]{Success: true, Data: computer}}, nil
}

func (h *ComputerHandler) DeleteComputer(ctx context.Context, input *ComputerIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.Delete(ctx, input.ID); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: "Computer removed"}},
	}, nil
}

func (h *ComputerHandler) WakeComputer(ctx context.Context, input *ComputerIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.Wake(ctx, input.ID); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: "Wake-up packet sent"}},
	}, nil
}

func (h *ComputerHandler) ScanNetwork(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.NetworkDeviceList], error) {
	devices, err := h.service.Scan(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.NetworkDeviceList]{
		Body: types.ApiResponse[types.NetworkDeviceList]{Success: true, Data: types.NetworkDeviceList{Devices: devices}},
	}, nil
}
