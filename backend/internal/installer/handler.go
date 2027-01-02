package installer

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	AdGuardInput struct {
		ID   string `path:"containerId" pattern:"^[0-9a-f]{64}$"`
		Body types.AdGuardSetup
	}
	AdGuardResult struct {
		CacheControl string `header:"Cache-Control"`
		Body         types.ApiResponse[types.AdGuardState]
	}
	ForgeSetupInput struct{ Body types.ForgeSetup }
	ForgeListInput  struct {
		Page int `query:"page" default:"1" minimum:"1" maximum:"100000"`
	}
	ForgeRepositoryInput struct{ Body types.ForgeCreate }
	InstallerHandler     struct {
		service *InstallerService
	}

	PrepareInput struct {
		ID   string `path:"id" doc:"Identifier of the catalogue app"`
		Body types.InstallPrepareInput
	}

	InstallInput struct {
		ID   string `path:"id" doc:"Identifier of the catalogue app"`
		Body types.InstallInput
	}

	RepositoryPlanInput struct{ Body types.RepositoryRequest }

	RepositoryInstallInput struct{ Body types.RepositoryInstall }

	OriginInput struct {
		ProjectID string `path:"projectId" maxLength:"128" doc:"Project of the app"`
		Refresh   bool   `query:"refresh" doc:"Ask the repository again instead of using its last answer"`
	}

	OriginPreviewInput struct {
		ProjectID string `path:"projectId" maxLength:"128" doc:"Project of the app"`
		Commit    string `path:"commit" pattern:"^[0-9a-f]{40}$" doc:"Commit to move the app to"`
		Body      types.InstallPrepareInput
	}

	MoveOriginInput struct {
		ProjectID string `path:"projectId" maxLength:"128" doc:"Project of the app"`
		Body      types.MoveOrigin
	}

	SitePlanInput struct{ Body types.SitePlanInput }

	SiteInput struct{ Body types.SiteInput }

	SiteChangeInput struct {
		ProjectID string `path:"projectId" maxLength:"128" doc:"Project of the site"`
		Body      types.SiteChange
	}

	SiteBackInput struct {
		ProjectID string `path:"projectId" maxLength:"128" doc:"Project of the site"`
		Body      types.InstallPrepareInput
	}

	JobInput struct {
		ID   string `path:"id" doc:"Identifier of the install"`
		Away bool   `query:"away" doc:"Whether nobody looks at the answer: the end of the install then stays to be told"`
	}
	JobsResult struct {
		CacheControl string `header:"Cache-Control"`
		Body         types.ApiResponse[[]types.InstallJob]
	}
	JobResult struct {
		CacheControl string `header:"Cache-Control"`
		Body         types.ApiResponse[types.InstallJob]
	}
)

