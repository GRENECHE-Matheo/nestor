package project

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/danielgtaylor/huma/v2"
	mobyContainer "github.com/moby/moby/api/types/container"

	updatertypes "kit.getarcane.app/updater/types"

	"getarcane.dev/arcane/v3/internal/activity"
	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/image"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/middleware"
	projectbackup "getarcane.dev/arcane/v3/internal/project/children/backup"
	"getarcane.dev/arcane/v3/internal/project/children/bundle"
	"getarcane.dev/arcane/v3/internal/project/children/hosting"
	"getarcane.dev/arcane/v3/internal/project/children/listing"
	"getarcane.dev/arcane/v3/internal/project/children/transfer"
	"getarcane.dev/arcane/v3/internal/project/children/trial"
	registryInternal "getarcane.dev/arcane/v3/internal/registry"
	"getarcane.dev/arcane/v3/internal/s3"
	"getarcane.dev/arcane/v3/internal/scheduler/flow"
	"getarcane.dev/arcane/v3/internal/scheduler/runs"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/timeouts"
	"getarcane.dev/types/v3"
)

type (
	Module struct {
		hosting   hosting.Service
		service   *ProjectService
		activity  *activity.ActivityService
		transfer  *transfer.Service
		backups   *projectbackup.Service
		bundles   *bundle.Service
		spaces    *hosting.Spaces
		placement *hosting.Placement
		trials    *trial.Service
	}

	ModuleParams struct {
		Service  *ProjectService
		Activity *activity.ActivityService
		Transfer TransferDependencies
		Backups  BackupDependencies
		// ApplyLimits sets a container's CPU and memory limits without a restart; spaces use it for their apps.
		ApplyLimits hosting.ApplyLimits
		// MeasureServer and WarnUser follow what the server and its apps use.
		MeasureServer hosting.MeasureServer
		WarnUser      hosting.WarnUser
	}

	BackupDependencies struct {
		Ctx            context.Context
		Scheduler      types.DynamicScheduler
		Admission      *runs.Admission
		Environments   *environment.EnvironmentService
		Engine         *backup.Engine
		Repository     *backup.VolumeRepository
		Policies       *backup.Policies
		Containers     *backup.Containers
		S3Destinations *s3.S3DestinationService
		KV             *kv.KVService
		LockVolumes    func(ctx context.Context, names []string) (func(), error)
	}
)

