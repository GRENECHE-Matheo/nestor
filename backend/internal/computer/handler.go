package computer

import (
	"context"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2/sse"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/httpx"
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

	OrderComputerInput struct {
		ID   string `path:"id" doc:"Computer identifier"`
		Body types.ComputerOrderInput
	}

	LinkAgentInput struct {
		Body types.ComputerAgentLinkInput
	}

	PollAgentInput struct {
		Key  string `header:"X-Nestor-PC-Key" required:"true" doc:"Secret key the app received when it was linked"`
		Body types.ComputerAgentReport
	}

	ComputerStreamEvent struct {
		Type      string                `json:"type"`
		Computers []types.ComputerState `json:"computers,omitempty"`
	}
)

const (
	computerStreamHeartbeatInterval = 15 * time.Second
	computerStreamDeadPeerTimeout   = 45 * time.Second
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

func (h *ComputerHandler) CreateLinkCode(_ context.Context, _ *struct{}) (*handlerutil.Out[types.ComputerLinkCode], error) {
	code, err := h.service.CreateLinkCode()
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ComputerLinkCode]{Body: types.ApiResponse[types.ComputerLinkCode]{Success: true, Data: code}}, nil
}

func (h *ComputerHandler) LinkAgent(ctx context.Context, input *LinkAgentInput) (*handlerutil.Out[types.ComputerAgentLink], error) {
	clientIP := handlerutil.SessionMetaFromContext(ctx, "").IPAddress
	link, err := h.service.LinkAgent(WithLinkClientIP(ctx, clientIP), input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ComputerAgentLink]{Body: types.ApiResponse[types.ComputerAgentLink]{Success: true, Data: link}}, nil
}

func (h *ComputerHandler) PollAgent(ctx context.Context, input *PollAgentInput) (*handlerutil.Out[types.ComputerOrder], error) {
	order, err := h.service.Poll(ctx, input.Key, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ComputerOrder]{Body: types.ApiResponse[types.ComputerOrder]{Success: true, Data: order}}, nil
}

func (h *ComputerHandler) OrderComputer(ctx context.Context, input *OrderComputerInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.Order(ctx, input.ID, input.Body.Order); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: "Order sent to the PC"}},
	}, nil
}

func (h *ComputerHandler) UnlinkAgent(ctx context.Context, input *ComputerIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.Unlink(ctx, input.ID); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: "App unlinked"}},
	}, nil
}

// StreamComputers pushes « Mes PC » state changes in real time over Server-Sent Events.
func (h *ComputerHandler) StreamComputers(ctx context.Context, _ *struct{}, send sse.Sender) {
	releaseDeadPeerTimeout, timeoutErr := httpx.AcquireDeadPeerTimeout(ctx, computerStreamDeadPeerTimeout)
	if timeoutErr != nil {
		slog.DebugContext(ctx, "could not bound computer stream dead-peer timeout", "error", timeoutErr)
	}
	defer releaseDeadPeerTimeout()

	updates, unsubscribe := h.service.Subscribe(ctx)
	defer unsubscribe()

	heartbeat := time.NewTicker(computerStreamHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		var event ComputerStreamEvent
		select {
		case <-ctx.Done():
			return
		case states := <-updates:
			event = ComputerStreamEvent{Type: "snapshot", Computers: states}
		case <-heartbeat.C:
			event = ComputerStreamEvent{Type: "heartbeat"}
		}
		if ctx.Err() != nil {
			return
		}
		if err := send.Data(event); err != nil {
			slog.DebugContext(ctx, "computer stream disconnected", "error", err)
			return
		}
	}
}
