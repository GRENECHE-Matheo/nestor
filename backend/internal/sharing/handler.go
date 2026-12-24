package sharing

import (
	"context"

	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	SharingHandler struct {
		service *SharingService
	}

	UpdateFileSharingInput struct {
		Body types.FileSharingInput
	}

	ListServerFoldersInput struct {
		Path string `query:"path" doc:"Folder to look into" maxLength:"1000"`
	}
)

func (h *SharingHandler) GetFileSharing(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.FileSharing], error) {
	return answer(h.service.Status(ctx))
}

func (h *SharingHandler) UpdateFileSharing(ctx context.Context, input *UpdateFileSharingInput) (*handlerutil.Out[types.FileSharing], error) {
	return answer(h.service.Save(ctx, handlerutil.CurrentActor(ctx), input.Body))
}

func (h *SharingHandler) StartFileSharing(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.FileSharing], error) {
	return answer(h.service.Start(ctx, handlerutil.CurrentActor(ctx)))
}

func (h *SharingHandler) StopFileSharing(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.FileSharing], error) {
	return answer(h.service.Stop(ctx, handlerutil.CurrentActor(ctx)))
}

func (h *SharingHandler) ListServerFolders(ctx context.Context, input *ListServerFoldersInput) (*handlerutil.Out[types.ServerFolders], error) {
	return answer(h.service.Folders(ctx, input.Path))
}

func answer[T any](data T, err error) (*handlerutil.Out[T], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[T]{Body: types.ApiResponse[T]{Success: true, Data: data}}, nil
}