func New(p ModuleParams) *Module {
	base := localTransferEnvironment{
		projects: p.Service,
		deps:     p.Transfer,
	}
	runsArcane := func(ctx context.Context, projectID string) (bool, error) {
		proj, err := p.Service.GetProjectFromDatabaseByID(ctx, projectID)
		if err != nil {
			return false, err
		}
		return p.Service.runsArcane(ctx, proj), nil
	}
	pullImage := func(ctx context.Context, ref string, user types.Actor) error {
		return p.Service.imageService.Pull(ctx, image.PullRequest{Ref: ref, Progress: io.Discard, User: user})
	}
	latestDigest := func(ctx context.Context, ref string) (string, error) {
		return p.Service.containerRegistryService.ImageDigest(registryInternal.WithFreshImageDigests(ctx), ref)
	}
	backups := projectbackup.NewService(projectbackup.Dependencies{
		DB:             p.Service.db,
		Docker:         p.Service.dockerService,
		Engine:         p.Backups.Engine,
		Repository:     p.Backups.Repository,
		Policies:       p.Backups.Policies,
		S3Destinations: p.Backups.S3Destinations,
		Settings:       p.Service.settingsService,
		LockVolumes:    p.Backups.LockVolumes,
		Project:        p.Service.GetProjectDetails,
		StopProject:    p.Service.stopProject,
		Containers:     p.Backups.Containers,
		Volume:         base.Volume,
		BackupStore:    p.Backups.Repository.StorageVolume,
		LockProject:    p.Service.LockProject,
		FillDirectory:  p.Service.fillDirectory,
		SoleDirectory:  p.Service.soleDirectory,
		RunsArcane:     runsArcane,
		ProjectContainers: func(ctx context.Context, projectID string) ([]mobyContainer.Summary, error) {
			proj, err := p.Service.GetProjectFromDatabaseByID(ctx, projectID)
			if err != nil {
				return nil, err
			}
			containers, err := p.Service.details.ComposeContainers(ctx)
			return listing.IndexComposeContainers(containers).ProjectContainers(projectRecord(*proj)), err
		},
		GitOpsOwned: func(ctx context.Context, projectID string) (bool, error) {
			proj, err := p.Service.GetProjectFromDatabaseByID(ctx, projectID)
			if err != nil {
				return false, err
			}
			owned, err := p.Service.gitOpsOwnedWorkspacePaths(ctx, proj)
			return len(owned) > 0, err
		},
		Deploy: func(ctx context.Context, projectID string, user types.Actor, pinnedImages map[string]string) error {
			return p.Service.deployProject(ctx, projectID, user, nil, pinnedImages)
		},
		Recreate:     p.Service.recreateProject,
		PullImage:    pullImage,
		LatestDigest: latestDigest,
		NameImages: func(ctx context.Context, project types.Project, images map[string]string) error {
			changes := make(map[string]updatertypes.ServiceImageChange, len(images))
			for _, service := range project.Services {
				if ref := images[service.Name]; ref != "" {
					changes[service.Name] = updatertypes.ServiceImageChange{ExpectedRef: service.Image, TargetRef: ref}
				}
			}
			_, err := p.Service.saveProjectServiceImages(ctx, project.ID, changes)
			return err
		},
		RewriteComposeName: p.Service.rewriteComposeName,
		ProjectName: func(ctx context.Context, projectID string) (string, error) {
			proj, err := p.Service.GetProjectFromDatabaseByID(ctx, projectID)
			if err != nil {
				return "", err
			}
			return proj.Name, nil
		},
		// A copy on trial is itself made from a backup, and goes away: the schedules leave it out.
		ListProjects: func(ctx context.Context) ([]types.ProjectReference, error) {
			references, err := p.Service.ListProjectReferences(ctx)
			if err != nil {
				return nil, err
			}
			copies, err := p.Service.hostingSpaces.Copies(ctx)
			return slices.DeleteFunc(references, func(project types.ProjectReference) bool { return copies[project.ID] != "" }), err
		},
		SyncProjects: p.Service.SyncProjectsFromFileSystem,
		ProjectRoot:  p.Service.ProjectRootDirectory,
		Projects: func(ctx context.Context) ([]types.ProjectRecord, error) {
			all, err := p.Service.ListAllProjects(ctx)
			if err != nil {
				return nil, err
			}
			return projectRecords(all), nil
		},
		DeleteVolume: base.DeleteVolume,
		Activities:   p.Activity,
		Config:       p.Service.config,
		Environments: p.Backups.Environments,
		Ctx:          p.Backups.Ctx,
		Scheduler:    p.Backups.Scheduler,
		Admission:    p.Backups.Admission,
		KV:           p.Backups.KV,
	})
	p.Service.BeforeUpdate, p.Service.LeftVersions, p.Service.NoteVersions = backups.BeforeUpdate, backups.LeftVersions, backups.RememberVersions
	p.Service.Recovering = backups.Recovering
	p.Service.Deleted.Subscribe(func(projectID string) { backups.Forget(p.Backups.Ctx, projectID) })
	bundles := bundle.New(bundle.Dependencies{
		Backups:             backups,
		Docker:              p.Service.dockerService,
		Uploads:             p.Service.uploads,
		BackupStore:         p.Backups.Repository.StorageVolume,
		Project:             base.Project,
		Volume:              base.Volume,
		ComposeProjectInUse: base.ComposeProjectInUse,
		ExportProject:       p.Service.ExportProjectArchive,
		ImportProject: func(ctx context.Context, request types.ImportProjectArchive, user types.Actor) (string, error) {
			imported, err := p.Service.ImportProjectArchive(ctx, request, user)
			if err != nil {
				return "", err
			}
			return imported.ID, nil
		},
		LockProject:  p.Service.LockProject,
		StopProject:  p.Service.stopProject,
		StartProject: p.Service.startProject,
		DeployProject: func(ctx context.Context, projectID string, user types.Actor, pinnedImages map[string]string) error {
			return p.Service.deployProject(ctx, projectID, user, nil, pinnedImages)
		},
		RemoveProject:  p.Service.destroyProject,
		LockVolumes:    p.Backups.LockVolumes,
		ArchiveVolumes: p.Transfer.ArchiveVolumes,
		RestoreVolume:  p.Transfer.RestoreVolume,
		DeleteVolume:   base.DeleteVolume,
		CreateProject: func(ctx context.Context, project bundle.NewProject) (string, error) {
			proj, err := p.Service.importArchive(ctx, CreateProjectOptions{
				Restore:   project.Fill,
				Actor:     project.User,
				Name:      project.Name,
				ID:        project.ID,
				ExactName: true,
			})
			if err != nil {
				return "", err
			}
			return proj.ID, nil
		},
		Activities: p.Activity,
	})
	var trials *trial.Service
	placement := hosting.NewPlacement(p.Service.hostingSpaces, hosting.PlacementDependencies{
		Apply: p.ApplyLimits, Server: p.MeasureServer, Warn: p.WarnUser, Stop: p.Service.stopForGood,
		Keep: func(ctx context.Context, projectID string, user types.Actor) error {
			return trials.Keep(ctx, projectID, user)
		},
		Left: func(ctx context.Context) ([]string, error) { return trials.Left(ctx) },
	})
	trials = trial.NewService(trial.Dependencies{
		Docker:   p.Service.dockerService,
		Backups:  backups,
		Room:     placement,
		Marks:    p.Backups.KV,
		Projects: p.Service.ListProjectReferences,
		Folder: func(ctx context.Context, projectID string) (string, error) {
			project, err := p.Service.GetProjectFromDatabaseByID(ctx, projectID)
			if err != nil {
				return "", err
			}
			return project.Path, nil
		},
		Project:           base.Project,
		RunsArcane:        runsArcane,
		SoleDirectory:     p.Service.soleDirectory,
		Load:              p.Service.loadComposeAt,
		ProjectsDirectory: p.Service.GetProjectsDirectory,
		HostPath:          p.Service.hostPath,
		NameTaken: func(ctx context.Context, name string) (bool, error) {
			references, err := p.Service.ListProjectReferences(ctx)
			if err != nil || slices.ContainsFunc(references, func(project types.ProjectReference) bool {
				return projects.NormalizeProjectName(project.Name) == projects.NormalizeProjectName(name)
			}) {
				return true, err
			}
			return base.ComposeProjectInUse(ctx, projects.NormalizeProjectName(name))
		},
		Server:       p.MeasureServer,
		LatestDigest: latestDigest,
		PullImage:    pullImage,
		LockProject:  p.Service.LockProject,
		Copy: func(ctx context.Context, copied trial.Copy) (string, error) {
			return bundles.RestoreAsNew(ctx, bundle.RestoreAsNewOptions{
				User:           copied.User,
				ProjectID:      copied.ProjectID,
				BackupID:       copied.BackupID,
				Request:        types.RestoreProjectBackupAsNewRequest{Name: copied.Name},
				RestoreVolumes: true,
				RestoreFolders: true,
				Adapt:          copied.Adapt,
			})
		},
		Deploy: func(ctx context.Context, projectID string, user types.Actor) error {
			return p.Service.DeployProject(ctx, projectID, user, &types.ProjectDeployOptions{PullPolicy: composeTypes.PullPolicyMissing})
		},
		Remove: func(ctx context.Context, projectID string, user types.Actor) error {
			return p.Service.DestroyProject(ctx, projectID, types.ProjectDestroyOptions{RemoveFiles: true, RemoveVolumes: true}, user)
		},
	})
	return &Module{
		service:   p.Service,
		activity:  p.Activity,
		bundles:   bundles,
		spaces:    p.Service.hostingSpaces,
		placement: placement,
		trials:    trials,
		transfer: transfer.NewService(transfer.Dependencies{
			Environment: transfer.Environments{
				Local: localTransferEnvironment{
					projects: p.Service,
					deps:     p.Transfer,
					bundles:  bundles,
				},
				Transport: p.Transfer.Transport,
				Tunnels:   p.Transfer.Tunnels,
			}.Get,
			RetargetWebhooks: p.Transfer.RetargetWebhooks,
			CountWebhooks:    p.Transfer.CountWebhooks,
			VolumeSizes:      p.Transfer.VolumeSizes,
			BackupStore:      p.Backups.Repository.StorageVolume,
			Timeout: func() time.Duration {
				return timeouts.GetDuration(p.Service.settingsService.GetSettingsConfig().ProjectTransferTimeout.AsInt(), timeouts.DefaultProjectTransfer)
			},
			Activities: p.Activity,
			Backups:    p.Transfer.Backups,
		}),
		backups: backups,
	}
}

