package backup

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/builtin/workflow"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"
	"gorm.io/gorm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/acfs"
	"kit.getarcane.app/concurrency"
	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/environment"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/internal/project/children/backup/children/policies"
	"getarcane.dev/arcane/v3/internal/s3"
	"getarcane.dev/arcane/v3/internal/scheduler/flow"
	"getarcane.dev/arcane/v3/internal/scheduler/jobcontext"
	"getarcane.dev/arcane/v3/internal/scheduler/runs"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/activity"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/mcserver"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/arcane/v3/pkg/projects"
	s3util "getarcane.dev/arcane/v3/pkg/s3"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

type (
	Dependencies struct {
		DB             *database.DB
		Docker         *dockerInternal.DockerClientService
		Engine         *backup.Engine
		Repository     *backup.VolumeRepository
		Policies       *backup.Policies
		S3Destinations *s3.S3DestinationService
		Settings       *settings.SettingsService
		LockVolumes    func(ctx context.Context, names []string) (func(), error)
		Project        func(ctx context.Context, projectID string, opts types.ProjectDetailsOptions) (types.Project, error)
		StopProject    func(ctx context.Context, projectID string, services []string, user types.Actor) error
		Containers     *backup.Containers
		Volume         func(ctx context.Context, name string) (types.Volume, bool, error)
		BackupStore    func(ctx context.Context) string
		LockProject    func(ctx context.Context, op, projectID string) (func(), error)
		// FillDirectory gives a project without a folder the one that fill writes, in one move. The project is locked already.
		FillDirectory     func(ctx context.Context, projectID string, fill func(ctx context.Context, projectPath string) error) error
		SoleDirectory     func(ctx context.Context, project types.Project) error
		RunsArcane        func(ctx context.Context, projectID string) (bool, error)
		ProjectContainers func(ctx context.Context, projectID string) ([]mobyContainer.Summary, error)
		GitOpsOwned       func(ctx context.Context, projectID string) (bool, error)
		// Deploy starts a project. A service that asks for a download gets the image pinned for it, by the name it knows it by.
		Deploy func(ctx context.Context, projectID string, user types.Actor, pinnedImages map[string]string) error
		// Recreate gives a stopped project containers made from the images its files name now.
		Recreate  func(ctx context.Context, projectID string) error
		PullImage func(ctx context.Context, ref string, user types.Actor) error
		// LatestDigest asks the registry which image a name leads to.
		LatestDigest func(ctx context.Context, ref string) (string, error)
		// NameImages writes in the files of a project the image that each given service is to run.
		NameImages         func(ctx context.Context, project types.Project, images map[string]string) error
		RewriteComposeName func(ctx context.Context, projectID, name string) error
		ProjectName        func(ctx context.Context, projectID string) (string, error)
		ListProjects       func(ctx context.Context) ([]types.ProjectReference, error)
		SyncProjects       func(ctx context.Context) error
		ProjectRoot        func(ctx context.Context, projectPath string) (string, error)
		Projects           func(ctx context.Context) ([]types.ProjectRecord, error)
		DeleteVolume       func(ctx context.Context, name string, user types.Actor) error
		Activities         activity.MessageAppender
		Config             *config.Config
		Environments       *environment.EnvironmentService
		Ctx                context.Context
		Scheduler          types.DynamicScheduler
		Admission          *runs.Admission
		KV                 *kv.KVService
	}

	Service struct {
		deps      Dependencies
		policies  *policies.Service
		flow      *flow.Engine
		workflow  *flow.Workflow
		restores  *flow.Workflow
		watch     backup.RunWatch
		discovery sync.Mutex
	}

	ListOptions struct {
		Page pagination.Params
		// Quick does not ask S3 whether it still holds each backup.
		Quick bool
	}

	StartOptions struct {
		User          types.Actor
		EnvironmentID string
		ProjectID     string
		Request       types.CreateProjectBackupRequest
	}

	plan struct {
		User            types.Actor           `json:"user"`
		BackupID        string                `json:"backupId"`
		ProjectID       string                `json:"projectId"`
		S3DestinationID string                `json:"s3DestinationId,omitempty"`
		Volumes         []types.ProjectVolume `json:"volumes"`

		settled `json:"-"`

		LocalEnabled   bool `json:"localEnabled"`
		S3Enabled      bool `json:"s3Enabled"`
		StopContainers bool `json:"stopContainers"`
		Files          bool `json:"files"`
		// Requested tells that the volumes were picked one by one, so all of them are copied.
		Requested bool `json:"requested,omitempty"`
		// AllowMissing goes on without the data that is gone since the latest backup.
		AllowMissing bool `json:"allowMissing,omitempty"`
	}

	// settled is what a look at the server decides right before the copy.
	settled struct {
		// Keep are the folders a restore is about to write, and whether it writes them on their own.
		Keep     map[string]bool
		Choices  types.ProjectBackupChoices
		Root     string
		Folders  []types.ProjectFolder
		Captured []types.ProjectBackupVolume
		Size     int64
		// Needed is about what the copy adds to the backups of this server.
		Needed  int64
		Safety  bool
		Settled bool
	}

	runInput struct {
		Requester types.BackupRequester `json:"requester"`
		Plan      plan                  `json:"plan"`
		// System is set when no one asked for the backup: it comes before an update.
		System bool `json:"system,omitempty"`
	}

	// seriesRun is what a backup that nobody asked for belongs to.
	seriesRun struct {
		trigger, policyID string
	}

	admittedRun struct {
		leases   []*runs.Lease
		policyID string
		project  types.Project
		plan     plan
	}

	checkpoint struct {
		Stopped []mobyContainer.Summary `json:"stopped,omitempty"`
		// Paused are the Minecraft servers that keep their world in memory until the copy is done.
		Paused []mcserver.Server `json:"paused,omitempty"`
		Plan   plan              `json:",inline"`
	}

	StartRestoreOptions struct {
		User          types.Actor
		EnvironmentID string
		ProjectID     string
		BackupID      string
		Request       types.RestoreProjectBackupRequest
	}

	restorePlan struct {
		ID          string                             `json:"id"`
		BackupID    string                             `json:"backupId"`
		ProjectID   string                             `json:"projectId"`
		ProjectPath string                             `json:"projectPath,omitempty"`
		ComposeName string                             `json:"composeName"`
		Volumes     []types.ProjectBackupRestoreVolume `json:"volumes"`
		FolderKeys  []string                           `json:"folderKeys,omitempty"`
		// Folders are the ones to write, Untouched the ones to leave alone, and Current what the safety backup makes of
		// them. All are settled once the project is locked.
		Folders   []types.ProjectFolder `json:"folders,omitempty"`
		Untouched []string              `json:"untouched,omitempty"`
		Current   []types.ProjectFolder `json:"current,omitempty"`
		Root      string                `json:"root,omitempty"`

		// Versions are settled once the project is locked too, when WithVersions asks for the former ones.
		Versions versionPlan `json:"versions"`

		backup.RestoreState `json:",inline"`

		// Needed is about what the safety backup adds to the others.
		Needed       int64 `json:"needed,omitempty"`
		Files        bool  `json:"files"`
		WithVersions bool  `json:"withVersions,omitempty"`
		// Lost tells that the project folder was gone, and Returned that its data is back since.
		Lost     bool `json:"lost,omitempty"`
		Returned bool `json:"returned,omitempty"`
	}

	restoreRun struct {
		Requester types.BackupRequester `json:"requester"`
		User      types.Actor           `json:"user"`
		Plan      restorePlan           `json:"plan"`
	}

	snapshotSource struct {
		password   string
		id         string
		repository backup.Repository
	}

	DiscoverOptions struct {
		S3DestinationIDs []string
		Local            bool
	}

	foundSnapshot struct {
		source          snapshotSource
		s3DestinationID string
		instanceID      string
		snapshot        backup.DiscoveredSnapshot
	}
)

const (
	admissionScope   = "project-backup"
	manifestName     = "arcane-project.json"
	envName          = "project.env"
	backupsTable     = "project_backups"
	stagingPrefix    = "arcane-project-backup-"
	projectTagPrefix = "arcane-project:"
	triggerTagPrefix = "arcane-trigger:"
	policyTagPrefix  = "arcane-policy:"
	volumesOnlyTag   = "arcane-volumes-only"
	interruptedError = "Backup interrupted by Arcane restart"
	// failureAge is how long a scheduled backup that failed without a copy stays in the history.
	failureAge = 30 * 24 * time.Hour
)

var (
	errAlreadyRunning = common.Classify(common.ErrConflict, &types.FieldError{
		Field: "busy", Err: errors.New("a backup or restore of this project is already running"),
	})
	errBackupInterrupted  error = &codedError{code: types.ProjectBackupErrorInterrupted, error: errors.New("the backup was interrupted by a restart")}
	errRestoreInterrupted error = &codedError{code: types.ProjectBackupErrorInterrupted, error: errors.New("the restore was interrupted by a restart before it changed the project; nothing was restored")}
	projectDetails              = types.ProjectDetailsOptions{
		IncludeServiceConfigs: true,
		IncludeIncludeFiles:   true,
	}
)

func NewService(deps Dependencies) *Service {
	s := new(Service)
	*s = Service{
		deps: deps,
		policies: policies.NewService(policies.Dependencies{
			Engine:         deps.Engine,
			Policies:       deps.Policies,
			S3Destinations: deps.S3Destinations,
			Settings:       deps.Settings,
			Config:         deps.Config,
			Environments:   deps.Environments,
			ProjectName:    deps.ProjectName,
			ListProjects:   deps.ListProjects,
			ProjectVolumes: s.projectVolumes,
			Authorize:      s.authorize,
			LatestRun:      s.latestRun,
			Resume:         s.resumeScheduled,
			BackUp:         s.backUpScheduled,
			Expire:         s.expire,
			Ctx:            deps.Ctx,
			Scheduler:      deps.Scheduler,
			Admission:      deps.Admission,
		}),
	}
	return s
}

func (s *Service) RegisterWorkflows(engine *flow.Engine) error {
	var err error
	s.flow = engine
	s.workflow, err = engine.Define(flow.Definition{
		Name:        "project-backup",
		Version:     1,
		Fingerprint: "0cad4244ee32070c434e67d79eb193796c68f733291ac7e89a10165ed091b758",
		Concurrency: 4,
		Timeout:     24 * time.Hour,
		Activity:    activity.StartRequest{Type: types.ActivityTypeResourceAction},
		Labels:      map[string]string{"backup": "Creating backup"},
		Steps:       []workflow.StepSpec{workflow.Step("backup", engine.Handler(s.run), workflow.WithMaxAttempts(1))},
	})
	if err != nil {
		return err
	}
	s.watch = backup.RunWatch{Flow: engine, Workflow: s.workflow, Fail: func(ctx context.Context, backupID, message string) error {
		return s.fail(ctx, backupID, message, nil)
	}}
	s.restores, err = engine.Define(flow.Definition{
		Name:        "project-restore",
		Version:     1,
		Fingerprint: "34a558e74ada5f164a05b1b41ea0e7b81f7fe1634d9afc9b11a0819d3ade60b3",
		Concurrency: 4,
		Timeout:     24 * time.Hour,
		Activity:    activity.StartRequest{Type: types.ActivityTypeResourceAction},
		Labels:      map[string]string{"restore": "Restoring backup"},
		Steps:       []workflow.StepSpec{workflow.Step("restore", engine.Handler(s.runRestore), workflow.WithMaxAttempts(1))},
	})
	if err != nil {
		return err
	}
	return s.policies.RegisterWorkflows(engine)
}

func (s *Service) StartBackup(ctx context.Context, opts StartOptions) (types.ProjectBackup, error) {
	requester := backup.NewResourceRequester(ctx, opts.User, opts.EnvironmentID, authz.PermProjectsBackup, authz.ResourceTypeProject, opts.ProjectID)
	project, err := s.deps.Project(ctx, opts.ProjectID, projectDetails)
	if err != nil {
		return types.ProjectBackup{}, err
	}
	p, err := s.resolvePlan(ctx, project, opts.Request, opts.User, false)
	if err != nil {
		return types.ProjectBackup{}, err
	}
	if p.StopContainers {
		active, _, activeErr := s.containerUse(ctx, project.ComposeName)
		if activeErr != nil {
			return types.ProjectBackup{}, activeErr
		}
		if len(active) > 0 {
			if permErr := common.Classify(common.ErrForbidden, middleware.RequireResourcePermissions(
				ctx, opts.EnvironmentID, authz.ResourceTypeProject, opts.ProjectID, policies.StopPermissions,
			)); permErr != nil {
				return types.ProjectBackup{}, permErr
			}
		}
	}
	if authorizeErr := s.deps.Engine.Authorize(ctx, requester); authorizeErr != nil {
		return types.ProjectBackup{}, authorizeErr
	}
	keys := admissions(p.ProjectID, p.volumeNames())
	leases, err := s.admit(ctx, keys, "")
	if err != nil {
		return types.ProjectBackup{}, err
	}
	entry, activityID, err := s.launch(ctx, admittedRun{leases: leases, policyID: "", project: project, plan: p}, types.VolumeBackupTriggerManual, opts.User, runInput{
		Requester: requester, Plan: p, System: false,
	})
	if err != nil {
		return types.ProjectBackup{}, err
	}
	return entry.DTO(DTOOptions{ActivityID: &activityID}), nil
}

// launch runs an admitted backup on its own, and returns the activity that tells how it goes.
func (s *Service) launch(ctx context.Context, admitted admittedRun, trigger string, user types.Actor, input runInput) (*ProjectBackup, string, error) {
	project := admitted.project
	entry := started(project, admitted.plan, trigger, admitted.policyID)
	if createErr := s.deps.DB.WithContext(ctx).Create(entry).Error; createErr != nil {
		release(ctx, admitted.leases)
		return nil, "", fmt.Errorf("failed to save project backup: %w", createErr)
	}
	releaseHeld := s.hold(admissions(project.ID, admitted.plan.volumeNames()), entry.ID, admitted.leases)
	activityID, err := s.flow.Submit(ctx, s.workflow, input, activity.StartRequest{
		EnvironmentID: cmp.Or(input.Requester.EnvironmentID, types.LocalDockerEnvironmentID),
		ResourceType:  new("project"), ResourceID: new(project.ID), ResourceName: new(project.Name), StartedBy: &user,
		Step: "Creating backup", LatestMessage: kit.Ternary(input.System, "Backing up the project before its update", "Creating project backup"),
		Metadata: database.JSON{"action": "create_project_backup", "backupId": entry.ID, "destination": entry.Destination, "s3DestinationId": entry.S3DestinationID},
	}, backup.AcceptedTarget(entry.ID))
	if err != nil {
		releaseHeld(ctx)
		return nil, "", errors.Join(err, s.fail(context.WithoutCancel(ctx), entry.ID, err.Error(), nil))
	}
	go func() {
		background := context.WithoutCancel(ctx)
		s.watch.Watch(background, entry.ID, activityID)
		releaseHeld(background)
	}()
	return entry, activityID, nil
}

