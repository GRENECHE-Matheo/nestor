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

	JobInput struct {
		ID string `path:"id" doc:"Identifier of the install"`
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
		OperationID: "get-app-install",
		Method:      http.MethodGet,
		Path:        "/install/jobs/{id}",
		Summary:     "How an install goes",
		Description: "Where an install stands; once done, the admin account Nestor made is given once",
		Tags:        []string{"Install"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.Job)
}

func (h *InstallerHandler) Prepare(ctx context.Context, input *PrepareInput) (*handlerutil.Out[types.InstallPlan], error) {
	plan, err := h.service.Prepare(ctx, input.ID, input.Body.InstallContext)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallPlan]{Body: types.ApiResponse[types.InstallPlan]{Success: true, Data: plan}}, nil
}

func (h *InstallerHandler) Install(ctx context.Context, input *InstallInput) (*handlerutil.Out[types.InstallJob], error) {
	// Installing writes a project and deploys it.
	if permissions, _ := middleware.PermissionsFromContext(ctx); !permissions.AllowsRoute(authz.PermProjectsDeploy, "") {
		return nil, huma.Error403Forbidden("permission denied: " + authz.PermProjectsDeploy)
	}
	started, err := h.service.Install(ctx, handlerutil.CurrentActor(ctx), input.ID, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.InstallJob]{Body: types.ApiResponse[types.InstallJob]{Success: true, Data: started}}, nil
}

func (h *InstallerHandler) Job(ctx context.Context, input *JobInput) (*JobResult, error) {
	installing, err := h.service.Job(ctx, handlerutil.CurrentActor(ctx), input.ID)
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