func (m *Module) Service() *ProjectService {
	if m == nil {
		return nil
	}
	return m.service
}

func (m *Module) RegisterWorkflows(engine *flow.Engine) error {
	if err := m.transfer.RegisterWorkflows(engine); err != nil {
		return err
	}
	return m.backups.RegisterWorkflows(engine)
}

// UsageAlerts returns what needs attention on the server now, the most pressing first.
func (m *Module) UsageAlerts(ctx context.Context) ([]types.UsageAlert, error) {
	usage, err := m.placement.Usage(ctx, "now")
	return usage.Alerts, err
}

// FollowUsage measures what the server and its apps use, and keeps the apps of the spaces to their parts.
func (m *Module) FollowUsage(ctx context.Context) error {
	return m.placement.Follow(ctx)
}

// EndTrials stops the apps of the temporary spaces whose time is over, and removes the copies that were never finished.
func (m *Module) EndTrials(ctx context.Context) error {
	return errors.Join(m.trials.RemoveInterrupted(ctx), m.placement.EndTrials(ctx))
}

func (m *Module) ReconcileInterruptedBackups(ctx context.Context, protectedIDs ...string) error {
	return m.backups.ReconcileInterruptedBackups(ctx, protectedIDs...)
}

func (m *Module) RegisterBackupJobsOnStartup(ctx context.Context) {
	m.backups.RegisterJobsOnStartup(ctx)
}