// started is the record of a backup that begins.
func started(project types.Project, p plan, trigger, policyID string) *ProjectBackup {
	return &ProjectBackup{ //exhaustruct:enforce
		BaseModel:         database.BaseModel{ID: p.BackupID, CreatedAt: time.Now(), UpdatedAt: nil},
		CompletedAt:       nil,
		ProjectID:         project.ID,
		ProjectName:       project.Name,
		ComposeName:       project.ComposeName,
		Status:            types.VolumeBackupStatusRunning,
		Trigger:           trigger,
		Destination:       backup.Destination(backup.DestinationOptions{Local: p.LocalEnabled, Remote: p.S3Enabled}),
		LocalSnapshotID:   "",
		RemoteSnapshotID:  "",
		S3DestinationID:   p.S3DestinationID,
		PolicyID:          policyID,
		Error:             "",
		ErrorCode:         "",
		ErrorAbout:        "",
		Unread:            "",
		Volumes:           backupVolumes(p.Volumes),
		Folders:           nil,
		Images:            nil,
		Size:              0,
		StoppedContainers: false,
		Files:             p.Files,
		RemoteInstanceID:  "",
	}
}

func (s *Service) resolvePlan(ctx context.Context, project types.Project, request types.CreateProjectBackupRequest, user types.Actor, scheduled bool) (plan, error) {
	selected, s3DestinationID, err := backup.ResolveDestination(ctx, backup.DestinationRequest{
		Class:           common.ErrBadRequest,
		S3Destinations:  s.deps.S3Destinations,
		Domain:          "project",
		Destination:     string(request.Destination),
		S3DestinationID: request.S3DestinationID,
		Default:         backup.DestinationOptions{Local: true, Remote: false},
	})
	if err != nil {
		return plan{}, err
	}
	if project.ComposeName == "" {
		return plan{}, &codedError{code: types.ProjectBackupErrorCompose, error: common.Classify(common.ErrValidation, fmt.Errorf(
			"the compose files of project %s cannot be loaded; fix them before backing it up", project.Name,
		))}
	}
	planned, err := s.inspectVolumes(ctx, project, request.Volumes, scheduled)
	if err != nil {
		return plan{}, err
	}
	var beforeCopy settled
	return plan{ //exhaustruct:enforce
		User:            user,
		BackupID:        uuid.New().String(),
		ProjectID:       project.ID,
		S3DestinationID: s3DestinationID,
		Volumes:         planned,
		LocalEnabled:    selected.Local,
		S3Enabled:       selected.Remote,
		StopContainers:  *cmp.Or(request.StopContainers, new(true)),
		Files:           true,
		Requested:       request.Volumes != nil,
		AllowMissing:    request.AllowMissing,
		settled:         beforeCopy,
	}, nil
}

func (s *Service) inspectVolumes(ctx context.Context, project types.Project, requested []string, scheduled bool) ([]types.ProjectVolume, error) {
	resolved, dockerVolumes, err := projects.ResolveProjectVolumes(ctx, projects.ResolveProjectVolumesOptions{
		Project:     project,
		Inspect:     s.deps.Volume,
		BackupStore: s.deps.BackupStore(ctx),
	})
	if err != nil {
		return nil, err
	}
	inspected := make([]types.ProjectVolume, 0, len(resolved))
	for _, volume := range resolved {
		wanted := requested == nil || slices.Contains(requested, volume.Key)
		switch {
		case wanted && requested != nil && volume.BackupStore:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("volume %s holds Arcane's backups, so it cannot be backed up", volume.Key))
		case wanted && requested != nil && volume.Missing:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("volume %s has not been created yet, so it holds no data to back up", volume.Key))
		case wanted && requested != nil && !volume.Included:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("volume %s keeps its data outside Docker (%s), so it cannot be backed up", volume.Key, volume.Kind))
		}
		inspected = append(inspected, types.ProjectVolume{ //exhaustruct:enforce
			Labels:       volume.Labels,
			DockerLabels: kit.Ternary(volume.Kind == types.ProjectVolumeExternal && volume.Included, dockerVolumes[volume.Name].Labels, nil),
			Key:          volume.Key,
			Name:         volume.Name,
			Kind:         volume.Kind,
			Driver:       volume.Driver,
			Archive:      volume.Archive,
			Included:     volume.Included && wanted,
			Missing:      volume.Missing,
			InUse:        volume.InUse,
			BackupStore:  volume.BackupStore,
		})
	}
	for _, key := range requested {
		switch {
		case slices.ContainsFunc(inspected, func(volume types.ProjectVolume) bool { return volume.Key == key }):
		case scheduled:
			slog.WarnContext(ctx, "Scheduled project backup skipped a removed volume", "projectId", project.ID, "volume", key)
		default:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("project %s has no volume %s", project.Name, key))
		}
	}
	return inspected, nil
}

func (s *Service) admit(ctx context.Context, keys []types.SchedulerAdmissionKey, run string) ([]*runs.Lease, error) {
	leases := make([]*runs.Lease, 0, len(keys))
	for _, key := range keys {
		lease, admitted, err := s.deps.Engine.AcquireRun(ctx, key.Scope, key.ID, run)
		switch {
		case err == nil && !admitted && key.Scope == admissionScope:
			err = errAlreadyRunning
		case err == nil && !admitted:
			err = common.Classify(common.ErrConflict, &types.FieldError{ //exhaustruct:enforce
				Field: "busy", Value: key.ID, Err: fmt.Errorf("a backup or restore of volume %s is already running", key.ID),
			})
		}
		if err != nil {
			release(ctx, leases)
			return nil, err
		}
		leases = append(leases, lease)
	}
	return leases, nil
}

func (s *Service) hold(keys []types.SchedulerAdmissionKey, run string, leases []*runs.Lease) func(context.Context) {
	releases := make([]func(context.Context), 0, len(leases))
	for index, key := range keys {
		releases = append(releases, s.deps.Engine.Hold(key.Scope, key.ID, run, leases[index]))
	}
	return func(ctx context.Context) {
		for _, releaseLease := range releases {
			releaseLease(ctx)
		}
	}
}

func (s *Service) run(ctx context.Context, t flow.Task) (_ any, err error) {
	var input runInput
	if decodeErr := t.Payload(&input); decodeErr != nil {
		return nil, decodeErr
	}
	defer func() {
		err = backup.SettleFailure(ctx, err, func(ctx context.Context, message string) error {
			return s.fail(ctx, input.Plan.BackupID, message, err)
		})
	}()
	succeeded := types.SchedulerOutcome{Status: types.RunStatusSucceeded, Message: "Project backup created successfully"}
	requester := kit.Ternary(input.System, nil, &input.Requester)
	previous, _ := jobcontext.Run(ctx)
	index := slices.IndexFunc(previous.Outcome.Targets, func(target types.TargetOutcome) bool {
		return target.ID == input.Plan.ProjectID && len(target.RecoveryData) > 0
	})
	if index >= 0 {
		var recorded checkpoint
		if decodeErr := json.Unmarshal(previous.Outcome.Targets[index].RecoveryData, &recorded); decodeErr != nil {
			return nil, decodeErr
		}
		if resumeErr := s.resume(ctx, previous, requester, recorded); resumeErr != nil {
			return nil, resumeErr
		}
		return succeeded, nil
	}
	leases, err := s.admit(ctx, admissions(input.Plan.ProjectID, input.Plan.volumeNames()), input.Plan.BackupID)
	if err != nil {
		return nil, err
	}
	defer release(context.WithoutCancel(ctx), leases)
	if requester != nil {
		if authorizeErr := s.deps.Engine.Authorize(ctx, *requester); authorizeErr != nil {
			return nil, authorizeErr
		}
	}
	if recordErr := s.record(ctx, input.Plan.ProjectID, checkpoint{Plan: input.Plan}); recordErr != nil {
		return nil, recordErr
	}
	entry, err := s.load(ctx, input.Plan.BackupID)
	if err != nil {
		return nil, err
	}
	copied, executeErr := s.execute(ctx, entry, input.Plan, requester)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if completeErr := s.complete(ctx, entry, executeErr, copied); completeErr != nil {
		return nil, completeErr
	}
	return succeeded, nil
}

func (s *Service) resume(ctx context.Context, previous types.SchedulerRun, requester *types.BackupRequester, recorded checkpoint) error {
	leases, err := s.admit(ctx, admissions(recorded.Plan.ProjectID, recorded.Plan.volumeNames()), "")
	if err != nil {
		return fmt.Errorf("%w: %w", actor.ErrJobRejected, err)
	}
	defer release(context.WithoutCancel(ctx), leases)
	entry, err := s.load(ctx, recorded.Plan.BackupID)
	if err != nil {
		return err
	}
	switch entry.Status {
	case types.VolumeBackupStatusFailed:
		return errors.Join(s.wake(ctx, recorded), fmt.Errorf("%w: %s", backup.ErrBackupSettled, entry.Error))
	case types.VolumeBackupStatusSucceeded:
		return nil
	}
	if wakeErr := s.wake(ctx, recorded); wakeErr != nil || len(recorded.Stopped) > 0 {
		return errors.Join(wakeErr, backup.FailStoppedRun(ctx, func(ctx context.Context, message string) error {
			return s.fail(ctx, entry.ID, message, cmp.Or(wakeErr, errBackupInterrupted))
		}))
	}
	if requester != nil {
		if authorizeErr := s.deps.Engine.Authorize(ctx, *requester); authorizeErr != nil {
			return authorizeErr
		}
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	missed, err := s.deps.Repository.AdoptRunSnapshots(ctx, dockerClient, snapshotRun(entry, recorded.Plan), previous)
	if err != nil {
		return err
	}
	entry.Unread = cmp.Or(entry.Unread, strings.Join(missed, ""))
	if saveErr := s.deps.DB.WithContext(ctx).Save(entry).Error; saveErr != nil {
		return saveErr
	}
	adopted := entry.LocalSnapshotID != "" || entry.RemoteSnapshotID != ""
	copied, executeErr := s.execute(ctx, entry, recorded.Plan, requester)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.complete(ctx, entry, executeErr, adopted || copied)
}

// execute tells whether the project was copied: an error that comes along is then about what follows, such as starting the
// app again or sending the copy to S3.
func (s *Service) execute(ctx context.Context, entry *ProjectBackup, p plan, requester *types.BackupRequester) (copied bool, err error) {
	defer concurrency.RecoverToError(&err, "project backup")
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return false, err
	}
	var incomplete error
	err = s.deps.Repository.WriteRunSnapshots(ctx, dockerClient, snapshotRun(entry, p), backup.SnapshotWrite{
		Capture: func(ctx context.Context, repository backup.Repository, password string) (backup.Snapshot, error) {
			snapshot, captureErr := s.capture(ctx, entry, p, requester, repository, password)
			copied, incomplete = snapshot.ID != "", unread(snapshot.Unread)
			if incomplete != nil {
				entry.Unread = snapshot.Unread[0]
			}
			return snapshot, captureErr
		},
		Save: s.saveSnapshots(entry),
	})
	return copied, errors.Join(err, incomplete)
}

// unread tells what a copy misses. The rest of it is good.
func unread(files []string) error {
	if len(files) == 0 {
		return nil
	}
	return &codedError{code: types.ProjectBackupErrorUnread, about: files[0], error: errors.New(backup.Incomplete(files))}
}

func (s *Service) saveSnapshots(entry *ProjectBackup) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return s.deps.DB.WithContext(ctx).Model(entry).Select("local_snapshot_id", "remote_snapshot_id", "size", "stopped_containers", "unread").Updates(entry).Error
	}
}

func (s *Service) capture(ctx context.Context, entry *ProjectBackup, p plan, requester *types.BackupRequester, repository backup.Repository, password string) (backup.Snapshot, error) {
	if p.StopContainers {
		unlockProject, lockErr := s.deps.LockProject(ctx, "back up project", entry.ProjectID)
		if lockErr != nil {
			return backup.Snapshot{}, lockErr
		}
		defer unlockProject()
	}
	unlock, err := s.deps.LockVolumes(ctx, p.mountedVolumeNames())
	if err != nil {
		return backup.Snapshot{}, err
	}
	defer unlock()
	return s.snapshot(ctx, entry, p, requester, repository, password)
}

// captureStop quiets a project while it is copied. Its Minecraft servers keep running and only stop writing, so players
// stay connected; the rest stops when the backup asks for it.
func (s *Service) captureStop(
	entry *ProjectBackup, p plan, requester *types.BackupRequester, project types.Project, active []mobyContainer.Summary,
) func(context.Context) (func(context.Context) error, error) {
	if len(active) == 0 {
		return nil
	}
	return func(ctx context.Context) (func(context.Context) error, error) {
		servers, relays, err := s.minecraft(ctx, active)
		if err != nil {
			return nil, err
		}
		quiet := checkpoint{Plan: p, Paused: servers}
		if recordErr := s.record(ctx, p.ProjectID, quiet); recordErr != nil {
			return nil, recordErr
		}
		start := func(ctx context.Context) error {
			if wakeErr := s.wake(ctx, quiet); wakeErr != nil {
				return wakeErr
			}
			return s.record(ctx, p.ProjectID, checkpoint{Plan: p})
		}
		running, held, err := s.pauseSaving(ctx, servers, p.BackupID)
		if err != nil {
			return start, err
		}
		if len(running) > 0 {
			running = append(running, relays...)
		}
		stopped := slices.DeleteFunc(slices.Clone(active), func(c mobyContainer.Summary) bool { return slices.Contains(running, c.ID) })
		quiet = checkpoint{Plan: p, Paused: held}
		if !p.StopContainers || len(stopped) == 0 {
			return start, nil
		}
		if requester != nil {
			if authorizeErr := s.authorize(ctx, *requester, policies.StopPermissions...); authorizeErr != nil {
				return start, authorizeErr
			}
		}
		if recordErr := s.record(ctx, p.ProjectID, checkpoint{Plan: p, Paused: held, Stopped: stopped}); recordErr != nil {
			return start, recordErr
		}
		quiet = checkpoint{Plan: p, Paused: held, Stopped: stopped}
		entry.StoppedContainers = true
		return start, backup.ProjectStop{
			Docker:    s.deps.Docker,
			Stop:      s.deps.StopProject,
			User:      p.User,
			ProjectID: entry.ProjectID,
			Compose:   project.ComposeName,
			Active:    stopped,
			Keep:      running,
		}.Run(ctx)
	}
}

