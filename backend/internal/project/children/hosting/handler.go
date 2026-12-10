package hosting

import (
	"context"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

type (
	Handler struct {
		spaces *Spaces
	}

	CapacityInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
	}

	ConfigureCapacityInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.ConfigureHostingCapacity
	}

	ReserveSpaceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.ReserveHostingSpace
	}

	ListSpacesInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Archived      string `query:"archived" default:"false" enum:"false,true,all" doc:"Whether to list active, archived or all spaces"`
		Start         int    `query:"start" default:"0" minimum:"0" doc:"Start index"`
		Limit         int    `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Items per page"`
	}

	SpaceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
	}

	CreateSpaceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.CreateHostingSpace
	}

	UpdateSpaceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.UpdateHostingSpace
	}

	SpaceRevisionInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.HostingSpaceRevision
	}

	ListSpaceProjectsInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Start         int    `query:"start" default:"0" minimum:"0" doc:"Start index"`
		Limit         int    `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Items per page"`
	}

	SpaceProjectInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		ProjectID     string `path:"projectId" doc:"Existing project ID on this host"`
		Body          types.HostingSpaceRevision
	}
)

func NewHandler(spaces *Spaces) *Handler {
	return &Handler{spaces: spaces}
}

func (h *Handler) GetCapacity(ctx context.Context, input *CapacityInput) (*handlerutil.Out[types.HostingCapacity], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermEnvironmentSettingsRead}); err != nil {
		return nil, err
	}
	capacity, err := h.spaces.GetCapacity(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingCapacity]{Body: types.ApiResponse[types.HostingCapacity]{Success: true, Data: capacity}}, nil
}

func (h *Handler) ConfigureCapacity(ctx context.Context, input *ConfigureCapacityInput) (*handlerutil.Out[types.HostingCapacity], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermEnvironmentSettingsUpdate}); err != nil {
		return nil, err
	}
	capacity, err := h.spaces.ConfigureCapacity(ctx, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingCapacity]{Body: types.ApiResponse[types.HostingCapacity]{Success: true, Data: capacity}}, nil
}

func (h *Handler) GetReservation(ctx context.Context, input *SpaceInput) (*handlerutil.Out[types.HostingSpaceReservation], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsRead}); err != nil {
		return nil, err
	}
	reservation, err := h.spaces.GetReservation(ctx, input.SpaceID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpaceReservation]{Body: types.ApiResponse[types.HostingSpaceReservation]{Success: true, Data: reservation}}, nil
}

func (h *Handler) Reserve(ctx context.Context, input *ReserveSpaceInput) (*handlerutil.Out[types.HostingSpaceReservation], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsUpdate}); err != nil {
		return nil, err
	}
	reservation, err := h.spaces.Reserve(ctx, input.SpaceID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpaceReservation]{Body: types.ApiResponse[types.HostingSpaceReservation]{Success: true, Data: reservation}}, nil
}

func (h *Handler) Release(ctx context.Context, input *SpaceRevisionInput) (*handlerutil.Out[types.HostingSpaceReservation], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsUpdate}); err != nil {
		return nil, err
	}
	reservation, err := h.spaces.Release(ctx, input.SpaceID, input.Body.Revision)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpaceReservation]{Body: types.ApiResponse[types.HostingSpaceReservation]{Success: true, Data: reservation}}, nil
}

func (h *Handler) List(ctx context.Context, input *ListSpacesInput) (*handlerutil.Page[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsList}); err != nil {
		return nil, err
	}
	spaces, page, err := h.spaces.List(ctx, pagination.Params{Start: input.Start, Limit: input.Limit}, input.Archived)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Page[types.HostingSpace]{
		Body: types.Paginated[types.HostingSpace]{Success: true, Data: spaces, Pagination: handlerutil.PaginationResponse(page)},
	}, nil
}

func (h *Handler) Get(ctx context.Context, input *SpaceInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsRead}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Get(ctx, input.SpaceID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Create(ctx context.Context, input *CreateSpaceInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsCreate}); err != nil {
		return nil, err
	}
	actor, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	space, err := h.spaces.Create(ctx, input.Body, actor.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Update(ctx context.Context, input *UpdateSpaceInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsUpdate}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Update(ctx, input.SpaceID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) ListProjects(ctx context.Context, input *ListSpaceProjectsInput) (*handlerutil.Page[types.HostingSpaceProject], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsList}); err != nil {
		return nil, err
	}
	projects, page, err := h.spaces.ListProjects(ctx, input.SpaceID, pagination.Params{Start: input.Start, Limit: input.Limit})
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Page[types.HostingSpaceProject]{
		Body: types.Paginated[types.HostingSpaceProject]{Success: true, Data: projects, Pagination: handlerutil.PaginationResponse(page)},
	}, nil
}

func (h *Handler) Attach(ctx context.Context, input *SpaceProjectInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsUpdate}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Attach(ctx, input.SpaceID, input.ProjectID, input.Body.Revision)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Detach(ctx context.Context, input *SpaceProjectInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsUpdate}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Detach(ctx, input.SpaceID, input.ProjectID, input.Body.Revision)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Archive(ctx context.Context, input *SpaceRevisionInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsArchive}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Archive(ctx, input.SpaceID, input.Body.Revision)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Unarchive(ctx context.Context, input *SpaceRevisionInput) (*handlerutil.Out[types.HostingSpace], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsArchive}); err != nil {
		return nil, err
	}
	space, err := h.spaces.Unarchive(ctx, input.SpaceID, input.Body.Revision)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingSpace]{Body: types.ApiResponse[types.HostingSpace]{Success: true, Data: space}}, nil
}

func (h *Handler) Delete(ctx context.Context, input *SpaceRevisionInput) (*handlerutil.Out[types.MessageResponse], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsDelete}); err != nil {
		return nil, err
	}
	if err := h.spaces.Delete(ctx, input.SpaceID, input.Body.Revision); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return handlerutil.MessageOutput("Hosting space deleted", ""), nil
}