func (m *Module) DiscoverBackupsAfterRestore(ctx context.Context) error {
	return m.backups.DiscoverAfterRestore(ctx)
}

func (m *Module) PruneUnmanagedBackups(ctx context.Context) error {
	return m.backups.PruneUnmanagedBackups(ctx)
}

func (m *Module) RegisterRoutes(api huma.API, appCtx handlerutil.ActivityAppContext) {
	if m == nil {
		RegisterProjects(api, &ProjectHandler{appCtx: appCtx.Context()})
		hosting.RegisterRoutes(api, hosting.NewHandler(nil, nil))
		transfer.RegisterRoutes(api, transfer.NewHandler(nil))
		projectbackup.RegisterRoutes(api, projectbackup.NewHandler(nil, appCtx.Context()))
		trial.RegisterRoutes(api, trial.NewHandler(nil, nil, appCtx.Context()))
		return
	}
	RegisterProjects(api, &ProjectHandler{
		projectService:  m.service,
		activityService: m.activity,
		appCtx:          appCtx.Context(),
		bundles:         m.bundles,
		hosting:         &m.hosting,
	})
	hosting.RegisterRoutes(api, hosting.NewHandler(m.spaces, m.placement))
	transfer.RegisterRoutes(api, transfer.NewHandler(m.transfer))
	projectbackup.RegisterRoutes(api, projectbackup.NewHandler(m.backups, appCtx.Context()))
	trial.RegisterRoutes(api, trial.NewHandler(m.trials, m.activity, appCtx.Context()))
}