// minecraft finds the Minecraft servers among a project's running containers, and the relays in front of them.
func (s *Service) minecraft(ctx context.Context, active []mobyContainer.Summary) (servers []mcserver.Server, relays []string, err error) {
	for _, c := range active {
		inspected, inspectErr := s.deps.Docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerInspectResult, error) {
			return dockerClient.ContainerInspect(ctx, c.ID, mobyClient.ContainerInspectOptions{})
		})
		if inspectErr != nil {
			return nil, nil, fmt.Errorf("inspect container %s: %w", docker.ContainerNameFromNames(c.Names), inspectErr)
		}
		if server := mcserver.Running(inspected.Container); server != nil {
			servers = append(servers, *server)
		} else if inspected.Container.Config != nil && mcserver.IsRelay(inspected.Container.Config.Image) {
			relays = append(relays, c.ID)
		}
	}
	return servers, relays, nil
}

// pauseSaving returns the containers of the servers that keep running without writing, and the servers to tell to save
// again. One that does not listen to its console, such as a server still starting, is treated like any other app.
func (s *Service) pauseSaving(ctx context.Context, servers []mcserver.Server, backupID string) (running []string, held []mcserver.Server, err error) {
	if len(servers) == 0 {
		return nil, nil, nil
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, server := range servers {
		stays, pauseErr := mcserver.PauseSaving(ctx, dockerClient, server, backupID)
		if stays {
			held = append(held, server)
		}
		if pauseErr == nil {
			running = append(running, server.ID)
		} else {
			slog.WarnContext(ctx, "A Minecraft server could not pause its saves for a backup", "container", server.ID, "error", pauseErr)
		}
	}
	return running, held, nil
}

// wake lets the Minecraft servers save again and starts what was stopped for a copy.
func (s *Service) wake(ctx context.Context, quiet checkpoint) error {
	var err error
	if len(quiet.Paused) > 0 {
		dockerClient, clientErr := s.deps.Docker.GetClient(ctx)
		if clientErr != nil {
			return &codedError{code: types.ProjectBackupErrorSaving, error: clientErr}
		}
		for _, server := range quiet.Paused {
			if resumeErr := mcserver.ResumeSaving(ctx, dockerClient, server, quiet.Plan.BackupID); resumeErr != nil {
				err = errors.Join(err, &codedError{code: types.ProjectBackupErrorSaving, error: fmt.Errorf("let the Minecraft server save its world again: %w", resumeErr)})
			}
		}
	}
	if _, startErr := s.deps.Containers.StartContainers(ctx, quiet.Stopped, quiet.Plan.User); startErr != nil {
		err = errors.Join(err, &codedError{code: types.ProjectBackupErrorRestart, error: startErr})
	}
	return err
}

func (s *Service) snapshot(ctx context.Context, entry *ProjectBackup, p plan, requester *types.BackupRequester, repository backup.Repository, password string) (backup.Snapshot, error) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return backup.Snapshot{}, err
	}
	project, err := s.deps.Project(ctx, entry.ProjectID, projectDetails)
	if err != nil {
		return backup.Snapshot{}, err
	}
	if planErr := s.checkPlanVolumes(ctx, project, p); planErr != nil {
		return backup.Snapshot{}, planErr
	}
	projectMounts, err := s.projectFiles(ctx, dockerClient, project, p.Files)
	if err != nil {
		return backup.Snapshot{}, err
	}
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return backup.Snapshot{}, err
	}
	if !p.Settled {
		if p, err = s.settle(ctx, dockerClient, image, project, p); err != nil {
			return backup.Snapshot{}, err
		}
	}
	entry.Volumes, entry.Folders = p.Captured, p.Folders
	if entry.Images, err = s.imagesOf(ctx, project); err != nil {
		slog.WarnContext(ctx, "Could not tell which versions a project runs; its backup goes without them", "projectId", project.ID, "error", err)
	}
	if saveErr := s.deps.DB.WithContext(ctx).Model(entry).Select("volumes", "folders", "images").Updates(entry).Error; saveErr != nil {
		return backup.Snapshot{}, fmt.Errorf("failed to save what the project backup holds: %w", saveErr)
	}
	held, releaseRepository, err := s.deps.Engine.HoldRepository(ctx, repository.ID)
	if err != nil {
		return backup.Snapshot{}, err
	}
	defer releaseRepository()
	// Another backup may have been writing until now.
	if spaceErr := s.checkSpace(ctx, dockerClient, p); spaceErr != nil {
		return backup.Snapshot{}, spaceErr
	}
	active, inUse, err := s.containerUse(ctx, cmp.Or(project.ComposeName, entry.ComposeName))
	if err != nil {
		return backup.Snapshot{}, err
	}
	p.Volumes = markInUse(p.Volumes, inUse)
	var snapshot backup.Snapshot
	reject := func(_ context.Context, err error) error {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancelCleanup()
		rejected := snapshot.ID
		snapshot = backup.Snapshot{}
		return errors.Join(
			s.fail(cleanupCtx, entry.ID, err.Error(), err),
			s.deps.Engine.ForgetSnapshots(cleanupCtx, dockerClient, repository, password, []string{rejected}),
		)
	}
	err = backup.Capture(held, backup.CapturePlan{
		Inspect:  s.deps.Volume,
		Stop:     s.captureStop(entry, p, requester, project, active),
		Verify:   nil,
		Rejected: reject,
		Mounts:   slices.Concat(projectMounts, p.copyMounts()),
		Volumes:  p.volumeNames(),
	}, func(ctx context.Context, mounts []mobyMount.Mount) error {
		var env []byte
		var externalEnv bool
		if p.Files {
			var envErr error
			if env, _, externalEnv, envErr = projects.ReadExternalEnvFile(ctx, project.Path); envErr != nil {
				return fmt.Errorf("read the .env file of project %s: %w", project.Name, envErr)
			}
		}
		metaVolume, removeMeta, metaErr := s.writeManifest(ctx, dockerClient, image, backupManifest(project, p, externalEnv, entry.Images), env)
		if metaErr != nil {
			return metaErr
		}
		defer removeMeta()
		created, snapshotErr := s.deps.Engine.CreateSnapshot(ctx, dockerClient, repository, password, project.Name, snapshotInput(mounts, metaVolume, entry, p))
		releaseRepository()
		if snapshotErr != nil {
			return fmt.Errorf("failed to create the project snapshot: %w", snapshotErr)
		}
		snapshot = created
		return nil
	})
	if snapshot.ID == "" {
		return backup.Snapshot{}, err
	}
	for index, file := range snapshot.Unread {
		snapshot.Unread[index] = p.onServer(file)
	}
	confirmed, confirmErr := s.deps.Engine.ConfirmRunSnapshot(ctx, dockerClient, repository, password, entry.ID, snapshot)
	if confirmErr != nil {
		return backup.Snapshot{}, errors.Join(err, confirmErr, reject(ctx, confirmErr))
	}
	return confirmed, err
}

func (s *Service) projectFiles(ctx context.Context, dockerClient *mobyClient.Client, project types.Project, files bool) ([]mobyMount.Mount, error) {
	if !files {
		return nil, nil
	}
	if err := s.deps.SoleDirectory(ctx, project); err != nil {
		return nil, err
	}
	return projectSourceMounts(ctx, dockerClient, backup.SourceMountOptions{ContainerPath: project.Path, Target: path.Join(backup.SnapshotRoot, projectPart)})
}

func (s *Service) containerUse(ctx context.Context, composeName string) (active []mobyContainer.Summary, inUse map[string]bool, err error) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	running, err := volumes.ListRunningContainers(ctx, dockerClient)
	if err != nil {
		return nil, nil, err
	}
	active, inUse = projects.ProjectContainerUse(composeName, running)
	return active, inUse, nil
}

func (s *Service) authorize(ctx context.Context, requester types.BackupRequester, permissions ...string) error {
	for _, permission := range permissions {
		if err := s.deps.Engine.Authorize(ctx, types.BackupRequester{
			UserID:        requester.UserID,
			APIKeyID:      requester.APIKeyID,
			EnvironmentID: requester.EnvironmentID,
			Permission:    permission,
			ResourceType:  requester.ResourceType,
			ResourceID:    requester.ResourceID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) checkPlanVolumes(ctx context.Context, project types.Project, p plan) error {
	current, err := s.inspectVolumes(ctx, project, nil, false)
	if err != nil {
		return err
	}
	same := len(current) == len(p.Volumes) && !slices.ContainsFunc(current, func(volume types.ProjectVolume) bool {
		return !slices.ContainsFunc(p.Volumes, func(planned types.ProjectVolume) bool {
			return planned.Key == volume.Key && planned.Name == volume.Name && planned.Kind == volume.Kind && (!planned.Included || volume.Included)
		})
	})
	if !same {
		return common.Classify(common.ErrConflict, fmt.Errorf("the volumes of project %s changed after the backup was queued; start the backup again", project.Name))
	}
	return nil
}

func (s *Service) record(ctx context.Context, id string, recovery any) error {
	data, err := json.Marshal(recovery)
	if err != nil {
		return err
	}
	return jobcontext.Progress(ctx, types.TargetOutcome{ResourceType: backup.ProjectTargetType, ID: id, Status: types.RunStatusRunning, RecoveryData: data})
}

func (s *Service) writeManifest(ctx context.Context, dockerClient *mobyClient.Client, image string, manifest types.ProjectManifest, env []byte) (string, func(), error) {
	data, err := json.Marshal(manifest, jsontext.WithIndent("  "))
	if err != nil {
		return "", nil, fmt.Errorf("encode project backup manifest: %w", err)
	}
	files := map[string][]byte{manifestName: data}
	if manifest.ExternalEnv {
		files[envName] = env
	}
	name := stagingPrefix + uuid.New().String()
	cleanupTimeout := s.deps.Docker.CallTimeout(dockerInternal.TimeoutProject)
	if _, createErr := dockerClient.VolumeCreate(ctx, mobyClient.VolumeCreateOptions{Name: name, Labels: volumes.Labels()}); createErr != nil {
		return "", nil, fmt.Errorf("create project backup manifest volume: %w", createErr)
	}
	remove := func() {
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		if _, removeErr := dockerClient.VolumeRemove(removeCtx, name, mobyClient.VolumeRemoveOptions{Force: true}); removeErr != nil {
			slog.WarnContext(ctx, "Failed to remove a project backup manifest volume", "volume", name, "error", removeErr)
		}
	}
	holder, err := dockerClient.ContainerCreate(ctx, mobyClient.ContainerCreateOptions{
		Config:     &mobyContainer.Config{Image: image, Cmd: []string{"true"}, NetworkDisabled: true, Labels: volumes.Labels()},
		HostConfig: &mobyContainer.HostConfig{Mounts: []mobyMount.Mount{{Type: mobyMount.TypeVolume, Source: name, Target: "/meta"}}},
	})
	if err != nil {
		remove()
		return "", nil, fmt.Errorf("create project backup manifest holder: %w", err)
	}
	copyErr := docker.CopyToContainer(ctx, dockerClient, holder.ID, "/meta", files)
	removeHolderCtx, cancelRemoveHolder := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancelRemoveHolder()
	_, removeHolderErr := dockerClient.ContainerRemove(removeHolderCtx, holder.ID, volumes.RemoveOptions())
	if err = errors.Join(copyErr, removeHolderErr); err != nil {
		remove()
		return "", nil, fmt.Errorf("write project backup manifest: %w", err)
	}
	return name, remove, nil
}

func (s *Service) complete(ctx context.Context, entry *ProjectBackup, err error, copied bool) error {
	code, about := reason(err)
	saveErr := s.deps.DB.WithContext(context.WithoutCancel(ctx)).Model(entry).
		Select("completed_at", "status", "destination", "error", "error_code", "error_about", "unread", "local_snapshot_id", "remote_snapshot_id", "size", "stopped_containers").
		Updates(ProjectBackup{
			CompletedAt:       new(time.Now()),
			Status:            kit.Ternary(err != nil && !copied, types.VolumeBackupStatusFailed, types.VolumeBackupStatusSucceeded),
			Destination:       kit.Ternary(err != nil && copied && entry.RemoteSnapshotID == "", types.VolumeBackupDestinationLocal, entry.Destination),
			LocalSnapshotID:   entry.LocalSnapshotID,
			RemoteSnapshotID:  entry.RemoteSnapshotID,
			Error:             kit.Ternary(err != nil, fmt.Sprint(err), ""),
			ErrorCode:         code,
			ErrorAbout:        about,
			Unread:            entry.Unread,
			Size:              entry.Size,
			StoppedContainers: entry.StoppedContainers,
		}).Error
	if saveErr != nil {
		return errors.Join(err, fmt.Errorf("failed to save project backup result: %w", saveErr))
	}
	if err == nil {
		err = jobcontext.Progress(ctx, types.TargetOutcome{ResourceType: backup.ProjectTargetType, ID: entry.ProjectID, Status: types.RunStatusSucceeded})
	}
	return err
}

func (s *Service) fail(ctx context.Context, backupID, message string, cause error) error {
	code, about := reason(cause)
	return settle(s.deps.DB.WithContext(ctx).Where("id = ?", backupID), map[string]any{"error": message, "error_code": code, "error_about": about})
}

// settle closes backups that ended halfway. What one of them copied stays good, as when only its upload was cut short.
func settle(running *gorm.DB, result map[string]any) error {
	result["completed_at"] = time.Now()
	result["status"] = gorm.Expr("CASE WHEN COALESCE(local_snapshot_id, '') = '' AND COALESCE(remote_snapshot_id, '') = '' THEN ? ELSE ? END",
		types.VolumeBackupStatusFailed, types.VolumeBackupStatusSucceeded)
	result["destination"] = gorm.Expr("CASE WHEN COALESCE(local_snapshot_id, '') <> '' AND COALESCE(remote_snapshot_id, '') = '' THEN ? ELSE destination END",
		types.VolumeBackupDestinationLocal)
	return running.Model(&ProjectBackup{}).Where("status = ?", types.VolumeBackupStatusRunning).Updates(result).Error
}

func (s *Service) load(ctx context.Context, backupID string) (*ProjectBackup, error) {
	var entry ProjectBackup
	if err := s.deps.DB.WithContext(ctx).Where("id = ?", backupID).First(&entry).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.Classify(common.ErrNotFound, errors.New("project backup not found"))
		}
		return nil, err
	}
	return &entry, nil
}

func (s *Service) ReconcileInterruptedBackups(ctx context.Context, protectedIDs ...string) error {
	query := s.deps.DB.WithContext(ctx)
	if len(protectedIDs) > 0 {
		query = query.Where("id NOT IN ?", protectedIDs)
	}
	if err := settle(query, map[string]any{"error": interruptedError, "error_code": types.ProjectBackupErrorInterrupted}); err != nil {
		return err
	}
	s.endInterruptedRestores(ctx)
	s.removeStagingVolumes(ctx)
	return s.watch.WatchAccepted(ctx)
}

func (s *Service) removeStagingVolumes(ctx context.Context) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Failed to connect to Docker to remove project backup staging volumes", "error", err)
		return
	}
	staged, err := dockerClient.VolumeList(ctx, mobyClient.VolumeListOptions{Filters: make(mobyClient.Filters).Add("label", volumes.ContainerLabel).Add("dangling", "true")})
	if err != nil {
		slog.WarnContext(ctx, "Failed to list project backup staging volumes", "error", err)
		return
	}
	for _, volume := range staged.Items {
		if !strings.HasPrefix(volume.Name, stagingPrefix) && !strings.HasPrefix(volume.Name, backup.ReplicaPrefix) {
			continue
		}
		if _, removeErr := dockerClient.VolumeRemove(ctx, volume.Name, mobyClient.VolumeRemoveOptions{}); removeErr != nil {
			slog.WarnContext(ctx, "Failed to remove a project backup staging volume", "volume", volume.Name, "error", removeErr)
		}
	}
}

