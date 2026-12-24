package remote

import (
	"context"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	RemoteHandler struct {
		service *RemoteService
	}

	UpdateRemoteAccessInput struct {
		Body types.RemoteAccessInput
	}
)

func (h *RemoteHandler) GetRemoteAccess(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.RemoteAccess], error) {
	return answer(h.service.Status(ctx))
}

func (h *RemoteHandler) UpdateRemoteAccess(ctx context.Context, input *UpdateRemoteAccessInput) (*handlerutil.Out[types.RemoteAccess], error) {
	return answer(h.service.Update(ctx, input.Body))
}

func (h *RemoteHandler) ConnectRemoteAccess(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.RemoteAccess], error) {
	return answer(h.service.Connect(ctx))
}

func (h *RemoteHandler) RenewRemoteAccess(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.RemoteAccess], error) {
	return answer(h.service.Renew(ctx))
}

func (h *RemoteHandler) DisconnectRemoteAccess(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.RemoteAccess], error) {
	return answer(h.service.Disconnect(ctx))
}

func answer(access types.RemoteAccess, err error) (*handlerutil.Out[types.RemoteAccess], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.RemoteAccess]{Body: types.ApiResponse[types.RemoteAccess]{Success: true, Data: access}}, nil
}
