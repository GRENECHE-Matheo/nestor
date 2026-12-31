package hosting

import (
	"context"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/types/v3"
)

type (
	Handler struct {
		spaces    *Spaces
		placement *Placement
	}

	// trialChange is what a change may do to temporary spaces: give one an end, or take copies out of one.
	trialChange struct {
		days       *int
		spaceID    string
		projectIDs []string
	}

	ShareInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.SetHostingSpaceShare
	}

	PartsInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.SetHostingAppParts
	}

	PlaceAppInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.PlaceHostingApp
	}

	RemoveAppInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		ProjectID     string `path:"projectId" doc:"Project ID"`
		Revision      int64  `query:"revision" minimum:"1" required:"true" doc:"Current space revision"`
	}

	EmptySpaceInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Revision      int64  `query:"revision" minimum:"1" required:"true" doc:"Current space revision"`
	}

	CreateGroupInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.SaveHostingGroup
	}

	SaveGroupInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.SaveHostingGroup
	}

	CapacityInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
	}

	UsageInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Period        string `query:"period" default:"now" enum:"now,day,week" doc:"Whether to add the averages of the last day or week"`
	}

	ConfigureCapacityInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		Body          types.ConfigureHostingCapacity
	}

	TrialInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		SpaceID       string `path:"spaceId" doc:"Hosting space ID"`
		Body          types.SetHostingTrial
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

func NewHandler(spaces *Spaces, placement *Placement) *Handler {
	return &Handler{spaces: spaces, placement: placement}
}

func (h *Handler) Overview(ctx context.Context, input *CapacityInput) (*handlerutil.Out[types.HostingOverview], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsList, authz.PermContainersRead}); err != nil {
		return nil, err
	}
	overview, err := h.placement.Overview(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.HostingOverview]{Body: types.ApiResponse[types.HostingOverview]{Success: true, Data: overview}}, nil
}

func (h *Handler) Usage(ctx context.Context, input *UsageInput) (*handlerutil.Out[types.Usage], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsList, authz.PermContainersRead}); err != nil {
		return nil, err
	}
	usage, err := h.placement.Usage(ctx, input.Period)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.Usage]{Body: types.ApiResponse[types.Usage]{Success: true, Data: usage}}, nil
}

func (h *Handler) Groups(ctx context.Context, input *CapacityInput) (*handlerutil.Out[[]types.HostingGroup], error) {
	groups, err := h.placement.Groups(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	if allowed := middleware.AllowedProjectIDs(ctx, input.EnvironmentID, authz.PermProjectsList); allowed != nil {
		groups = withOnly(groups, allowed)
	}
	if readable := middleware.AllowedProjectIDs(ctx, input.EnvironmentID, authz.PermProjectsRead); readable != nil && len(readable) == 0 {
		groups = withoutShares(groups)
	}
	return &handlerutil.Out[[]types.HostingGroup]{Body: types.ApiResponse[[]types.HostingGroup]{Success: true, Data: groups}}, nil
}

func (h *Handler) CreateGroup(ctx context.Context, input *CreateGroupInput) (*handlerutil.Out[types.HostingGroup], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: input.Body.TrialDays, projectIDs: input.Body.ProjectIDs, spaceID: ""}, func(user types.Actor) (types.HostingGroup, error) {
		return h.placement.SaveGroup(ctx, "", input.Body, user)
	})
}

func (h *Handler) SaveGroup(ctx context.Context, input *SaveGroupInput) (*handlerutil.Out[types.HostingGroup], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: input.Body.TrialDays, projectIDs: input.Body.ProjectIDs, spaceID: input.SpaceID}, func(user types.Actor) (types.HostingGroup, error) {
		return h.placement.SaveGroup(ctx, input.SpaceID, input.Body, user)
	})
}

func (h *Handler) SetTrial(ctx context.Context, input *TrialInput) (*handlerutil.Out[types.HostingGroup], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: &input.Body.Days, projectIDs: nil, spaceID: input.SpaceID}, func(user types.Actor) (types.HostingGroup, error) {
		return h.placement.SetTrial(ctx, input.SpaceID, input.Body.Days, user)
	})
}

func (h *Handler) SetShare(ctx context.Context, input *ShareInput) (*handlerutil.Out[types.HostingOverview], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: nil, projectIDs: nil, spaceID: ""}, func(user types.Actor) (types.HostingOverview, error) {
		return h.placement.SetShare(ctx, input.SpaceID, input.Body, user)
	})
}

func (h *Handler) SetParts(ctx context.Context, input *PartsInput) (*handlerutil.Out[types.HostingOverview], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: nil, projectIDs: nil, spaceID: ""}, func(user types.Actor) (types.HostingOverview, error) {
		return h.placement.SetParts(ctx, input.SpaceID, input.Body, user)
	})
}

func (h *Handler) PlaceApp(ctx context.Context, input *PlaceAppInput) (*handlerutil.Out[types.HostingOverview], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: nil, projectIDs: []string{input.Body.ProjectID}, spaceID: ""}, func(user types.Actor) (types.HostingOverview, error) {
		return h.placement.Place(ctx, input.SpaceID, input.Body, user)
	})
}

func (h *Handler) RemoveApp(ctx context.Context, input *RemoveAppInput) (*handlerutil.Out[types.HostingOverview], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: nil, projectIDs: []string{input.ProjectID}, spaceID: ""}, func(user types.Actor) (types.HostingOverview, error) {
		return h.placement.Remove(ctx, input.SpaceID, input.ProjectID, input.Revision, user)
	})
}

func (h *Handler) DeleteWithApps(ctx context.Context, input *EmptySpaceInput) (*handlerutil.Out[types.HostingOverview], error) {
	return h.placed(ctx, input.EnvironmentID, trialChange{days: nil, projectIDs: nil, spaceID: input.SpaceID}, func(user types.Actor) (types.HostingOverview, error) {
		return h.placement.Delete(ctx, input.SpaceID, input.Revision, user)
	})
}

// placed runs a change that sets container limits, which needs both project and container rights. Giving a space an end stops
// its apps later, and taking a copy out of its trial may start it again: both need the right to do it now.
func (h *Handler) placed[T any](
	ctx context.Context, environmentID string, trial trialChange, change func(types.Actor) (T, error),
) (*handlerutil.Out[T], error) {
	needed := []string{authz.PermProjectsUpdate, authz.PermContainersUpdate}
	if kit.FromPtr(trial.days) > 0 {
		needed = append(needed, authz.PermProjectsDown)
	}
	copies, err := h.spaces.HoldsCopies(ctx, trial.spaceID, trial.projectIDs)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	if copies {
		needed = append(needed, authz.PermProjectsDeploy)
	}
	if permErr := middleware.RequirePermissions(ctx, environmentID, needed); permErr != nil {
		return nil, permErr
	}
	user, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	result, err := change(*user)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[T]{Body: types.ApiResponse[T]{Success: true, Data: result}}, nil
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
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, []string{authz.PermProjectsRead}); err != nil {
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