func (s *Service) List(ctx context.Context, projectID string, options ListOptions) ([]types.ProjectBackup, pagination.Response, error) {
	query := s.deps.DB.WithContext(ctx).Model(&ProjectBackup{}).Where("project_id = ?", projectID).Order("created_at DESC")
	var entries []ProjectBackup
	page, err := pagination.PaginateAndSortDB(pagination.QueryParams{Params: options.Page}, query, &entries)
	if err != nil {
		return nil, pagination.Response{}, err
	}
	describe := s.deps.Repository.DescribeRemote(ctx)
	described := DTOOptions{Restricted: restricted(ctx)}
	backups := make([]types.ProjectBackup, 0, len(entries))
	for i := range entries {
		if !options.Quick {
			described.S3DestinationName, described.RemoteAvailable = describe(entries[i].S3DestinationID, entries[i].RemoteInstanceID, entries[i].RemoteSnapshotID)
		}
		backups = append(backups, entries[i].DTO(described))
	}
	return backups, page, nil
}

func (s *Service) Get(ctx context.Context, projectID, backupID string) (types.ProjectBackup, error) {
	entry, err := s.load(ctx, backupID)
	if err != nil {
		return types.ProjectBackup{}, err
	}
	if entry.ProjectID != projectID {
		return types.ProjectBackup{}, common.Classify(common.ErrNotFound, errors.New("project backup not found"))
	}
	return entry.DTO(DTOOptions{Restricted: restricted(ctx)}), nil
}

func (s *Service) Delete(ctx context.Context, projectID, backupID string) error {
	releaseBackups, err := s.HoldBackups(ctx, projectID)
	if err != nil {
		return err
	}
	defer releaseBackups(ctx)
	entry, err := s.load(ctx, backupID)
	if err != nil {
		return err
	}
	if entry.ProjectID != projectID {
		return common.Classify(common.ErrNotFound, errors.New("project backup not found"))
	}
	return s.removeAll(ctx, []*ProjectBackup{entry})
}

func (s *Service) HoldBackups(ctx context.Context, projectID string) (func(context.Context), error) {
	leases, err := s.admit(ctx, admissions(projectID, nil), "")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) { release(ctx, leases) }, nil
}

func (s *Service) removeAll(ctx context.Context, entries []*ProjectBackup) error {
	if len(entries) == 0 {
		return nil
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	snapshots := make([]backup.RunSnapshots, len(entries))
	for index, entry := range entries {
		if entry.RemoteInstanceID != "" {
			entry.RemoteSnapshotID, entry.S3DestinationID = "", ""
		}
		snapshots[index] = entry.snapshots()
	}
	removeErr := s.deps.Repository.ForgetRunSnapshots(ctx, dockerClient, snapshots, true)
	var deletedIDs []string
	for _, entry := range entries {
		if entry.LocalSnapshotID == "" && entry.RemoteSnapshotID == "" {
			deletedIDs = append(deletedIDs, entry.ID)
			continue
		}
		entry.Destination = backup.Destination(backup.DestinationOptions{Local: entry.LocalSnapshotID != "", Remote: entry.RemoteSnapshotID != ""})
		removeErr = errors.Join(removeErr, s.deps.DB.WithContext(ctx).Save(entry).Error)
	}
	for batch := range slices.Chunk(deletedIDs, backup.DeletionBatchSize) {
		removeErr = errors.Join(removeErr, s.deps.DB.WithContext(ctx).Where("id IN ?", batch).Delete(&ProjectBackup{}).Error)
	}
	return removeErr
}

func (s *Service) backupsByID(ctx context.Context, ids []string) ([]*ProjectBackup, error) {
	entries := make([]*ProjectBackup, 0, len(ids))
	for batch := range slices.Chunk(ids, backup.DeletionBatchSize) {
		var loaded []*ProjectBackup
		if err := s.deps.DB.WithContext(ctx).Where("id IN ?", batch).Find(&loaded).Error; err != nil {
			return nil, err
		}
		entries = append(entries, loaded...)
	}
	return entries, nil
}

func (s *Service) RegisterJobsOnStartup(ctx context.Context) {
	s.policies.RegisterJobsOnStartup(ctx)
}

// Forget drops what a deleted project's backups were set to do. The backups themselves stay.
func (s *Service) Forget(ctx context.Context, projectID string) {
	s.policies.Remove(ctx, projectID)
	for _, prefix := range []string{choicesPrefix, restorePrefix, leftPrefix, stoppedPrefix} {
		if err := s.deps.KV.Delete(ctx, prefix+projectID); err != nil {
			slog.WarnContext(ctx, "Failed to delete what the backups noted of a deleted project", "projectId", projectID, "error", err)
		}
	}
}

func (s *Service) projectVolumes(ctx context.Context, projectID string, keys []string) ([]types.ProjectVolume, error) {
	project, err := s.deps.Project(ctx, projectID, projectDetails)
	if err != nil {
		return nil, err
	}
	return s.inspectVolumes(ctx, project, keys, false)
}

func (s *Service) latestRun(ctx context.Context, query, series string) (*types.ProjectBackup, error) {
	var latest []ProjectBackup
	if err := s.deps.DB.WithContext(ctx).Where(query, series).
		Order("created_at DESC").Limit(1).Find(&latest).Error; err != nil {
		return nil, fmt.Errorf("failed to load the latest project backup: %w", err)
	}
	if len(latest) == 0 {
		return nil, nil
	}
	return new(latest[0].DTO(DTOOptions{Restricted: restricted(ctx)})), nil
}

func (s *Service) resumeScheduled(ctx context.Context, previous types.SchedulerRun, requester *types.BackupRequester, recoveryData []byte) error {
	var recorded checkpoint
	if err := json.Unmarshal(recoveryData, &recorded); err != nil {
		return err
	}
	err := s.resume(ctx, previous, requester, recorded)
	return backup.SettleFailure(ctx, err, func(ctx context.Context, message string) error {
		return s.fail(ctx, recorded.Plan.BackupID, message, err)
	})
}

func (s *Service) backUpScheduled(ctx context.Context, run policies.ScheduledBackup) error {
	admitted, err := s.admitScheduled(ctx, run.ProjectID, seriesRun{trigger: types.VolumeBackupTriggerScheduled, policyID: run.SeriesID}, run.Read)
	if err != nil {
		return err
	}
	defer release(context.WithoutCancel(ctx), admitted.leases)
	err = s.backUpAdmitted(ctx, admitted, run.Requester)
	run.Retain(ctx)
	return err
}

func (s *Service) admitScheduled(
	ctx context.Context, projectID string, series seriesRun, read func(context.Context) (types.CreateProjectBackupRequest, error),
) (admittedRun, error) {
	projectLease, err := s.deps.Engine.AwaitRun(ctx, admissionScope, projectID)
	if err != nil {
		return admittedRun{}, err
	}
	leases := []*runs.Lease{projectLease}
	fail := func(err error) (admittedRun, error) {
		release(context.WithoutCancel(ctx), leases)
		return admittedRun{}, err
	}
	lost, err := s.lostProjects(ctx)
	if err != nil {
		return fail(err)
	}
	if lost[projectID] {
		return fail(policies.ErrProjectLost)
	}
	request, err := read(ctx)
	if err != nil {
		return fail(err)
	}
	project, err := s.deps.Project(ctx, projectID, projectDetails)
	if err != nil {
		return fail(err)
	}
	p, err := s.resolvePlan(ctx, project, request, types.SystemUser, true)
	if err != nil {
		return fail(errors.Join(err, s.addFailure(ctx, project, series, err)))
	}
	for _, name := range p.volumeNames() {
		lease, leaseErr := s.deps.Engine.AwaitRun(ctx, backup.VolumeAdmissionScope, name)
		if leaseErr != nil {
			return fail(leaseErr)
		}
		leases = append(leases, lease)
	}
	request, err = read(ctx)
	if err != nil {
		return fail(err)
	}
	current, err := s.resolvePlan(ctx, project, request, types.SystemUser, true)
	if err != nil {
		return fail(err)
	}
	if !slices.Equal(current.volumeNames(), p.volumeNames()) {
		return fail(common.Classify(common.ErrConflict, errors.New("the backup policy's volumes changed while the backup waited for another backup")))
	}
	return admittedRun{policyID: series.policyID, project: project, plan: current, leases: leases}, nil
}

func (s *Service) backUpAdmitted(ctx context.Context, admitted admittedRun, requester *types.BackupRequester) (err error) {
	p := admitted.plan
	entry := started(admitted.project, p, types.VolumeBackupTriggerScheduled, admitted.policyID)
	if createErr := s.deps.DB.WithContext(ctx).Create(entry).Error; createErr != nil {
		return fmt.Errorf("failed to save project backup: %w", createErr)
	}
	defer func() {
		err = backup.SettleFailure(ctx, err, func(ctx context.Context, message string) error {
			return s.fail(ctx, entry.ID, message, err)
		})
	}()
	if recordErr := s.record(ctx, p.ProjectID, checkpoint{Plan: p}); recordErr != nil {
		return recordErr
	}
	copied, executeErr := s.execute(ctx, entry, p, requester)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.complete(ctx, entry, executeErr, copied)
}

// addFailure records a scheduled backup that could not even start, so that it does not go unnoticed.
func (s *Service) addFailure(ctx context.Context, project types.Project, series seriesRun, cause error) error {
	if ctx.Err() != nil {
		return nil
	}
	now := time.Now()
	code, about := reason(cause)
	return s.deps.DB.WithContext(ctx).Create(&ProjectBackup{
		CompletedAt: &now,
		ProjectID:   project.ID,
		ProjectName: project.Name,
		ComposeName: project.ComposeName,
		Status:      types.VolumeBackupStatusFailed,
		Trigger:     series.trigger,
		Destination: types.VolumeBackupDestinationLocal,
		PolicyID:    series.policyID,
		Error:       cause.Error(),
		ErrorCode:   code,
		ErrorAbout:  about,
	}).Error
}

// expire deletes the oldest backups of a series, and the traces of the failures nobody can learn from anymore.
func (s *Service) expire(ctx context.Context, seriesID string, keep int) error {
	if err := s.deps.DB.WithContext(ctx).Where(
		"policy_id = ? AND status = ? AND created_at < ? AND COALESCE(local_snapshot_id, '') = '' AND COALESCE(remote_snapshot_id, '') = ''",
		seriesID, types.VolumeBackupStatusFailed, time.Now().Add(-failureAge),
	).Delete(&ProjectBackup{}).Error; err != nil {
		return fmt.Errorf("failed to delete old failed project backups: %w", err)
	}
	expired, err := backup.ExpiredRunIDs(ctx, s.deps.DB, backupsTable, seriesID, keep)
	if err != nil {
		return err
	}
	var series []ProjectBackup
	if err = s.deps.DB.WithContext(ctx).Where("policy_id = ? AND status = ?", seriesID, types.VolumeBackupStatusSucceeded).
		Order("created_at DESC").Find(&series).Error; err != nil {
		return fmt.Errorf("failed to load the backups of a series: %w", err)
	}
	kept := keepers(series, time.Now())
	entries, err := s.backupsByID(ctx, slices.DeleteFunc(expired, func(id string) bool { return slices.Contains(kept, id) }))
	if err != nil {
		return err
	}
	return s.removeAll(ctx, entries)
}

func (s *Service) PruneUnmanagedBackups(ctx context.Context) error {
	days := s.deps.Settings.GetIntSetting(ctx, "unmanagedBackupRetentionDays")
	if days <= 0 {
		return nil
	}
	sweep := types.UnmanagedBackupSweep{
		Now:       time.Now(),
		Retention: time.Duration(days) * 24 * time.Hour,
	}
	entries, err := s.expiredUnmanaged(ctx, sweep)
	if err != nil {
		return err
	}
	byProject := make(map[string][]*ProjectBackup)
	for _, entry := range entries {
		byProject[entry.ProjectID] = append(byProject[entry.ProjectID], entry)
	}
	var pruneErr error
	var held []string
	var releases []func(context.Context)
	defer func() {
		for _, releaseBackups := range releases {
			releaseBackups(context.WithoutCancel(ctx))
		}
	}()
	for projectID, group := range byProject {
		releaseBackups, holdErr := s.HoldBackups(ctx, projectID)
		if holdErr != nil {
			if !errors.Is(holdErr, errAlreadyRunning) {
				pruneErr = errors.Join(pruneErr, holdErr)
			}
			continue
		}
		releases = append(releases, releaseBackups)
		for _, entry := range group {
			held = append(held, entry.ID)
		}
	}
	if len(held) == 0 {
		return pruneErr
	}
	confirmed, err := s.expiredUnmanaged(ctx, types.UnmanagedBackupSweep{
		Now:       sweep.Now,
		Within:    held,
		Retention: sweep.Retention,
	})
	if err != nil {
		return errors.Join(pruneErr, err)
	}
	return errors.Join(pruneErr, s.removeAll(ctx, confirmed))
}

func (s *Service) expiredUnmanaged(ctx context.Context, sweep types.UnmanagedBackupSweep) ([]*ProjectBackup, error) {
	var candidates []ProjectBackup
	if err := s.deps.DB.WithContext(ctx).Model(&ProjectBackup{}).Select("id", "policy_id").
		Where("status <> ? AND trigger = ? AND policy_id <> '' AND remote_instance_id = ''", types.VolumeBackupStatusRunning, types.VolumeBackupTriggerScheduled).
		Find(&candidates).Error; err != nil {
		return nil, fmt.Errorf("failed to load unmanaged project backups: %w", err)
	}
	managed, err := s.policies.Managed(ctx)
	if err != nil {
		return nil, err
	}
	var orphaned []string
	for _, candidate := range candidates {
		if !managed[candidate.PolicyID] {
			orphaned = append(orphaned, candidate.ID)
		}
	}
	expired, err := backup.ExpiredUnmanagedRunIDs(ctx, s.deps.DB, backupsTable, orphaned, sweep)
	if err != nil {
		return nil, err
	}
	entries, err := s.backupsByID(ctx, expired)
	if err != nil {
		return nil, err
	}
	kept := map[string][]string{}
	for _, entry := range entries {
		if _, known := kept[entry.ProjectID]; known {
			continue
		}
		good, goodErr := s.good(ctx, entry.ProjectID)
		if goodErr != nil {
			return nil, goodErr
		}
		kept[entry.ProjectID] = keepers(good, sweep.Now)
	}
	return slices.DeleteFunc(entries, func(entry *ProjectBackup) bool {
		if entry.Trigger == types.VolumeBackupTriggerSafety {
			return s.mayUndo(ctx, entry, sweep.Now)
		}
		return slices.Contains(kept[entry.ProjectID], entry.ID)
	}), nil
}

// mayUndo tells whether a safety backup is still offered to put its project back as it was.
func (s *Service) mayUndo(ctx context.Context, safety *ProjectBackup, now time.Time) bool {
	latest, err := s.lastRestore(ctx, safety.ProjectID, safety.ComposeName)
	if err != nil {
		slog.WarnContext(ctx, "Could not tell whether a safety backup is still needed", "backupId", safety.ID, "error", err)
		return true
	}
	return undoes(safety, &latest, now)
}

func (s *Service) DiscoverBackups(ctx context.Context, opts DiscoverOptions) (int, []string, error) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return 0, nil, err
	}
	var repositories []backup.Repository
	var destinationIDs, instanceIDs, warnings []string
	var listErr error
	if opts.Local {
		local, localErr := s.deps.Repository.Local(ctx, dockerClient, backup.LocalRepositoryOptions{ReadOnly: true})
		if localErr != nil {
			listErr = fmt.Errorf("open the local repository: %w", localErr)
		} else {
			repositories, destinationIDs, instanceIDs = append(repositories, local), append(destinationIDs, ""), append(instanceIDs, "")
		}
	}
	ownInstance := s.deps.Settings.GetSettingsConfig().InstanceID.Value
	for _, destinationID := range opts.S3DestinationIDs {
		configuration, configErr := s.deps.S3Destinations.Configuration(ctx, destinationID)
		if configErr != nil {
			warnings = append(warnings, fmt.Sprintf("open S3 destination %s: %v", destinationID, configErr))
			continue
		}
		roots, rootsErr := s3util.ListRepositoryRoots(ctx, configuration, backup.VolumeRoot)
		if rootsErr != nil {
			warnings = append(warnings, fmt.Sprintf("list repositories in S3 destination %s: %v", destinationID, rootsErr))
			continue
		}
		for _, root := range roots {
			remote, remoteErr := s.deps.Repository.Remote(ctx, destinationID, root)
			if remoteErr != nil {
				warnings = append(warnings, fmt.Sprintf("open S3 destination %s instance %s: %v", destinationID, root, remoteErr))
				continue
			}
			repositories, destinationIDs, instanceIDs = append(repositories, remote), append(destinationIDs, destinationID), append(instanceIDs, kit.Ternary(root == ownInstance, "", root))
		}
	}
	var found []foundSnapshot
	for index, repository := range repositories {
		password, snapshotsErr := s.deps.Repository.RepositoryPassword(ctx, dockerClient, repository, backup.PasswordOptions{ReadOnly: instanceIDs[index] != ""})
		var listed []backup.DiscoveredSnapshot
		if snapshotsErr == nil {
			listed, snapshotsErr = s.deps.Engine.ListSnapshots(ctx, dockerClient, repository, password)
		}
		switch {
		case snapshotsErr == nil:
		case errors.Is(snapshotsErr, backup.ErrRepositoryMissing):
			continue
		case instanceIDs[index] != "":
			slog.WarnContext(ctx, "Skipped another Arcane instance's backup repository that this instance cannot open", "repository", repository.ID, "error", snapshotsErr)
			continue
		case destinationIDs[index] == "":
			listErr = errors.Join(listErr, fmt.Errorf("list project snapshots in %s: %w", repository.ID, snapshotsErr))
			continue
		default:
			warnings = append(warnings, fmt.Sprintf("list project snapshots in %s: %v", repository.ID, snapshotsErr))
			continue
		}
		for _, snapshot := range listed {
			if slices.Contains(snapshot.Tags, backup.ProjectSnapshotTag) {
				found = append(found, foundSnapshot{
					snapshot:        snapshot,
					s3DestinationID: destinationIDs[index],
					instanceID:      instanceIDs[index],
					source:          snapshotSource{password: password, id: snapshot.ID, repository: repository},
				})
			}
		}
	}
	recorded, importWarnings, err := s.importSnapshots(ctx, dockerClient, found)
	warnings = append(warnings, importWarnings...)
	if err = errors.Join(listErr, err); err != nil && recorded > 0 {
		return recorded, warnings, fmt.Errorf("recorded %d project backups, but discovery was incomplete: %w", recorded, err)
	}
	return recorded, warnings, err
}