func RegisterProjects(api huma.API, h *ProjectHandler) {
	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "prepare-hosting-application",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/prepare",
		Summary:     "Record a durable resource application preparation",
		Description: "Requires environment-wide projects:update, projects:read, containers:read and environment-settings:read. " +
			"Revalidates the project and records immutable references under a client operation UUID. " +
			"Holds the existing reservation until cancellation without writing Compose, changing Docker or attaching the project. " +
			"An identical request returns the recorded operation, including after cancellation; it does not refresh its observation or apply limits.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.PrepareHostingApplication)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-hosting-applications",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/operations",
		Summary:     "List prepared and cancelled operations for a hosting space",
		Description: "Requires environment-wide projects:read, containers:read and environment-settings:read. " +
			"Use this paginated history to find an operation after losing its client UUID. Reads at most 100 records per page without contacting Docker.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.ListHostingApplications)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-hosting-application",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/operations/{operationId}",
		Summary:     "Read a recorded hosting preparation",
		Description: "Requires environment-wide projects:read, containers:read and environment-settings:read. " +
			"Returns the durable snapshot without contacting Docker. Cancelled history remains readable after deleting the space or project.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetHostingApplication)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "check-hosting-application",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/operations/{operationId}/check",
		Summary:     "Compare a prepared hosting operation with a fresh observation",
		Description: "Requires environment-wide projects:read, containers:read and environment-settings:read. " +
			"Rechecks the reservation, project, source and exact container. Drift or cancellation returns a conflict. " +
			"Does not update the journal, write files, change Docker or authorize applying limits.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.CheckHostingApplication)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "cancel-hosting-application",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/operations/{operationId}/cancel",
		Summary:     "Cancel a prepared hosting operation and retain its reservation",
		Description: "Requires environment-wide projects:update, projects:read, containers:read and environment-settings:read. " +
			"Uses the journal revision and can be retried with the same request after an interrupted response. " +
			"Requires no engine observation. Retains the reservation and history; the space can then be changed or released explicitly.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.CancelHostingApplication)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "plan-hosting-application",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/spaces/{spaceId}/application/plan",
		Summary:     "Review a resource application plan for an existing single-service project",
		Description: "Requires environment-wide projects:read, containers:read and environment-settings:read. " +
			"Reads a reserved empty space, one literal Compose source and its single existing container. " +
			"Returns an expiring proposal without writing files, changing Docker, attaching a project or changing the reservation. " +
			"No application endpoint or physical resource enforcement is provided by this plan.",
		Tags:     []string{"Hosting Spaces"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.PlanHostingApplication)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "prepare-hosting-project",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/hosting/preview",
		Summary:     "Prepare a local hosting project",
		Description: "Generate Compose configuration with CPU and memory limits without creating or deploying a project. Storage budgets are indicative and remote access is not configured.",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsCreate, h.PrepareHostingProject)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-workspace",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/workspace",
		Summary:     "Get project workspace",
		Tags:        []string{"Project Workspace"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.GetProjectWorkspace)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-workspace-file",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/workspace/file",
		Summary:     "Get project workspace file",
		Tags:        []string{"Project Workspace"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.GetProjectWorkspaceFile)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "download-project-workspace-file",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/workspace/file/download",
		Summary:     "Download project workspace file",
		Tags:        []string{"Project Workspace"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.DownloadProjectWorkspaceFile)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-project-workspace",
		Method:      http.MethodPatch,
		Path:        "/agents/{id}/projects/{projectId}/workspace",
		Summary:     "Update project workspace",
		Tags:        []string{"Project Workspace"},
		Security:    handlerutil.DefaultOperationSecurity(),
		RequestBody: handlerutil.WorkspaceMultipartRequestBody("JSON encoded project workspace manifest"),
	}, authz.PermProjectsUpdate, h.UpdateProjectWorkspace)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects",
		Summary:     "List projects",
		Description: "Get a paginated list of Docker Compose projects",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaEnvironmentAggregate: true},
	}, authz.PermProjectsList, h.ListProjects)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-status-counts",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/counts",
		Summary:     "Get project status counts",
		Description: "Get counts of running, stopped, and total projects",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaEnvironmentAggregate: true},
	}, authz.PermProjectsList, h.GetProjectStatusCounts)

	middleware.RegisterWithActionPermissions(api, huma.Operation{
		OperationID: "list-project-directories",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/directories",
		Summary:     "List projects directories",
		Description: "Get the configured projects directories and whether each one is available",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, "view", map[string]string{
		"projects": authz.PermProjectsRead,
		"settings": authz.PermEnvironmentSettingsRead,
	}, h.ListProjectsDirectories)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-project-tags",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/tags",
		Summary:     "List project tags",
		Description: "Get sorted, distinct project tag names",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaEnvironmentAggregate: true},
	}, authz.PermProjectsList, h.ListProjectTags)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "preview-app-change",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/app",
		Summary:     "Review the services and storage affected by an app change",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsRead, h.PreviewAppChange)

	middleware.RegisterWithPermission(api, middleware.RequireGlobalAdmin(api, huma.Operation{
		OperationID: "change-installed-app",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/app",
		Summary:     "Uninstall an app or restore a saved installation",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}), authz.PermProjectsDelete, h.ChangeInstalledApp)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "list-project-references",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/references",
		Summary:     "List project references",
		Description: "Get the ID and name of every project, including archived projects, without runtime state",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPhone: true},
	}, authz.PermProjectsList, h.ListProjectReferences)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-project-tag",
		Method:      http.MethodPatch,
		Path:        "/agents/{id}/projects/{projectId}/tags",
		Summary:     "Update a project tag",
		Description: "Attach or detach a UI-managed project tag",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.UpdateProjectTag)

	middleware.RegisterWithActionPermissions(api, huma.Operation{
		OperationID: "deploy-project",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/deploy",
		Summary:     "Deploy, redeploy, or pull a project",
		Description: "Stream a Docker Compose deploy action: up (docker compose up), redeploy (pull + down + up), or pull (pull all project images). " +
			"The optional deploy options body applies to up and redeploy; pull ignores it.",
		Tags:     []string{"Projects"},
		Security: handlerutil.DefaultOperationSecurity(),
	}, "action", map[string]string{
		"up":       authz.PermProjectsDeploy,
		"redeploy": authz.PermProjectsDeploy,
		"pull":     authz.PermProjectsDeploy,
	}, h.DeployProject)

	middleware.RegisterWithActionPermissions(api, huma.Operation{
		OperationID: "project-action",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}",
		Summary:     "Run project action",
		Description: "Bring down, restart, archive, unarchive, or update services of a Docker Compose project. Restart and updateservices accept an optional services list (empty targets all services).",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, "action", map[string]string{
		"down":           authz.PermProjectsDown,
		"restart":        authz.PermProjectsRestart,
		"archive":        authz.PermProjectsArchive,
		"unarchive":      authz.PermProjectsArchive,
		"updateservices": authz.PermProjectsUpdate,
	}, h.RunProjectAction)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "create-project",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects",
		Summary:     "Create a project",
		Description: "Create a new Docker Compose project",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		RequestBody: &huma.RequestBody{
			Content: map[string]*huma.MediaType{
				"multipart/form-data": {
					Schema: &huma.Schema{
						Type: "object",
						Properties: map[string]*huma.Schema{
							"project":  {Type: "string", Description: "JSON encoded project configuration"},
							"manifest": {Type: "string", Description: "JSON encoded initial project workspace manifest"},
							"files":    {Type: "array", Items: &huma.Schema{Type: "string", Format: "binary"}},
						},
						Required: []string{"project", "manifest"},
					},
				},
			},
		},
	}, authz.PermProjectsCreate, h.CreateProject)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "import-project-archive",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/import",
		Summary:     "Import project archive",
		Description: "Create a project from a complete project-archive upload session holding a project archive or a project bundle. " +
			"A bundle's volumes are restored too, which requires volumes:create and volumes:upload; start deploys the project and requires projects:deploy.",
		Tags:     []string{"Projects"},
		Security: handlerutil.DefaultOperationSecurity(),
		Metadata: map[string]any{authz.MetaPermissionConditions: authz.ProjectImportConditions},
	}, authz.PermProjectsCreate, h.ImportProjectArchive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "restore-project-backup-as-new",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/backups/{backupId}/restore-as-new",
		Summary:     "Restore project backup as a new project",
		Description: "Create a project from the backup's files and the data of the selected volumes, restored into new volumes; the backed up project is left as it is. " +
			"Requires projects:read, and volumes:create when volumes are restored; start deploys the project and requires projects:deploy. " +
			"With projects:restore, the folders outside the project's own one come back too, where they are missing or empty on this server.",
		Tags:     []string{"Project Backup"},
		Security: handlerutil.DefaultOperationSecurity(),
		Metadata: map[string]any{authz.MetaPermissionConditions: authz.ProjectImportConditions},
	}, authz.PermProjectsCreate, h.RestoreProjectBackupAsNew)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-export-options",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/export",
		Summary:     "Get project export options",
		Description: "List the project's volumes, which of them an export includes by default, and whether the project is running",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsExport, h.GetProjectExportOptions)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-backup-options",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/backup-options",
		Summary:     "Get project backup options",
		Description: "List the project's volumes, which of them a backup includes by default, and whether the project is running",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsBackup, h.GetProjectExportOptions)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "export-project-archive",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/export",
		Summary:     "Export project archive",
		Description: "Package the project's directory as a tar.gz into a complete project-archive upload session. " +
			"With volumes the session holds a project bundle with their data, which requires volumes:backup; stopProject also requires projects:down and projects:deploy. " +
			"The files hold the passwords, so it also requires projects:update.",
		Tags:     []string{"Projects"},
		Security: handlerutil.DefaultOperationSecurity(),
		Metadata: map[string]any{authz.MetaPermissionConditions: authz.ProjectExportConditions},
	}, authz.PermProjectsExport, h.ExportProjectArchive)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}",
		Summary:     "Get a project",
		Description: "Get a Docker Compose project by ID",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetProject)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-compose",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/compose",
		Summary:     "Get project compose details",
		Description: "Get compose content, includes, and service configs for a project",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetProjectCompose)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-runtime",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/runtime",
		Summary:     "Get project runtime",
		Description: "Get runtime service state for a project",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetProjectRuntime)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "get-project-updates",
		Method:      http.MethodGet,
		Path:        "/agents/{id}/projects/{projectId}/updates",
		Summary:     "Get project updates",
		Description: "Get image update summary for a project",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsRead, h.GetProjectUpdates)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "destroy-project",
		Method:      http.MethodDelete,
		Path:        "/agents/{id}/projects/{projectId}",
		Summary:     "Destroy a project",
		Description: "Destroy a Docker Compose project and optionally remove files/volumes",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsDelete, h.DestroyProject)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "update-project",
		Method:      http.MethodPatch,
		Path:        "/agents/{id}/projects/{projectId}",
		Summary:     "Update a project",
		Description: "Update a Docker Compose project configuration",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsUpdate, h.UpdateProject)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "run-project-job",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/jobs/{jobName}/run",
		Summary:     "Run a project job",
		Description: "Stream a manual run of a Compose job (docker compose run <job>). Requires an engine with the jobs extension enabled.",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
	}, authz.PermProjectsJobsRun, h.RunProjectJob)

	middleware.RegisterWithPermission(api, huma.Operation{
		OperationID: "build-project-images",
		Method:      http.MethodPost,
		Path:        "/agents/{id}/projects/{projectId}/build",
		Summary:     "Build project images",
		Description: "Build Docker Compose services with build directives using BuildKit",
		Tags:        []string{"Projects"},
		Security:    handlerutil.DefaultOperationSecurity(),
		Metadata:    map[string]any{authz.MetaPermissionConditions: authz.BuildPushConditions},
	}, authz.PermProjectsDeploy, h.BuildProjectImages)
}
