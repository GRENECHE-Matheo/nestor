package assistant

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	handler     struct{ service *service }
	ModelsInput struct{ Body types.AssistantCatalog }
	ChatInput   struct{ Body types.AssistantQuestion }
)

func (h *handler) options(_ context.Context, _ *struct{}) (*handlerutil.Out[types.AssistantOptions], error) {
	return &handlerutil.Out[types.AssistantOptions]{Body: types.ApiResponse[types.AssistantOptions]{Success: true, Data: h.service.options()}}, nil
}

func (h *handler) chat(ctx context.Context, in *ChatInput) (*handlerutil.Out[types.AssistantReply], error) {
	reply, err := h.service.reply(ctx, in.Body)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("Chat unavailable")
	}
	return &handlerutil.Out[types.AssistantReply]{Body: types.ApiResponse[types.AssistantReply]{Success: true, Data: types.AssistantReply{Reply: reply}}}, nil
}

func (h *handler) models(ctx context.Context, in *ModelsInput) (*handlerutil.Out[types.AssistantModels], error) {
	ids, err := h.service.models(ctx, in.Body)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("Model list unavailable")
	}
	return &handlerutil.Out[types.AssistantModels]{Body: types.ApiResponse[types.AssistantModels]{Success: true, Data: types.AssistantModels{Models: ids}}}, nil
}