func (s *Service) DiscoverAfterRestore(ctx context.Context) error {
	if !s.deps.Settings.GetBoolSetting(ctx, backup.ProjectDiscoveryPendingKey) {
		return s.settleRecovery(ctx)
	}
	if err := s.deps.SyncProjects(ctx); err != nil {
		return fmt.Errorf("sync projects before discovering their backups: %w", err)
	}
	destinations, err := s.deps.S3Destinations.ListAllS3Destinations(ctx)
	if err != nil {
		return err
	}
	destinationIDs := make([]string, 0, len(destinations))
	for _, destination := range destinations {
		destinationIDs = append(destinationIDs, destination.ID)
	}
	count, warnings, err := s.DiscoverBackups(ctx, DiscoverOptions{S3DestinationIDs: destinationIDs, Local: true})
	slog.InfoContext(ctx, "Discovered project backups after a system restore", "recorded", count)
	for _, warning := range warnings {
		slog.WarnContext(ctx, "Project backup discovery after a system restore skipped a source", "error", warning)
	}
	if err != nil {
		return err
	}
	return s.deps.Settings.UpdateSetting(ctx, backup.ProjectDiscoveryPendingKey, "false")
}

func (s *Service) importSnapshots(ctx context.Context, dockerClient *mobyClient.Client, found []foundSnapshot) (int, []string, error) {
	groups := make(map[string][]foundSnapshot)
	for _, snapshot := range found {
		if backupID := snapshot.snapshot.RunID(); backupID != "" {
			groups[backupID] = append(groups[backupID], snapshot)
		}
	}
	if len(groups) == 0 {
		return 0, nil, nil
	}
	backupIDs := slices.Sorted(maps.Keys(groups))
	s.discovery.Lock()
	defer s.discovery.Unlock()
	stored, err := s.backupsByID(ctx, backupIDs)
	if err != nil {
		return 0, nil, err
	}
	existing := make(map[string]*ProjectBackup, len(stored))
	for _, entry := range stored {
		existing[entry.ID] = entry
	}
	references, err := s.deps.ListProjects(ctx)
	if err != nil {
		return 0, nil, err
	}
	managed, err := s.policies.Managed(ctx)
	if err != nil {
		return 0, nil, err
	}
	recorded := 0
	var warnings []string
	var importErr error
	for _, backupID := range backupIDs {
		snapshots := groups[backupID]
		slices.SortFunc(snapshots, func(a, b foundSnapshot) int {
			return cmp.Or(strings.Compare(a.s3DestinationID, b.s3DestinationID), a.snapshot.Time.Compare(b.snapshot.Time))
		})
		local := slices.IndexFunc(snapshots, func(snapshot foundSnapshot) bool { return snapshot.s3DestinationID == "" })
		remote := slices.IndexFunc(snapshots, func(snapshot foundSnapshot) bool { return snapshot.s3DestinationID != "" })
		snapshotAt := func(index int) foundSnapshot {
			if index < 0 {
				return foundSnapshot{}
			}
			return snapshots[index]
		}
		localSnapshot, remoteSnapshot := snapshotAt(local), snapshotAt(remote)
		largest := slices.MaxFunc(snapshots, func(a, b foundSnapshot) int {
			return cmp.Compare(a.snapshot.Summary.TotalBytesProcessed, b.snapshot.Summary.TotalBytesProcessed)
		})
		if entry, recordedBefore := existing[backupID]; recordedBefore {
			filled, fillWarnings, fillErr := s.addFoundCopies(ctx, dockerClient, *entry, localSnapshot, remoteSnapshot, largest.snapshot.Summary.TotalBytesProcessed)
			warnings, importErr = append(warnings, fillWarnings...), errors.Join(importErr, fillErr)
			recorded += int(filled)
			continue
		}
		first := snapshots[kit.Ternary(local >= 0, local, remote)]
		projectID := snapshotTag(first.snapshot.Tags, projectTagPrefix)
		if slices.ContainsFunc(snapshots, func(snapshot foundSnapshot) bool { return snapshot.instanceID == "" }) &&
			!slices.ContainsFunc(references, func(project types.ProjectReference) bool { return project.ID == projectID }) {
			named := slices.DeleteFunc(slices.Clone(references), func(project types.ProjectReference) bool { return project.Name != first.snapshot.Label })
			if len(named) == 1 {
				projectID = named[0].ID
			}
		}
		if projectID == "" {
			continue
		}
		trigger, policyID := snapshotTag(first.snapshot.Tags, triggerTagPrefix), snapshotTag(first.snapshot.Tags, policyTagPrefix)
		beforeUpdate := trigger == types.VolumeBackupTriggerUpdate && policyID == updateSeries(projectID)
		if trigger != types.VolumeBackupTriggerSafety && !beforeUpdate && (trigger != types.VolumeBackupTriggerScheduled || !managed[policyID]) {
			trigger, policyID = types.VolumeBackupTriggerManual, ""
		}
		releaseBackups, holdErr := s.HoldBackups(ctx, projectID)
		if holdErr != nil {
			importErr = errors.Join(importErr, holdErr)
			continue
		}
		var manifest types.ProjectManifest
		for _, copied := range []*foundSnapshot{&localSnapshot, &remoteSnapshot} {
			if copied.snapshot.ID == "" {
				continue
			}
			read, manifestErr := s.readManifest(ctx, dockerClient, copied.source)
			if manifestErr != nil {
				warnings = append(warnings, fmt.Sprintf("read the manifest of project backup %s: %v", backupID, manifestErr))
				*copied = foundSnapshot{}
				continue
			}
			manifest = read
		}
		if localSnapshot.snapshot.ID == "" && remoteSnapshot.snapshot.ID == "" {
			releaseBackups(ctx)
			continue
		}
		// SQLite sorts times as text, so this one is in the zone of the others.
		createdAt := cmp.Or(manifest.CreatedAt, slices.MinFunc(snapshots, func(a, b foundSnapshot) int { return a.snapshot.Time.Compare(b.snapshot.Time) }).snapshot.Time).Local()
		entry := ProjectBackup{ //exhaustruct:enforce
			BaseModel:         database.BaseModel{ID: backupID, CreatedAt: createdAt, UpdatedAt: nil},
			CompletedAt:       new(createdAt),
			ProjectID:         projectID,
			ProjectName:       cmp.Or(first.snapshot.Label, manifest.Project.Name),
			ComposeName:       manifest.Project.ComposeName,
			Status:            types.VolumeBackupStatusSucceeded,
			Trigger:           trigger,
			Destination:       backup.Destination(backup.DestinationOptions{Local: localSnapshot.snapshot.ID != "", Remote: remoteSnapshot.snapshot.ID != ""}),
			LocalSnapshotID:   localSnapshot.snapshot.ID,
			RemoteSnapshotID:  remoteSnapshot.snapshot.ID,
			S3DestinationID:   remoteSnapshot.s3DestinationID,
			PolicyID:          policyID,
			Error:             "",
			ErrorCode:         "",
			ErrorAbout:        "",
			Unread:            strings.Join(first.snapshot.Unread(), ""),
			Volumes:           backupVolumes(manifest.Volumes),
			Folders:           manifest.Folders,
			Images:            manifest.Images,
			Size:              largest.snapshot.Summary.TotalBytesProcessed,
			StoppedContainers: false,
			Files:             !slices.Contains(first.snapshot.Tags, volumesOnlyTag),
			RemoteInstanceID:  remoteSnapshot.instanceID,
		}
		createErr := s.deps.DB.WithContext(ctx).Create(&entry).Error
		releaseBackups(ctx)
		if createErr != nil {
			importErr = errors.Join(importErr, createErr)
			continue
		}
		recorded++
	}
	return recorded, warnings, importErr
}

func (s *Service) addFoundCopies(ctx context.Context, dockerClient *mobyClient.Client, entry ProjectBackup, localSnapshot, remoteSnapshot foundSnapshot, size int64) (int64, []string, error) {
	interrupted := entry.Status == types.VolumeBackupStatusFailed && (entry.Error == interruptedError || (entry.LocalSnapshotID == "" && entry.RemoteSnapshotID == ""))
	if !interrupted && entry.Status != types.VolumeBackupStatusSucceeded {
		return 0, nil, nil
	}
	var warnings []string
	for index, copied := range []*foundSnapshot{&localSnapshot, &remoteSnapshot} {
		saved := []string{entry.LocalSnapshotID, entry.RemoteSnapshotID}[index]
		if copied.snapshot.ID == "" || (saved != "" && (!interrupted || saved != copied.snapshot.ID)) {
			continue
		}
		releaseBackups, holdErr := s.HoldBackups(ctx, entry.ProjectID)
		if holdErr != nil {
			return 0, nil, holdErr
		}
		_, readErr := s.readManifest(ctx, dockerClient, copied.source)
		releaseBackups(ctx)
		if readErr != nil {
			warnings = append(warnings, fmt.Sprintf("read the manifest of project backup %s: %v", entry.ID, readErr))
			*copied = foundSnapshot{}
		}
	}
	hasLocal, hasRemote := localSnapshot.snapshot.ID != "", remoteSnapshot.snapshot.ID != ""
	addLocal, addRemote := hasLocal && entry.LocalSnapshotID == "", hasRemote && entry.RemoteSnapshotID == ""
	verified := interrupted && ((hasLocal && localSnapshot.snapshot.ID == entry.LocalSnapshotID) || (hasRemote && remoteSnapshot.snapshot.ID == entry.RemoteSnapshotID))
	if !addLocal && !addRemote && !verified {
		return 0, warnings, nil
	}
	updates := map[string]any{"destination": backup.Destination(backup.DestinationOptions{Local: entry.LocalSnapshotID != "" || hasLocal, Remote: entry.RemoteSnapshotID != "" || hasRemote})}
	if addLocal {
		updates["local_snapshot_id"] = localSnapshot.snapshot.ID
	}
	if addRemote {
		updates["remote_snapshot_id"], updates["s3_destination_id"], updates["remote_instance_id"] = remoteSnapshot.snapshot.ID, remoteSnapshot.s3DestinationID, remoteSnapshot.instanceID
	}
	if interrupted {
		updates["status"], updates["error"], updates["error_code"], updates["size"] = types.VolumeBackupStatusSucceeded, "", "", size
		updates["unread"] = cmp.Or(entry.Unread, strings.Join(localSnapshot.snapshot.Unread(), ""), strings.Join(remoteSnapshot.snapshot.Unread(), ""))
	}
	filled := s.deps.DB.WithContext(ctx).Model(&ProjectBackup{}).
		Where("id = ? AND status = ? AND COALESCE(local_snapshot_id, '') = ? AND COALESCE(remote_snapshot_id, '') = ?",
			entry.ID, entry.Status, entry.LocalSnapshotID, entry.RemoteSnapshotID).
		Updates(updates)
	return filled.RowsAffected, warnings, filled.Error
}