// RegisterInstaller adds the routes to install a catalogue app in one click. Installing makes and starts a project:
// it needs the right to create projects.
func RegisterInstaller(api huma.API, service *InstallerService) {
	h := &InstallerHandler{service: service}

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "adguard-first-run", Method: http.MethodPost, Path: "/install/adguard/{containerId}",
		Summary: "Check or complete the AdGuard Home setup wizard once", Tags: []string{"Install"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermContainersExec, h.firstRun)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "install-git-host", Method: http.MethodPost, Path: "/install/forge",
		Summary: "Install a private Forgejo service on the manager", Tags: []string{"Install"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsCreate, h.installForge)
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "list-hosted-repositories", Method: http.MethodGet, Path: "/install/forge",
		Summary: "List repositories on the manager's Forgejo instance", Tags: []string{"Install"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermGitReposList, h.listForge)
	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "create-hosted-repository", Method: http.MethodPost, Path: "/install/forge/repositories",
		Summary: "Create a repository on the manager's Forgejo instance", Tags: []string{"Install"}, Security: handlerutil.DefaultOperationSecurity(),
	}), authz.PermGitReposCreate, h.createHostedRepo)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "prepare-app-install",
		Method:      http.MethodPost,
		Path:        "/install/templates/{id}/plan",
		Summary:     "What installing a catalogue app does",
		Description: "The ports and settings Nestor fills by itself, and the questions left",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Prepare)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "install-app",
		Method:      http.MethodPost,
		Path:        "/install/templates/{id}",
		Summary:     "Install a catalogue app",
		Description: "Nestor fills the app's settings, makes its project and starts it in the background",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Install)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "prepare-repository-install",
		Method:      http.MethodPost,
		Path:        "/install/repositories/plan",
		Summary:     "What installing an app from a repository does",
		Description: "Reads the repository and tells how its app would run, or what prevents it. Nothing is installed",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.PrepareRepository)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "install-repository",
		Method:      http.MethodPost,
		Path:        "/install/repositories",
		Summary:     "Install an app from a repository",
		Description: "Builds the app at one commit, makes its project and starts it in the background",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.InstallRepository)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-app-origin",
		Method:      http.MethodGet,
		Path:        "/install/origins/{projectId}",
		Summary:     "Which repository an app comes from",
		Description: "The version it runs, the newest one and those that ran before; nothing for an app that comes from no repository",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.Origin)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "preview-app-version",
		Method:      http.MethodPost,
		Path:        "/install/origins/{projectId}/versions/{commit}",
		Summary:     "What moving an app to another version does",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.PreviewMove)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "move-app-version",
		Method:      http.MethodPost,
		Path:        "/install/origins/{projectId}",
		Summary:     "Move an app to another version of its repository",
		Description: "Builds the version while the app runs, backs the app up, then replaces it. It goes back by itself when the new version does not start",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.MoveOrigin)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "prepare-site",
		Method:      http.MethodPost,
		Path:        "/install/sites/plan",
		Summary:     "Which website is in an archive",
		Description: "Finds the pages of an uploaded .zip, or tells what prevents them from being shown. Nothing is installed",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.PrepareSite)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "install-site",
		Method:      http.MethodPost,
		Path:        "/install/sites",
		Summary:     "Show a website",
		Description: "Makes a project that serves the files of an uploaded .zip on the home network, and starts it in the background",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.InstallSite)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "replace-site",
		Method:      http.MethodPost,
		Path:        "/install/sites/{projectId}",
		Summary:     "Show a new version of a website",
		Description: "Replaces the files of a website by those of an uploaded .zip. The version shown before stays on the server",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.ReplaceSite)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "take-site-back",
		Method:      http.MethodPost,
		Path:        "/install/sites/{projectId}/back",
		Summary:     "Show the version of a website that came before",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.TakeSiteBack)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-app-installs",
		Method:      http.MethodGet,
		Path:        "/install/jobs",
		Summary:     "Installs to follow",
		Description: "The installs and the changes of version that you started and that go on, or that ended without you looking",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.Jobs)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-app-install",
		Method:      http.MethodGet,
		Path:        "/install/jobs/{id}",
		Summary:     "How an install goes",
		Description: "Where an install stands; once done, the admin account Nestor made is given once",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.Job)
}

func (h *InstallerHandler) Prepare(ctx context.Context, input *PrepareInput) (*handlerutil.Out[types.InstallPlan], error) {
	plan, err := h.service.Prepare(ctx, input.ID, input.Body.InstallContext)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallPlan]{Body: types.ApiResponse[types.InstallPlan]{Success: true, Data: plan}}, nil
}

