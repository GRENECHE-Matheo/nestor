package takeover

import (
	"context"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	TakeoverHandler struct {
		service *TakeoverService
	}

	ContainerInput struct {
		ID string `path:"id" doc:"Identifier or name of one of the app's containers"`
	}

	TakeInput struct {
		ID   string `path:"id" doc:"Identifier or name of one of the app's containers"`
		Body types.TakeoverInput
	}
)

func (h *TakeoverHandler) ListApps(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.TakeoverAppList], error) {
	apps, err := h.service.List(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.TakeoverAppList]{Body: types.ApiResponse[types.TakeoverAppList]{Success: true, Data: types.TakeoverAppList{Apps: apps}}}, nil
}

func (h *TakeoverHandler) GetPlan(ctx context.Context, input *ContainerInput) (*handlerutil.Out[types.TakeoverPlan], error) {
	plan, err := h.service.Plan(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.TakeoverPlan]{Body: types.ApiResponse[types.TakeoverPlan]{Success: true, Data: plan}}, nil
}

func (h *TakeoverHandler) Take(ctx context.Context, input *TakeInput) (*handlerutil.Out[types.TakeoverResult], error) {
	result, err := h.service.Take(ctx, handlerutil.CurrentActor(ctx), input.ID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.TakeoverResult]{Body: types.ApiResponse[types.TakeoverResult]{Success: true, Data: result}}, nil
}