func snapshotTag(tags []string, prefix string) string {
	for _, tag := range tags {
		if value, found := strings.CutPrefix(tag, prefix); found {
			return value
		}
	}
	return ""
}

func (s *Service) StartRestore(ctx context.Context, opts StartRestoreOptions) (string, error) {
	entry, err := s.restorable(ctx, opts.ProjectID, opts.BackupID)
	if err != nil {
		return "", err
	}
	project, err := s.deps.Project(ctx, opts.ProjectID, projectDetails)
	if err != nil {
		return "", err
	}
	lost, err := directoryLost(ctx, project.Path)
	if err != nil {
		return "", err
	}
	lost = lost && *cmp.Or(opts.Request.Files, new(entry.Files))
	if project.IsArchived && !lost {
		return "", common.ErrProjectArchived
	}
	var included []string
	for _, volume := range entry.Volumes {
		if volume.Included {
			included = append(included, volume.Key)
		}
	}
	keys, err := projects.SelectBackupVolumes(included, opts.Request.Volumes)
	if err != nil {
		return "", common.Classify(common.ErrValidation, err)
	}
	files := *cmp.Or(opts.Request.Files, new(entry.Files))
	if files && !entry.Files {
		return "", common.Classify(common.ErrValidation, errors.New("the backup does not include the project files; restore only its volumes"))
	}
	active, inUse, err := s.containerUse(ctx, cmp.Or(project.ComposeName, entry.ComposeName))
	if err != nil {
		return "", err
	}
	manifest, err := s.Manifest(ctx, opts.ProjectID, entry.ID)
	if err != nil {
		return "", err
	}
	var targets []types.ProjectBackupRestoreVolume
	var folderKeys []string
	var create []mobyClient.VolumeCreateOptions
	if lost {
		targets = formerTargets(entry.Volumes, keys, inUse)
	} else {
		if targets, err = restoreTargets(project, entry.Volumes, keys); err != nil {
			return "", err
		}
		if folderKeys, err = s.checkFolders(ctx, project, manifest, files, opts.Request); err != nil {
			return "", err
		}
		if !files && len(keys) == 0 && len(folderKeys) == 0 {
			return "", common.Classify(common.ErrValidation, errors.New("select the project files, or at least one volume or folder to restore"))
		}
		if create, err = s.missingVolumes(ctx, project, manifest, targets); err != nil {
			return "", err
		}
	}
	left, err := s.lastRestore(ctx, project.ID, cmp.Or(project.ComposeName, entry.ComposeName))
	if err != nil {
		return "", err
	}
	now := time.Now()
	undo, since, err := s.undoing(ctx, entry, &left, now)
	if err != nil {
		return "", err
	}
	// A project that a failed restore left stopped is to run again.
	redeploy := cmp.Or(opts.Request.Redeploy, kit.Ternary(left.DownSince != nil, new(true), nil))
	if lost {
		redeploy = new(*cmp.Or(redeploy, new(true)) && !project.IsArchived)
	}
	p := restorePlan{
		RestoreState: backup.RestoreState{Redeploy: redeploy, Create: create, MayStop: len(active) > 0},
		ID:           uuid.New().String(),
		BackupID:     entry.ID,
		ProjectID:    project.ID,
		Volumes:      targets,
		FolderKeys:   folderKeys,
		Files:        files,
		// A backup without the files, as before an update of a project that shares its folder, still tells the versions.
		WithVersions: *cmp.Or(opts.Request.Versions, new(files || !entry.Files)),
		Lost:         lost,
	}
	if permErr := common.Classify(common.ErrForbidden, middleware.RequireResourcePermissions(ctx, opts.EnvironmentID, authz.ResourceTypeProject, opts.ProjectID, p.extraPermissions())); permErr != nil {
		return "", permErr
	}
	requester := backup.NewResourceRequester(ctx, opts.User, opts.EnvironmentID, authz.PermProjectsRestore, authz.ResourceTypeProject, opts.ProjectID)
	if authorizeErr := s.deps.Engine.Authorize(ctx, requester); authorizeErr != nil {
		return "", authorizeErr
	}
	keysToAdmit := admissions(p.ProjectID, p.volumeNames())
	leases, err := s.admit(ctx, keysToAdmit, "")
	if err != nil {
		return "", err
	}
	releaseHeld := s.hold(keysToAdmit, p.ID, leases)
	s.noteRestore(ctx, project.ID, types.ProjectRestoreStatus{
		BackedUpAt: entry.CreatedAt,
		StartedAt:  now,
		Since:      since,
		DownSince:  left.DownSince,
		BackupID:   entry.ID,
		Status:     types.VolumeBackupStatusRunning,
		Undo:       undo,
		Unsettled:  left.Unsettled,
		Lost:       lost,
	})
	activityID, err := s.flow.Submit(ctx, s.restores, restoreRun{Requester: requester, User: opts.User, Plan: p}, activity.StartRequest{
		EnvironmentID: opts.EnvironmentID, ResourceType: new("project"), ResourceID: new(project.ID), ResourceName: new(project.Name), StartedBy: &opts.User,
		Step: "Restoring backup", LatestMessage: "Restoring project backup",
		Metadata: database.JSON{"action": backup.ProjectRestoreAction, "backupId": entry.ID},
	})
	if err != nil {
		s.endRestore(ctx, project.ID, err)
		releaseHeld(ctx)
		return "", err
	}
	go func() {
		background := context.WithoutCancel(ctx)
		_, _ = s.flow.Wait(background, s.restores, activityID)
		releaseHeld(background)
	}()
	return activityID, nil
}

// undoing tells whether going back to a backup undoes the latest restore, and since when a safety backup holds what is
// still to undo.
func (s *Service) undoing(ctx context.Context, entry *ProjectBackup, left *types.ProjectRestoreStatus, now time.Time) (bool, time.Time, error) {
	since := kit.Ternary(left.Unsettled, left.Since, now)
	if entry.Trigger != types.VolumeBackupTriggerSafety {
		return false, since, nil
	}
	var safety []ProjectBackup
	if err := s.deps.DB.WithContext(ctx).
		Where("project_id = ? AND status = ? AND trigger = ?", entry.ProjectID, types.VolumeBackupStatusSucceeded, types.VolumeBackupTriggerSafety).
		Order("created_at DESC").Find(&safety).Error; err != nil {
		return false, since, fmt.Errorf("failed to load the project's safety backups: %w", err)
	}
	safety = slices.DeleteFunc(safety, func(taken ProjectBackup) bool { return !undoes(&taken, left, now) })
	if len(safety) == 0 {
		return false, since, nil
	}
	next := nextUndo(safety)
	if safety[next].ID != entry.ID {
		return false, since, nil
	}
	// Older ones hold what a failed restore before that one had changed.
	return true, kit.Ternary(next == len(safety)-1, entry.CreatedAt, left.Since), nil
}

// checkFolders returns the keys of the folders to restore, once sure that nothing else is writing to them.
func (s *Service) checkFolders(
	ctx context.Context, project types.Project, manifest types.ProjectManifest, files bool, request types.RestoreProjectBackupRequest,
) ([]string, error) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	root := hostFolder(ctx, dockerClient, project.Path)
	keys, err := chosenFolders(manifest, project, root, files, request)
	if err != nil {
		return nil, err
	}
	written, _, err := restoredFolders(manifest, root, keys)
	if err != nil {
		return nil, err
	}
	return keys, s.foldersFree(ctx, cmp.Or(project.ComposeName, manifest.Project.ComposeName), written)
}

func (s *Service) foldersFree(ctx context.Context, composeName string, folders []types.ProjectFolder) error {
	if len(folders) == 0 {
		return nil
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	running, err := volumes.ListRunningContainers(ctx, dockerClient)
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if writers := otherWriters(folder.Path, composeName, running); len(writers) > 0 {
			return common.Classify(common.ErrConflict, &types.FieldError{
				Field: folderObstacle, Value: kit.Ternary(restricted(ctx), "", strings.Join(writers, ", ")),
				Err: fmt.Errorf("another running app also uses folder %s; stop it before restoring", folder.Path),
			})
		}
	}
	return nil
}

func restoreTargets(project types.Project, captured []types.ProjectBackupVolume, keys []string) ([]types.ProjectBackupRestoreVolume, error) {
	classified := projects.ClassifyProjectVolumes(project)
	targets := make([]types.ProjectBackupRestoreVolume, 0, len(keys))
	for _, key := range keys {
		source := slices.IndexFunc(captured, func(volume types.ProjectBackupVolume) bool { return volume.Key == key && volume.Included })
		current := slices.IndexFunc(classified, func(volume types.ProjectVolume) bool { return volume.Key == key })
		switch {
		case source < 0:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("the backup does not include the data of volume %s", key))
		case current < 0:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("project %s no longer has volume %s", project.Name, key))
		case !classified[current].Included:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("volume %s now keeps its data outside Docker (%s), so it cannot be restored", key, classified[current].Kind))
		}
		targets = append(targets, types.ProjectBackupRestoreVolume{Key: key, Snapshot: captured[source].Name, Name: classified[current].Name})
	}
	return targets, nil
}

func (p restorePlan) extraPermissions() []string {
	permissions := slices.Concat(
		kit.Ternary(p.Files, []string{authz.PermProjectsUpdate}, nil),
		kit.Ternary(len(p.Create) > 0 || p.Lost && len(p.Volumes) > 0, []string{authz.PermVolumesCreate}, nil),
	)
	switch {
	case p.MayStop:
		return append(permissions, policies.StopPermissions...)
	case kit.FromPtr(p.Redeploy):
		return append(permissions, authz.PermProjectsDeploy)
	}
	return permissions
}