func (h *InstallerHandler) Install(ctx context.Context, input *InstallInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.Install(ctx, handlerutil.CurrentActor(ctx), input.ID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

// mayDeploy refuses those who may write a project but not start it: installing an app does both.
func mayDeploy(ctx context.Context) error {
	return middleware.RequirePermissions(ctx, "", []string{authz.PermProjectsDeploy})
}

func (h *InstallerHandler) PrepareRepository(ctx context.Context, input *RepositoryPlanInput) (*handlerutil.Out[types.RepositoryPlan], error) {
	plan, err := h.service.PrepareRepository(ctx, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.RepositoryPlan]{Body: types.ApiResponse[types.RepositoryPlan]{Success: true, Data: plan}}, nil
}

func (h *InstallerHandler) InstallRepository(ctx context.Context, input *RepositoryInstallInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.InstallRepository(ctx, handlerutil.CurrentActor(ctx), input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) Origin(ctx context.Context, input *OriginInput) (*handlerutil.Out[*types.ProjectOrigin], error) {
	told, err := h.service.Origin(ctx, input.ProjectID, input.Refresh)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[*types.ProjectOrigin]{Body: types.ApiResponse[*types.ProjectOrigin]{Success: true, Data: told}}, nil
}

func (h *InstallerHandler) PreviewMove(ctx context.Context, input *OriginPreviewInput) (*handlerutil.Out[types.OriginChange], error) {
	preview, err := h.service.PreviewMove(ctx, input.ProjectID, input.Commit, input.Body.InstallContext)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.OriginChange]{Body: types.ApiResponse[types.OriginChange]{Success: true, Data: preview}}, nil
}

func (h *InstallerHandler) MoveOrigin(ctx context.Context, input *MoveOriginInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.MoveOrigin(ctx, handlerutil.CurrentActor(ctx), input.ProjectID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) PrepareSite(ctx context.Context, input *SitePlanInput) (*handlerutil.Out[types.SitePlan], error) {
	plan, err := h.service.PlanSite(ctx, input.Body.UploadID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.SitePlan]{Body: types.ApiResponse[types.SitePlan]{Success: true, Data: plan}}, nil
}

func (h *InstallerHandler) InstallSite(ctx context.Context, input *SiteInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.InstallSite(ctx, handlerutil.CurrentActor(ctx), input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) ReplaceSite(ctx context.Context, input *SiteChangeInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.ReplaceSite(ctx, handlerutil.CurrentActor(ctx), input.ProjectID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) TakeSiteBack(ctx context.Context, input *SiteBackInput) (*handlerutil.Out[types.InstallJob], error) {
	if err := mayDeploy(ctx); err != nil {
		return nil, err
	}
	started, err := h.service.TakeSiteBack(ctx, handlerutil.CurrentActor(ctx), input.ProjectID, input.Body.InstallContext)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) Jobs(ctx context.Context, _ *struct{}) (*JobsResult, error) {
	listed := h.service.Jobs(ctx, handlerutil.CurrentActor(ctx))
	return &JobsResult{CacheControl: "no-store", Body: types.ApiResponse[[]types.InstallJob]{Success: true, Data: listed}}, nil
}

func (h *InstallerHandler) Job(ctx context.Context, input *JobInput) (*JobResult, error) {
	installing, err := h.service.Job(ctx, handlerutil.CurrentActor(ctx), input.ID, !input.Away)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &JobResult{CacheControl: "no-store", Body: types.ApiResponse[types.InstallJob]{Success: true, Data: installing}}, nil
}

func (h *InstallerHandler) firstRun(ctx context.Context, input *AdGuardInput) (*AdGuardResult, error) {
	result, err := h.service.AdGuard(ctx, input.ID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &AdGuardResult{CacheControl: "no-store", Body: types.ApiResponse[types.AdGuardState]{Success: true, Data: result}}, nil
}

func (h *InstallerHandler) installForge(ctx context.Context, in *ForgeSetupInput) (*handlerutil.Out[types.InstallJob], error) {
	started, err := h.service.InstallForge(ctx, handlerutil.CurrentActor(ctx), in.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) listForge(ctx context.Context, in *ForgeListInput) (*handlerutil.Out[types.ForgeStatus], error) {
	status, err := h.service.ForgeStatus(ctx, handlerutil.CurrentActor(ctx), in.Page)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ForgeStatus]{Body: types.ApiResponse[types.ForgeStatus]{Success: true, Data: status}}, nil
}

func (h *InstallerHandler) createHostedRepo(ctx context.Context, in *ForgeRepositoryInput) (*handlerutil.Out[types.ForgeRepo], error) {
	created, err := h.service.CreateHostedRepo(ctx, in.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.ForgeRepo]{Body: types.ApiResponse[types.ForgeRepo]{Success: true, Data: created}}, nil
}
