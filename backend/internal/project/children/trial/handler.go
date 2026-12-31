package trial

import (
	"context"

	"getarcane.dev/arcane/v3/internal/activity"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/middleware"
	activitylib "getarcane.dev/arcane/v3/pkg/activity"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	Handler struct {
		service    *Service
		activities *activity.ActivityService
		appCtx     context.Context
	}

	CheckInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		ProjectID     string `path:"projectId" doc:"Project ID"`
	}

	StartInput struct {
		EnvironmentID string `path:"id" doc:"Environment ID"`
		ProjectID     string `path:"projectId" doc:"ID of the project to copy"`
		Body          types.StartProjectTrial
	}
)

// required are the permissions a copy takes: it reads all the app holds, and leaves a new app, its volumes and its space.
var required = []string{
	authz.PermProjectsRead, authz.PermProjectsUpdate, authz.PermProjectsCreate, authz.PermProjectsDeploy, authz.PermProjectsBackup, authz.PermProjectsRestore,
	authz.PermProjectsDelete, authz.PermVolumesCreate, authz.PermContainersRead, authz.PermContainersUpdate,
}

func NewHandler(service *Service, activities *activity.ActivityService, appCtx context.Context) *Handler {
	return &Handler{service: service, activities: activities, appCtx: appCtx}
}

func (h *Handler) Check(ctx context.Context, input *CheckInput) (*handlerutil.Out[types.ProjectTrialCheck], error) {
	if err := middleware.RequirePermissions(ctx, input.EnvironmentID, required); err != nil {
		return nil, err
	}
	check, err := h.service.Check(ctx, input.ProjectID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ProjectTrialCheck]{Body: types.ApiResponse[types.ProjectTrialCheck]{Success: true, Data: check}}, nil
}

func (h *Handler) Start(ctx context.Context, input *StartInput) (*handlerutil.Out[types.ProjectTrial], error) {
	user, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	if allowErr := middleware.RequirePermissions(ctx, input.EnvironmentID, required); allowErr != nil {
		return nil, allowErr
	}
	started, run, err := h.service.Start(ctx, input.ProjectID, input.Body, *user)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	// The copy goes on when the person leaves the page.
	go func(ctx context.Context) {
		_, _ = activitylib.RunHandlerActivity(ctx, h.activities, activitylib.HandlerOptions{
			EnvironmentID:  input.EnvironmentID,
			Type:           types.ActivityTypeResourceAction,
			ResourceType:   "project",
			ResourceID:     input.ProjectID,
			ResourceName:   started.Name,
			User:           user,
			Step:           "Copying the app",
			Message:        "Copying the app to try something on it",
			SuccessMessage: "The copy runs beside the app",
			Metadata:       database.JSON{"action": "start_project_trial", "sourceProjectId": input.ProjectID, "backupId": input.Body.BackupID},
		}, run)
	}(activitylib.ActivityRuntimeContext(ctx, h.appCtx))
	return &handlerutil.Out[types.ProjectTrial]{Body: types.ApiResponse[types.ProjectTrial]{Success: true, Data: started}}, nil
}