func (p restorePlan) volumeNames() []string {
	names := make([]string, 0, len(p.Volumes))
	for _, volume := range p.Volumes {
		names = append(names, volume.Name)
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

func (p restorePlan) safetyVolumes() []types.ProjectBackupRestoreVolume {
	existing := make([]types.ProjectBackupRestoreVolume, 0, len(p.Volumes))
	for _, volume := range p.Volumes {
		if !slices.ContainsFunc(p.Create, func(created mobyClient.VolumeCreateOptions) bool { return created.Name == volume.Name }) {
			existing = append(existing, types.ProjectBackupRestoreVolume{Key: volume.Key, Snapshot: volume.Name, Name: volume.Name})
		}
	}
	return existing
}

func (s *Service) runRestore(ctx context.Context, t flow.Task) (any, error) {
	var input restoreRun
	if err := t.Payload(&input); err != nil {
		return nil, err
	}
	outcome, err := s.restore(ctx, t, input)
	s.endRestore(ctx, input.Plan.ProjectID, err)
	return outcome, err
}

func (s *Service) restore(ctx context.Context, t flow.Task, input restoreRun) (any, error) {
	if t.Recovered() {
		return nil, s.recoverRestore(ctx, input, t.ActivityID())
	}
	unlock, err := s.lockRestore(ctx, input.Plan)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if input.Plan.Lost {
		if lostErr := s.restoreLost(ctx, input, t.ActivityID()); lostErr != nil {
			return nil, lostErr
		}
		return types.SchedulerOutcome{Status: types.RunStatusSucceeded, Message: "Project brought back from its backup"}, nil
	}
	p, err := s.prepareRestore(ctx, input, func(ctx context.Context, message string) { s.report(ctx, t.ActivityID(), message) })
	if err != nil {
		return nil, err
	}
	if authorizeErr := s.authorize(ctx, input.Requester, append([]string{input.Requester.Permission}, p.extraPermissions()...)...); authorizeErr != nil {
		return nil, authorizeErr
	}
	if recordErr := s.record(ctx, p.ID, p); recordErr != nil {
		return nil, recordErr
	}
	if applyErr := s.restoreSteps(input, t.ActivityID(), p).Apply(ctx, p.RestoreState); applyErr != nil {
		return nil, applyErr
	}
	s.noteVersions(ctx, p)
	return types.SchedulerOutcome{Status: types.RunStatusSucceeded, Message: "Project backup restored successfully"}, nil
}

func (s *Service) recoverRestore(ctx context.Context, input restoreRun, activityID string) error {
	previous, _ := jobcontext.Run(ctx)
	index := slices.IndexFunc(previous.Outcome.Targets, func(target types.TargetOutcome) bool {
		return target.ID == input.Plan.ID && len(target.RecoveryData) > 0
	})
	if index < 0 {
		return errRestoreInterrupted
	}
	var settled int64
	if err := s.deps.DB.WithContext(ctx).Table("activities").Where("id = ? AND status = ?", activityID, types.ActivityStatusFailed).Count(&settled).Error; err != nil {
		return err
	}
	if settled > 0 {
		return errors.New("the restore was interrupted by a system restore; the project was left as it is")
	}
	var recorded restorePlan
	if err := json.Unmarshal(previous.Outcome.Targets[index].RecoveryData, &recorded); err != nil {
		return err
	}
	if recorded.Returned {
		return notStarted(errRestoreInterrupted)
	}
	unlock, err := s.lockRestore(ctx, recorded)
	if errors.Is(err, common.ErrConflict) {
		return fmt.Errorf("%w: %w", actor.ErrJobRejected, err)
	}
	if err != nil {
		return err
	}
	defer unlock()
	return s.restoreSteps(input, activityID, recorded).Rollback(ctx, recorded.RestoreState, &codedError{
		code: types.ProjectBackupErrorInterrupted, error: errors.New("the restore was interrupted by a restart"),
	})
}

func (s *Service) lockRestore(ctx context.Context, p restorePlan) (func(), error) {
	leases, err := s.admit(ctx, admissions(p.ProjectID, p.volumeNames()), p.ID)
	if err != nil {
		return nil, err
	}
	unlockProject, err := s.deps.LockProject(ctx, "restore project", p.ProjectID)
	if err != nil {
		release(context.WithoutCancel(ctx), leases)
		return nil, err
	}
	project, err := s.deps.Project(ctx, p.ProjectID, projectDetails)
	if err != nil {
		unlockProject()
		release(context.WithoutCancel(ctx), leases)
		return nil, err
	}
	locked := append(p.volumeNames(), plan{Volumes: projects.ClassifyProjectVolumes(project)}.mountedVolumeNames()...)
	unlockVolumes, err := s.deps.LockVolumes(ctx, slices.Compact(slices.Sorted(slices.Values(locked))))
	if err != nil {
		unlockProject()
		release(context.WithoutCancel(ctx), leases)
		return nil, err
	}
	return func() {
		unlockVolumes()
		unlockProject()
		release(context.WithoutCancel(ctx), leases)
	}, nil
}

func (s *Service) prepareRestore(ctx context.Context, input restoreRun, report func(context.Context, string)) (restorePlan, error) {
	p := input.Plan
	entry, err := s.restorable(ctx, p.ProjectID, p.BackupID)
	if err != nil {
		return restorePlan{}, err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return restorePlan{}, err
	}
	source, manifest, err := s.open(ctx, dockerClient, entry)
	if err != nil {
		return restorePlan{}, err
	}
	project, err := s.deps.Project(ctx, p.ProjectID, projectDetails)
	if err != nil {
		return restorePlan{}, err
	}
	if project.IsArchived && !p.Lost {
		return restorePlan{}, common.ErrProjectArchived
	}
	composeName := cmp.Or(project.ComposeName, kit.Ternary(len(p.Volumes) == 0, manifest.Project.ComposeName, ""))
	if composeName == "" {
		return restorePlan{}, common.Classify(common.ErrValidation, fmt.Errorf("the compose files of project %s cannot be loaded; fix them before restoring it", project.Name))
	}
	keys := make([]string, 0, len(p.Volumes))
	for _, volume := range p.Volumes {
		keys = append(keys, volume.Key)
	}
	targets, err := restoreTargets(project, backupVolumes(manifest.Volumes), keys)
	if err != nil {
		return restorePlan{}, err
	}
	if !slices.Equal(targets, p.Volumes) {
		return restorePlan{}, common.Classify(common.ErrConflict, fmt.Errorf("the volumes of project %s changed after the restore was requested; start it again", project.Name))
	}
	if checkErr := s.checkInPlace(ctx, project, p.Files); checkErr != nil {
		return restorePlan{}, checkErr
	}
	active, inUse, err := s.containerUse(ctx, composeName)
	if err != nil {
		return restorePlan{}, err
	}
	if freeErr := volumesFree(project.Name, p.volumeNames(), inUse); freeErr != nil {
		return restorePlan{}, freeErr
	}
	create, err := s.missingVolumes(ctx, project, manifest, targets)
	if err != nil {
		return restorePlan{}, err
	}
	if len(active) > 0 && !p.MayStop {
		return restorePlan{}, common.Classify(common.ErrConflict, fmt.Errorf("project %s started after the restore was requested; start the restore again", project.Name))
	}
	var bringBack versionPlan
	if p.WithVersions {
		if bringBack, err = s.settleVersions(ctx, project, manifest.Images, input.User, report); err != nil {
			return restorePlan{}, err
		}
	}
	return s.settleRestore(ctx, dockerClient, project, source, manifest, restorePlan{
		RestoreState: backup.RestoreState{Redeploy: p.Redeploy, Create: create, MayStop: p.MayStop, Running: len(active) > 0},
		ID:           p.ID,
		BackupID:     p.BackupID,
		ProjectID:    p.ProjectID,
		ProjectPath:  kit.Ternary(p.Files, project.Path, ""),
		ComposeName:  composeName,
		Volumes:      targets,
		FolderKeys:   p.FolderKeys,
		Versions:     bringBack,
		Files:        p.Files,
		WithVersions: p.WithVersions,
	})
}

// settleRestore works out which folders the restore writes and which it leaves alone, and makes sure the safety backup
// can take a copy of the first ones. It looks at the server while the project still runs.
func (s *Service) settleRestore(
	ctx context.Context, dockerClient *mobyClient.Client, project types.Project, source snapshotSource, manifest types.ProjectManifest, p restorePlan,
) (restorePlan, error) {
	root := hostFolder(ctx, dockerClient, project.Path)
	written, untouched, err := restoredFolders(manifest, root, p.FolderKeys)
	if err != nil {
		return restorePlan{}, err
	}
	if freeErr := s.foldersFree(ctx, p.ComposeName, written); freeErr != nil {
		return restorePlan{}, freeErr
	}
	safety, err := s.safetyPlan(ctx, project, p)
	if err != nil {
		return restorePlan{}, err
	}
	var opened []place
	if p.Files {
		opened = append(opened, place{Path: root, Target: projectPart})
	}
	for _, folder := range written {
		opened = append(opened, place{Path: folder.Path, Target: path.Join(foldersPart, folder.Key)})
	}
	for _, folder := range projectFolders(project, root, nil) {
		at := comesAlong(folder, opened, untouched)
		index := slices.IndexFunc(manifest.Folders, func(kept types.ProjectFolder) bool { return kept.Key == folder.Key })
		along := at != "" && index >= 0 && manifest.Folders[index].Included && !manifest.Folders[index].Apart
		if at != "" && index < 0 {
			// The backup may hold the folder without naming it, or be older than it. The folder then stays as it is, as a
			// restore deletes what its backup does not hold.
			if along, err = s.deps.Engine.SnapshotHolds(ctx, dockerClient, source.repository, source.password, source.id, at); err != nil {
				return restorePlan{}, err
			}
		}
		if along {
			safety.Keep[folder.Path] = false
		}
	}
	for _, folder := range written {
		safety.Keep[folder.Path] = true
	}
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return restorePlan{}, err
	}
	safety, err = s.settle(ctx, dockerClient, image, project, safety)
	if err != nil {
		return restorePlan{}, err
	}
	for _, folder := range safety.Folders {
		_, keep := safety.Keep[folder.Path]
		switch {
		case folder.Included || folder.File || folder.Skipped == types.ProjectBackupSkipMissing:
		case keep:
			return restorePlan{}, common.Classify(common.ErrValidation, fmt.Errorf("folder %s holds data of Docker or of Nestor itself, so it cannot be restored", folder.Path))
		default:
			untouched = append(untouched, folder.Path)
		}
	}
	return restorePlan{
		RestoreState: p.RestoreState,
		ID:           p.ID,
		BackupID:     p.BackupID,
		ProjectID:    p.ProjectID,
		ProjectPath:  p.ProjectPath,
		ComposeName:  p.ComposeName,
		Volumes:      p.Volumes,
		FolderKeys:   p.FolderKeys,
		Folders:      written,
		Untouched:    slices.Compact(slices.Sorted(slices.Values(untouched))),
		Current:      safety.Folders,
		Root:         root,
		Versions:     p.Versions,
		Needed:       safety.Needed,
		Files:        p.Files,
		WithVersions: p.WithVersions,
	}, nil
}

// comesAlong returns where a backup would hold a folder with the one a restore opens around it, or nothing when the restore
// does not reach that folder.
func comesAlong(folder types.ProjectFolder, opened []place, untouched []string) string {
	holders := slices.Clone(untouched)
	for _, written := range opened {
		holders = append(holders, written.Path)
	}
	holder := closest(holders, folder.Path) - len(untouched)
	if holder < 0 {
		return ""
	}
	at, _ := projects.FolderWithin(opened[holder].Path, folder.Path)
	return path.Join(opened[holder].Target, at)
}

// safetyPlan covers the volumes a restore replaces; its folders are settled apart.
func (s *Service) safetyPlan(ctx context.Context, project types.Project, p restorePlan) (plan, error) {
	existing := make([]string, 0, len(p.Volumes))
	for _, target := range p.safetyVolumes() {
		existing = append(existing, target.Key)
	}
	captured, err := s.inspectVolumes(ctx, project, existing, false)
	if err != nil {
		return plan{}, err
	}
	return plan{
		ProjectID:    project.ID,
		Volumes:      captured,
		LocalEnabled: true,
		Files:        p.Files,
		settled:      settled{Safety: true, Keep: map[string]bool{}},
	}, nil
}

// safetyFolders returns the folders the safety backup holds on their own.
func (p restorePlan) safetyFolders() []types.ProjectFolder {
	return slices.DeleteFunc(apartFolders(p.Current), func(folder types.ProjectFolder) bool {
		return !slices.ContainsFunc(p.Folders, func(written types.ProjectFolder) bool { return written.Key == folder.Key })
	})
}

func (s *Service) checkInPlace(ctx context.Context, project types.Project, files bool) error {
	runsArcane, err := s.deps.RunsArcane(ctx, project.ID)
	if err != nil {
		return err
	}
	if runsArcane {
		return common.Classify(common.ErrValidation, &types.FieldError{
			Field: "nestor", Err: fmt.Errorf("project %s runs Arcane itself, so it cannot be restored in place; restore it as a new project instead", project.Name),
		})
	}
	found, err := s.deps.ProjectContainers(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	for _, c := range found {
		if c.State == mobyContainer.StatePaused {
			name := docker.ContainerNameFromNames(c.Names)
			return common.Classify(common.ErrConflict, &types.FieldError{
				Field: "paused", Value: name, Err: fmt.Errorf("container %s of project %s is paused; unpause or stop it before restoring", name, project.Name),
			})
		}
	}
	if !files {
		return nil
	}
	gitOpsOwned, err := s.deps.GitOpsOwned(ctx, project.ID)
	if err != nil {
		return err
	}
	if gitOpsOwned {
		return common.Classify(common.ErrValidation, fmt.Errorf(
			"a GitOps sync manages files of project %s, so they cannot be restored in place; restore only its volumes, or restore it as a new project", project.Name,
		))
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	mounts, err := projectSourceMounts(ctx, dockerClient, backup.SourceMountOptions{ContainerPath: project.Path, Target: "/project", Writable: true})
	if err != nil {
		return err
	}
	if len(mounts) > 1 {
		return common.Classify(common.ErrValidation, fmt.Errorf(
			"the folder of project %s holds other mounts in the Arcane container (%s), so its files cannot be restored in place; restore it as a new project instead",
			project.Name, strings.Join(nestedTargets(mounts), ", "),
		))
	}
	return s.deps.SoleDirectory(ctx, project)
}

func volumesFree(projectName string, names []string, inUse map[string]bool) error {
	for _, name := range names {
		if inUse[name] {
			return common.Classify(common.ErrConflict, &types.FieldError{
				Field: "volume", Value: name, Err: fmt.Errorf("volume %s is mounted by a running container outside project %s; stop it before restoring", name, projectName),
			})
		}
	}
	return nil
}

func (s *Service) missingVolumes(ctx context.Context, project types.Project, manifest types.ProjectManifest, targets []types.ProjectBackupRestoreVolume) ([]mobyClient.VolumeCreateOptions, error) {
	resolved, _, err := projects.ResolveProjectVolumes(ctx, projects.ResolveProjectVolumesOptions{
		Project:     project,
		Inspect:     s.deps.Volume,
		BackupStore: s.deps.BackupStore(ctx),
	})
	if err != nil {
		return nil, err
	}
	var create []mobyClient.VolumeCreateOptions
	for _, target := range targets {
		current := resolved[slices.IndexFunc(resolved, func(volume types.ProjectVolume) bool { return volume.Key == target.Key })]
		switch {
		case slices.ContainsFunc(create, func(options mobyClient.VolumeCreateOptions) bool { return options.Name == target.Name }):
			continue
		case !current.Missing && !current.Included:
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("volume %s now keeps its data outside Docker, so it cannot be restored", target.Name))
		case !current.Missing:
			continue
		}
		recorded := slices.IndexFunc(manifest.Volumes, func(volume types.ProjectVolume) bool { return volume.Key == target.Key })
		options, optionsErr := projects.ComposeVolumeTargetCreateOptions(target.Name, projects.NewComposeVolumeTarget(project.ComposeName, current, manifest.Volumes[recorded].DockerLabels))
		if optionsErr != nil {
			return nil, optionsErr
		}
		create = append(create, options)
	}
	return create, nil
}

func (s *Service) report(ctx context.Context, activityID, message string) {
	activity.AppendOrWarn(ctx, s.deps.Activities, activityID, activity.AppendMessageRequest{Level: types.ActivityMessageLevelInfo, Message: message})
}

func (s *Service) restoreSteps(input restoreRun, activityID string, p restorePlan) backup.RestoreSteps {
	report := func(ctx context.Context, message string) { s.report(ctx, activityID, message) }
	// The project starts with the versions it had until the backup is written.
	images := p.Versions.images(false)
	return backup.RestoreSteps{
		Docker:       s.deps.Docker,
		DeleteVolume: s.deps.DeleteVolume,
		User:         input.User,
		Report:       report,
		Record: func(ctx context.Context, state backup.RestoreState) error {
			p.RestoreState = state
			return s.record(ctx, p.ID, p)
		},
		Hold: s.deps.Repository.HoldLocal,
		Stop: func(ctx context.Context, state backup.RestoreState) error {
			active, _, err := s.containerUse(ctx, p.ComposeName)
			switch {
			case err != nil || len(active) == 0:
				return err
			case !state.MayStop:
				return common.Classify(common.ErrConflict, fmt.Errorf("container %s was started during the restore", docker.ContainerNameFromNames(active[0].Names)))
			}
			return backup.ProjectStop{
				Docker:    s.deps.Docker,
				Stop:      s.deps.StopProject,
				User:      input.User,
				ProjectID: p.ProjectID,
				Compose:   p.ComposeName,
				Active:    active,
			}.Run(ctx)
		},
		Deploy: func(ctx context.Context) error {
			return s.deps.Deploy(ctx, p.ProjectID, input.User, pinned(images))
		},
		Safety: func(ctx context.Context) (string, error) { return s.safetyBackup(ctx, p) },
		InUse: func(ctx context.Context) error {
			active, inUse, err := s.containerUse(ctx, p.ComposeName)
			switch {
			case err != nil:
				return err
			case len(active) > 0:
				return common.Classify(common.ErrConflict, fmt.Errorf("container %s was started during the safety backup", docker.ContainerNameFromNames(active[0].Names)))
			}
			if freeErr := volumesFree(p.ComposeName, p.volumeNames(), inUse); freeErr != nil {
				return freeErr
			}
			return s.foldersFree(ctx, p.ComposeName, p.Folders)
		},
		Write: func(ctx context.Context, safetyID string) error {
			wanted := types.ProjectBackupRestore{
				ProjectID: p.ProjectID, BackupID: p.BackupID, ProjectPath: p.ProjectPath, Volumes: p.Volumes, Folders: p.Folders, Untouched: p.Untouched, Report: report,
			}
			if safetyID != "" {
				wanted.BackupID, wanted.Volumes, wanted.Folders = safetyID, p.safetyVolumes(), p.safetyFolders()
			}
			if err := s.RestoreTo(ctx, wanted); err != nil {
				return err
			}
			switch {
			case safetyID == "":
				if err := s.nameInFiles(ctx, p.ProjectID, p.Versions.Former); err != nil {
					return err
				}
			case !p.Files:
				// The safety backup does not hold the files, as the restore changes nothing else in them.
				if err := s.nameInFiles(ctx, p.ProjectID, p.Versions.Named); err != nil {
					return err
				}
			}
			images = p.Versions.images(safetyID == "")
			if err := s.name(ctx, images); err != nil || p.Running || len(images) == 0 {
				return err
			}
			// The containers of a stopped project would start with the images they were made from.
			containers, err := s.containersOf(ctx, p.ComposeName)
			if err != nil || len(containers) == 0 {
				return err
			}
			return s.deps.Recreate(ctx, p.ProjectID)
		},
		Written: nil,
		Verify:  func(ctx context.Context) error { return s.verifyRestore(ctx, p) },
		Discard: nil,
	}
}

func (s *Service) safetyBackup(ctx context.Context, p restorePlan) (string, error) {
	project, err := s.deps.Project(ctx, p.ProjectID, projectDetails)
	if err != nil {
		return "", err
	}
	settledPlan, err := s.safetyPlan(ctx, project, p)
	if err != nil {
		return "", err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return "", err
	}
	safety := plan{
		BackupID: uuid.New().String(), ProjectID: project.ID, Volumes: settledPlan.Volumes, LocalEnabled: true, Files: p.Files,
		settled: settled{Root: p.Root, Folders: p.Current, Captured: backupVolumes(settledPlan.Volumes), Needed: p.Needed, Safety: true, Settled: true},
	}
	project.ComposeName = cmp.Or(project.ComposeName, p.ComposeName)
	entry := started(project, safety, types.VolumeBackupTriggerSafety, "")
	if createErr := s.deps.DB.WithContext(ctx).Create(entry).Error; createErr != nil {
		return "", fmt.Errorf("failed to save the safety backup: %w", createErr)
	}
	err = s.deps.Repository.WriteRunSnapshots(ctx, dockerClient, snapshotRun(entry, safety), backup.SnapshotWrite{
		Capture: func(ctx context.Context, repository backup.Repository, password string) (backup.Snapshot, error) {
			snapshot, captureErr := s.snapshot(ctx, entry, safety, nil, repository, password)
			// The restore would delete what this copy misses.
			return snapshot, errors.Join(captureErr, unread(snapshot.Unread))
		},
		Save: s.saveSnapshots(entry),
	})
	if completeErr := s.complete(ctx, entry, err, false); completeErr != nil {
		return "", completeErr
	}
	return entry.ID, nil
}

func (s *Service) verifyRestore(ctx context.Context, p restorePlan) error {
	if p.ProjectPath == "" {
		return nil
	}
	project, err := s.deps.Project(ctx, p.ProjectID, projectDetails)
	if err != nil {
		return err
	}
	if project.ComposeName != p.ComposeName {
		if rewriteErr := s.deps.RewriteComposeName(ctx, p.ProjectID, p.ComposeName); rewriteErr != nil {
			return fmt.Errorf("set the Compose project name %s in the restored files: %w", p.ComposeName, rewriteErr)
		}
		if project, err = s.deps.Project(ctx, p.ProjectID, projectDetails); err != nil {
			return err
		}
	}
	if project.ComposeName != p.ComposeName {
		return common.Classify(common.ErrConflict, fmt.Errorf(
			"the restored files name the Compose project %q instead of %q, and it could not be changed back; restore the backup as a new project instead",
			project.ComposeName, p.ComposeName,
		))
	}
	classified := projects.ClassifyProjectVolumes(project)
	for _, target := range p.Volumes {
		if !slices.ContainsFunc(classified, func(volume types.ProjectVolume) bool { return volume.Key == target.Key && volume.Name == target.Name }) {
			return common.Classify(common.ErrConflict, fmt.Errorf(
				"the restored compose files no longer name volume %s %s, so the project would not use its restored data; restore the backup as a new project instead",
				target.Key, target.Name,
			))
		}
	}
	return nil
}

func (s *Service) Manifest(ctx context.Context, projectID, backupID string) (types.ProjectManifest, error) {
	entry, err := s.restorable(ctx, projectID, backupID)
	if err != nil {
		return types.ProjectManifest{}, err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return types.ProjectManifest{}, err
	}
	_, manifest, err := s.open(ctx, dockerClient, entry)
	return manifest, err
}

func (s *Service) RestoreTo(ctx context.Context, opts types.ProjectBackupRestore) error {
	if opts.ProjectPath == "" && len(opts.Volumes) == 0 && len(opts.Folders) == 0 {
		return nil
	}
	if opts.LockVolumes {
		names := restorePlan{Volumes: opts.Volumes}.volumeNames()
		leases, admitErr := s.admit(ctx, volumeAdmissions(names), "restore-to:"+opts.BackupID)
		if admitErr != nil {
			return admitErr
		}
		defer release(context.WithoutCancel(ctx), leases)
		unlock, lockErr := s.deps.LockVolumes(ctx, names)
		if lockErr != nil {
			return lockErr
		}
		defer unlock()
	}
	entry, err := s.restorable(ctx, opts.ProjectID, opts.BackupID)
	if err != nil {
		return err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	source, manifest, err := s.open(ctx, dockerClient, entry)
	if err != nil {
		return err
	}
	envPath := filepath.Join(opts.ProjectPath, projects.EffectiveEnvFileName)
	var projectMounts []mobyMount.Mount
	var liveEnv string
	var liveErr error
	if opts.ProjectPath != "" {
		liveEnv, liveErr = filepath.EvalSymlinks(envPath)
		projectMounts, err = projectSourceMounts(ctx, dockerClient, backup.SourceMountOptions{ContainerPath: opts.ProjectPath, Target: path.Join(backup.RestoreRoot, projectPart), Writable: true})
		if err != nil {
			return err
		}
		if len(projectMounts) > 1 {
			return common.Classify(common.ErrValidation, fmt.Errorf("the project folder holds other mounts in the Arcane container (%s); its files were not restored",
				strings.Join(nestedTargets(projectMounts), ", ")))
		}
	}
	parts := make([]backup.RestorePart, 0, len(opts.Volumes))
	for _, volume := range opts.Volumes {
		parts = append(parts, backup.RestorePart{Key: volume.Key, Snapshot: volume.Snapshot, Target: volume.Name})
	}
	var opened []place
	if opts.ProjectPath != "" {
		opened = append(opened, place{Path: hostFolder(ctx, dockerClient, opts.ProjectPath), Target: path.Join(backup.RestoreRoot, projectPart)})
	}
	write := func(ctx context.Context, folders []types.ProjectFolder, stage string) error {
		var left []string
		for _, folder := range apartFolders(manifest.Folders) {
			if !slices.ContainsFunc(folders, func(written types.ProjectFolder) bool { return written.Key == folder.Key }) {
				left = append(left, path.Join(foldersPart, folder.Key))
			}
		}
		written := staged(folders, stage)
		if fileErr := s.createFiles(ctx, dockerClient, written); fileErr != nil {
			return fileErr
		}
		target, options, layoutErr := backup.RestoreLayout(backup.RestoreContents{
			Project:  projectMounts,
			Folders:  slices.Concat(apartMounts(backup.RestoreRoot, written, true), masks(backup.RestoreRoot, opened, folders, opts.Untouched)),
			Parts:    parts,
			Captured: plan{Volumes: manifest.Volumes}.volumeNames(),
			LeftOut:  left,
		})
		if layoutErr != nil {
			return layoutErr
		}
		return s.deps.Engine.RestoreSnapshot(ctx, dockerClient, source.repository, source.password, source.id, target, options)
	}
	if opts.OwnEnv && len(opened) > 0 {
		err = s.fillVacant(ctx, dockerClient, manifest, opened[0].Path, opts, write)
	} else {
		err = write(ctx, opts.Folders, "")
	}
	if err != nil {
		return fmt.Errorf("failed to restore the project snapshot: %w", err)
	}
	if opts.OwnEnv && opts.ProjectPath != "" {
		if linkErr := projects.OwnLinks(ctx, opts.ProjectPath, manifest.ProjectDirs, opts.Report); linkErr != nil {
			return linkErr
		}
	}
	if opts.ProjectPath == "" || !manifest.ExternalEnv {
		return nil
	}
	env, err := s.deps.Engine.ReadSnapshotTextFile(ctx, dockerClient, source.repository, source.password, source.id, path.Join("meta", envName))
	if err != nil {
		return fmt.Errorf("read the .env file the backup stored: %w", err)
	}
	projectsRoot, err := s.deps.ProjectRoot(ctx, opts.ProjectPath)
	if err != nil {
		return err
	}
	if opts.OwnEnv {
		return s.restoreEnv(ctx, projectsRoot, opts, "", env)
	}
	restoredEnv, err := filepath.EvalSymlinks(envPath)
	if errors.Is(err, fs.ErrNotExist) {
		return s.restoreEnv(ctx, projectsRoot, types.ProjectBackupRestore{ProjectPath: opts.ProjectPath, OwnEnv: true}, "", env)
	}
	if err != nil {
		return fmt.Errorf("resolve the restored .env file: %w", err)
	}
	if entry.Trigger != types.VolumeBackupTriggerSafety && (liveErr != nil || liveEnv != restoredEnv) {
		return common.Classify(common.ErrConflict, fmt.Errorf("the backup's .env links to %s, not to the project's current .env file, so its contents were not restored", restoredEnv))
	}
	return s.restoreEnv(ctx, projectsRoot, opts, restoredEnv, env)
}

func (s *Service) restoreEnv(ctx context.Context, projectsRoot string, opts types.ProjectBackupRestore, file, content string) error {
	if opts.OwnEnv {
		if err := projects.RemoveProjectFile(ctx, projectsRoot, opts.ProjectPath, projects.EffectiveEnvFileName); err != nil {
			return err
		}
		if err := (acfs.Root{Path: opts.ProjectPath}).Write(ctx, "/"+projects.EffectiveEnvFileName, []byte(content), acfs.WriteOptions{Mode: 0o600}); err != nil {
			return fmt.Errorf("restore the .env file the backup stored: %w", err)
		}
		return nil
	}
	shared, err := s.sharesEnv(ctx, opts.ProjectID, file)
	if err != nil {
		return err
	}
	if shared {
		opts.Report(ctx, fmt.Sprintf("The .env file %s was left as it is, since another project uses it too; only the link to it was restored", file))
		return nil
	}
	if err = projects.WriteProjectFile(ctx, projectsRoot, opts.ProjectPath, projects.EffectiveEnvFileName, content); err != nil {
		return fmt.Errorf("restore the .env file the backup stored: %w", err)
	}
	return nil
}

func (s *Service) sharesEnv(ctx context.Context, projectID, file string) (bool, error) {
	all, err := s.deps.Projects(ctx)
	if err != nil {
		return false, err
	}
	for _, other := range all {
		if other.ID == projectID {
			continue
		}
		target, resolveErr := filepath.EvalSymlinks(filepath.Join(other.Path, projects.EffectiveEnvFileName))
		if resolveErr == nil && target == file {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) restorable(ctx context.Context, projectID, backupID string) (*ProjectBackup, error) {
	entry, err := s.load(ctx, backupID)
	if err != nil {
		return nil, err
	}
	switch {
	case entry.ProjectID != projectID:
		return nil, common.Classify(common.ErrNotFound, errors.New("project backup not found"))
	case entry.Status != types.VolumeBackupStatusSucceeded || (entry.LocalSnapshotID == "" && entry.RemoteSnapshotID == ""):
		return nil, common.Classify(common.ErrValidation, errors.New("only a backup that succeeded can be restored"))
	}
	return entry, nil
}

func (s *Service) open(ctx context.Context, dockerClient *mobyClient.Client, entry *ProjectBackup) (snapshotSource, types.ProjectManifest, error) {
	var errs []error
	for _, remote := range []bool{false, true} {
		id := kit.Ternary(remote, entry.RemoteSnapshotID, entry.LocalSnapshotID)
		if id == "" {
			continue
		}
		repository, err := s.repository(ctx, dockerClient, entry, remote)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		password, err := s.deps.Repository.RepositoryPassword(ctx, dockerClient, repository, backup.PasswordOptions{ReadOnly: remote && entry.RemoteInstanceID != ""})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		source := snapshotSource{repository: repository, password: password, id: id}
		manifest, err := s.readManifest(ctx, dockerClient, source)
		if err == nil {
			return source, manifest, nil
		}
		errs = append(errs, err)
	}
	return snapshotSource{}, types.ProjectManifest{}, errors.Join(errs...)
}

func (s *Service) repository(ctx context.Context, dockerClient *mobyClient.Client, entry *ProjectBackup, remote bool) (backup.Repository, error) {
	if remote {
		return s.deps.Repository.Remote(ctx, entry.S3DestinationID, entry.RemoteInstanceID)
	}
	return s.deps.Repository.Local(ctx, dockerClient, backup.LocalRepositoryOptions{})
}

func (s *Service) readManifest(ctx context.Context, dockerClient *mobyClient.Client, source snapshotSource) (types.ProjectManifest, error) {
	text, err := s.deps.Engine.ReadSnapshotTextFile(ctx, dockerClient, source.repository, source.password, source.id, path.Join("meta", manifestName))
	if err != nil {
		return types.ProjectManifest{}, err
	}
	var manifest types.ProjectManifest
	if decodeErr := json.Unmarshal([]byte(text), &manifest); decodeErr != nil {
		return types.ProjectManifest{}, fmt.Errorf("decode the project backup manifest: %w", decodeErr)
	}
	if manifest.Kind != types.ProjectManifestKindBackup || manifest.FormatVersion > types.ProjectBackupFormatVersion {
		return types.ProjectManifest{}, common.Classify(common.ErrValidation, fmt.Errorf(
			"the backup's manifest is a %q manifest in format %d, which this version of Arcane cannot restore", manifest.Kind, manifest.FormatVersion,
		))
	}
	return manifest, nil
}
