package minecraft

import (
	"context"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	MinecraftHandler struct {
		service *MinecraftService
	}

	ServerIDInput struct {
		ID string `path:"id" doc:"Container identifier of the server"`
	}

	PlayerInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Body types.MinecraftPlayerInput
	}

	PlayerPathInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Name string `path:"name" minLength:"2" maxLength:"16" pattern:"^[A-Za-z0-9_]+$" doc:"Minecraft player name"`
	}
)

func (h *MinecraftHandler) ListServers(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.MinecraftServerList], error) {
	servers, err := h.service.List(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftServerList]{
		Body: types.ApiResponse[types.MinecraftServerList]{Success: true, Data: types.MinecraftServerList{Servers: servers}},
	}, nil
}

func (h *MinecraftHandler) GetAccess(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftAccess], error) {
	access, err := h.service.Access(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftAccess]{Body: types.ApiResponse[types.MinecraftAccess]{Success: true, Data: access}}, nil
}

func (h *MinecraftHandler) AddToWhitelist(ctx context.Context, input *PlayerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetWhitelisted(ctx, input.ID, input.Body.Name, true), "Player added to the whitelist")
}

func (h *MinecraftHandler) RemoveFromWhitelist(ctx context.Context, input *PlayerPathInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetWhitelisted(ctx, input.ID, input.Name, false), "Player removed from the whitelist")
}

func (h *MinecraftHandler) AddOperator(ctx context.Context, input *PlayerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetOperator(ctx, input.ID, input.Body.Name, true), "Player made an operator")
}

func (h *MinecraftHandler) RemoveOperator(ctx context.Context, input *PlayerPathInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetOperator(ctx, input.ID, input.Name, false), "Operator rights taken back")
}

func done(err error, message string) (*handlerutil.Out[types.MessageResponse], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: message}},
	}, nil
}
