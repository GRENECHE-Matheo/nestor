package backup

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/italypaleale/francis/actor"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"github.com/shirou/gopsutil/v4/disk"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/mcserver"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// standing is where a project's backups are at: the ones worth showing, by ID.
type standing struct {
	away                    *time.Time
	good, run, undo, fuller string
	count                   int
}

const (
	choicesPrefix = "project-backup-choices:"
	restorePrefix = "project-restore:"
	// undoWindow is how long a restore can be undone from the overview.
	undoWindow = 7 * 24 * time.Hour
	// folderObstacle is a folder that another running app uses. Only those who may see every app learn which one.
	folderObstacle = "folder"
)

// Overview tells when each project the caller may see was last backed up, and what came of it.
func (s *Service) Overview(ctx context.Context) (types.ProjectBackupsOverview, error) {
	references, err := s.deps.ListProjects(ctx)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	lost, err := s.lostProjects(ctx)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	allowed := middleware.AllowedProjectIDs(ctx, types.LocalDockerEnvironmentID, authz.PermProjectsRead)
	references = slices.DeleteFunc(references, func(project types.ProjectReference) bool {
		return (project.IsArchived && !lost[project.ID]) || (allowed != nil && !slices.Contains(allowed, project.ID))
	})
	ids := make([]string, 0, len(references))
	for _, project := range references {
		ids = append(ids, project.ID)
	}
	var runs []ProjectBackup
	if err = s.deps.DB.WithContext(ctx).Select("id", "project_id", "status", "trigger", "created_at", "remote_snapshot_id", "size", "volumes", "folders", "files").
		Where("project_id IN ?", ids).Order("created_at DESC").Find(&runs).Error; err != nil {
		return types.ProjectBackupsOverview{}, fmt.Errorf("failed to load project backups: %w", err)
	}
	restores, err := remembered[*types.ProjectRestoreStatus](ctx, s.deps.KV, restorePrefix)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	standings := standingsOf(runs, restores, time.Now())
	entries, err := s.shown(ctx, standings)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	choices, err := remembered[types.ProjectBackupChoices](ctx, s.deps.KV, choicesPrefix)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	next, err := s.policies.NextRuns(ctx, ids)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	_, offset := time.Now().In(s.deps.Config.GetLocation()).Zone()
	overview := types.ProjectBackupsOverview{
		Apps:        make([]types.ProjectBackupStatus, 0, len(references)),
		ClockOffset: offset / 60,
		Searching:   s.deps.Settings.GetBoolSetting(ctx, backup.ProjectDiscoveryPendingKey),
	}
	if allowed == nil {
		overview.Store = s.store(ctx)
	}
	if permissions, ok := middleware.PermissionsFromContext(ctx); ok && permissions.IsGlobalAdmin() {
		if overview.KeyUnsaved, err = s.deps.KV.GetBool(ctx, backup.RecoveryKeyUnsavedKey, false); err != nil {
			return types.ProjectBackupsOverview{}, err
		}
	}
	for _, project := range references {
		at := standings[project.ID]
		run, planned := next[project.ID]
		lastGood := entries[at.good]
		asleep := s.asleep(ctx, cmp.Or(entries[at.run], lastGood))
		restored := restores[project.ID]
		if restored != nil && (restored.DownSince != nil || restored.Unsettled) {
			current, restoreErr := s.lastRestore(ctx, project.ID, cmp.Or(kit.FromPtr(project.ComposeProjectName), projects.NormalizeProjectName(project.Name)))
			if restoreErr != nil {
				slog.WarnContext(ctx, "Could not check an app after its failed restore", "projectId", project.ID, "error", restoreErr)
			} else {
				restored = &current
			}
			asleep = kit.Ternary(restored.DownSince != nil, types.ProjectBackupErrorRestart, asleep)
		}
		if restored != nil && allowed != nil && restored.Obstacle == folderObstacle {
			restored.ObstacleBy = ""
		}
		overview.Apps = append(overview.Apps, types.ProjectBackupStatus{ //exhaustruct:enforce
			LastGood:    lastGood,
			LastRun:     entries[at.run],
			LastRestore: restored,
			Fuller:      entries[at.fuller],
			AwayAt:      at.away,
			Undo:        entries[at.undo],
			NextRun:     kit.Ternary(planned, &run.At, nil),
			OwnSchedule: run.Own,
			Late:        planned && lastGood != nil && time.Since(lastGood.CreatedAt) > 2*run.Every,
			Lost:        lost[project.ID],
			Asleep:      asleep,
			Choices:     choices[project.ID],
			ProjectID:   project.ID,
			ProjectName: project.Name,
			Count:       at.count,
		})
	}
	return overview, nil
}

// standingsOf reads backups sorted newest first.
func standingsOf(runs []ProjectBackup, restores map[string]*types.ProjectRestoreStatus, now time.Time) map[string]standing {
	standings := map[string]standing{}
	good, safety := map[string][]ProjectBackup{}, map[string][]ProjectBackup{}
	for i := range runs {
		run := &runs[i]
		at := standings[run.ProjectID]
		succeeded := run.Status == types.VolumeBackupStatusSucceeded
		switch {
		case run.Trigger == types.VolumeBackupTriggerSafety:
			if succeeded && undoes(run, restores[run.ProjectID], now) {
				safety[run.ProjectID] = append(safety[run.ProjectID], *run)
			}
		case succeeded:
			good[run.ProjectID] = append(good[run.ProjectID], *run)
		case at.run == "" && len(good[run.ProjectID]) == 0:
			at.run = run.ID
		}
		standings[run.ProjectID] = at
	}
	for projectID, kept := range good {
		at := standings[projectID]
		at.good, at.count = kept[0].ID, len(kept)
		if away := slices.IndexFunc(kept, func(run ProjectBackup) bool { return run.RemoteSnapshotID != "" }); away >= 0 {
			at.away = &kept[away].CreatedAt
		}
		if fuller := beforeLoss(kept, now); fuller > 0 {
			at.fuller = kept[fuller].ID
		}
		standings[projectID] = at
	}
	for projectID, taken := range safety {
		at := standings[projectID]
		at.undo = taken[nextUndo(taken)].ID
		standings[projectID] = at
	}
	return standings
}

// undoes tells whether a safety backup holds how its project was before one of the latest restores that is still to undo:
// the latest one, and the failed ones in a row before it. What came after the one an undo goes back to is undone with it.
func undoes(safety *ProjectBackup, latest *types.ProjectRestoreStatus, now time.Time) bool {
	switch {
	case latest == nil, now.Sub(latest.StartedAt) >= undoWindow && !latest.Unsettled, safety.CreatedAt.Before(latest.Since):
		return false
	case latest.Undo && latest.Status == types.VolumeBackupStatusSucceeded:
		return safety.CreatedAt.Before(latest.BackedUpAt)
	}
	return !latest.Undo || !safety.CreatedAt.After(latest.BackedUpAt)
}

// nextUndo returns which of the safety backups still to undo comes next: the oldest one that holds all that the newer ones
// do, as it was taken before anything of that was changed. Backups come newest first, and there is at least one.
func nextUndo(safety []ProjectBackup) int {
	next := 0
	for index := range safety {
		if !slices.ContainsFunc(safety[:index], func(newer ProjectBackup) bool { return !holdsAll(&safety[index], &newer) }) {
			next = index
		}
	}
	return next
}

// holdsAll tells whether a backup covers everything that another one does.
func holdsAll(entry, other *ProjectBackup) bool {
	return (entry.Files || !other.Files) &&
		!slices.ContainsFunc(other.Volumes, func(volume types.ProjectBackupVolume) bool {
			return volume.Included && !keptVolume(entry, volume.Key).included
		}) &&
		!slices.ContainsFunc(other.Folders, func(folder types.ProjectFolder) bool {
			return folder.Included && !keptFolder(entry, folder, folder.Size).included
		})
}

func (s *Service) shown(ctx context.Context, standings map[string]standing) (map[string]*types.ProjectBackup, error) {
	ids := make([]string, 0, 4*len(standings))
	for at := range maps.Values(standings) {
		ids = append(ids, at.good, at.run, at.undo, at.fuller)
	}
	entries, err := s.backupsByID(ctx, slices.DeleteFunc(ids, func(id string) bool { return id == "" }))
	if err != nil {
		return nil, err
	}
	opts := DTOOptions{Restricted: restricted(ctx)}
	shown := make(map[string]*types.ProjectBackup, len(entries))
	for _, entry := range entries {
		shown[entry.ID] = new(entry.DTO(opts))
	}
	return shown, nil
}

// asleep tells what a backup could not wake up, if that is still so.
func (s *Service) asleep(ctx context.Context, latest *types.ProjectBackup) types.ProjectBackupErrorCode {
	if latest == nil || latest.CompletedAt == nil || (latest.ErrorCode != types.ProjectBackupErrorRestart && latest.ErrorCode != types.ProjectBackupErrorSaving) {
		return ""
	}
	containers, err := s.containersOf(ctx, latest.ComposeName)
	if err != nil {
		slog.WarnContext(ctx, "Could not check that an app is up after its backup", "projectId", latest.ProjectID, "error", err)
		return latest.ErrorCode
	}
	if stayedDown(containers, latest.CreatedAt, *latest.CompletedAt) {
		return types.ProjectBackupErrorRestart
	}
	holding := latest.ErrorCode == types.ProjectBackupErrorSaving && slices.ContainsFunc(containers, func(container mobyContainer.InspectResponse) bool {
		server := mcserver.Running(container)
		if server == nil {
			return false
		}
		started, parseErr := time.Parse(time.RFC3339Nano, server.StartedAt)
		return parseErr != nil || started.Before(*latest.CompletedAt)
	})
	return kit.Ternary(holding, types.ProjectBackupErrorSaving, "")
}

// stayedDown tells whether a container was stopped, or made without starting, between two moments and has not run since.
func stayedDown(containers []mobyContainer.InspectResponse, from, until time.Time) bool {
	return slices.ContainsFunc(containers, func(container mobyContainer.InspectResponse) bool {
		// One that never ran ended in year 1.
		created, createdErr := time.Parse(time.RFC3339Nano, container.Created)
		ended, endedErr := time.Parse(time.RFC3339Nano, container.State.FinishedAt)
		if errors.Join(createdErr, endedErr) != nil || container.State.Running {
			return false
		}
		last := slices.MaxFunc([]time.Time{created, ended}, time.Time.Compare)
		return last.After(from) && last.Before(until)
	})
}

// containersOf reads the containers of an app, stopped ones included.
func (s *Service) containersOf(ctx context.Context, composeName string) ([]mobyContainer.InspectResponse, error) {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	listed, err := dockerClient.ContainerList(ctx, mobyClient.ContainerListOptions{
		All: true, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+composeName),
	})
	if err != nil {
		return nil, fmt.Errorf("list the containers of %s: %w", composeName, err)
	}
	containers := make([]mobyContainer.InspectResponse, 0, len(listed.Items))
	for _, item := range listed.Items {
		inspected, inspectErr := dockerClient.ContainerInspect(ctx, item.ID, mobyClient.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) {
			continue
		}
		if inspectErr != nil {
			return nil, fmt.Errorf("inspect container %s: %w", item.ID, inspectErr)
		}
		if inspected.Container.State != nil {
			containers = append(containers, inspected.Container)
		}
	}
	return containers, nil
}

func (s *Service) store(ctx context.Context) *types.ProjectBackupStore {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil
	}
	usage, err := s.storeDisk(ctx, dockerClient)
	if err != nil {
		slog.DebugContext(ctx, "Could not read the disk that holds the backups", "error", err)
		return nil
	}
	stats, err := s.deps.Engine.Stats(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Could not read what the backups take", "error", err)
	}
	var used int64
	for _, repository := range stats {
		if repository.ID == backup.LocalVolumeRepositoryID {
			used = repository.StoredBytes
		}
	}
	docker, err := disk.UsageWithContext(ctx, "/")
	return &types.ProjectBackupStore{ //exhaustruct:enforce
		Used:     used,
		Free:     int64(usage.Free),
		Total:    int64(usage.Total),
		SameDisk: err != nil || docker.Total == usage.Total,
	}
}

// Choose saves what to copy or leave out of a project's next backups, whatever its size.
func (s *Service) Choose(ctx context.Context, projectID string, choices types.ProjectBackupChoices) error {
	project, err := s.deps.Project(ctx, projectID, projectDetails)
	if err != nil {
		return err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	folders := projectFolders(project, hostFolder(ctx, dockerClient, project.Path), nil)
	for folder := range choices.Folders {
		if !slices.ContainsFunc(folders, func(used types.ProjectFolder) bool { return used.Path == folder }) {
			return common.Classify(common.ErrValidation, fmt.Errorf("project %s does not use folder %s", project.Name, folder))
		}
	}
	for key := range choices.Volumes {
		if _, ok := project.Volumes[key]; !ok {
			return common.Classify(common.ErrValidation, fmt.Errorf("project %s has no volume %s", project.Name, key))
		}
	}
	encoded, err := json.Marshal(choices)
	if err != nil {
		return fmt.Errorf("encode what the project's backups hold: %w", err)
	}
	return s.deps.KV.Set(ctx, choicesPrefix+projectID, string(encoded))
}

func (s *Service) choices(ctx context.Context, projectID string) (types.ProjectBackupChoices, error) {
	choices, err := s.deps.KV.GetTyped(ctx, choicesPrefix+projectID, types.ProjectBackupChoices{}, decode[types.ProjectBackupChoices])
	if err != nil {
		return types.ProjectBackupChoices{}, fmt.Errorf("read what the project's backups hold: %w", err)
	}
	return choices, nil
}

// noteRestore keeps how the latest restore of a project goes; the restore itself does not depend on it.
func (s *Service) noteRestore(ctx context.Context, projectID string, status types.ProjectRestoreStatus) {
	encoded, err := json.Marshal(status)
	if err == nil {
		err = s.deps.KV.Set(ctx, restorePrefix+projectID, string(encoded))
	}
	if err != nil {
		slog.WarnContext(ctx, "Could not note how a project restore goes", "projectId", projectID, "error", err)
	}
}

// endRestore notes how a restore ended, unless it is to be tried again.
func (s *Service) endRestore(ctx context.Context, projectID string, cause error) {
	if errors.Is(cause, actor.ErrJobRejected) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	status, err := s.deps.KV.GetTyped(ctx, restorePrefix+projectID, types.ProjectRestoreStatus{}, decode[types.ProjectRestoreStatus])
	if err != nil {
		slog.WarnContext(ctx, "Could not read how a project restore goes", "projectId", projectID, "error", err)
		return
	}
	status.EndedAt = new(time.Now())
	if cause == nil {
		// An undo may bring back what a failed restore before the one it undid had left.
		status.Status, status.DownSince, status.Unsettled = types.VolumeBackupStatusSucceeded, nil, status.Undo && status.Since.Before(status.BackedUpAt)
		s.noteRestore(ctx, projectID, status)
		return
	}
	status.Status = types.VolumeBackupStatusFailed
	status.Error = cause.Error()
	// What a failed restore before this one left behind is still there.
	status.Unsettled = status.Unsettled || errors.Is(cause, backup.ErrNotUndone)
	if errors.Is(cause, backup.ErrLeftDown) {
		status.DownSince = cmp.Or(status.DownSince, &status.StartedAt)
	}
	if obstacle, ok := errors.AsType[*types.FieldError](cause); ok {
		status.Obstacle, status.ObstacleBy = obstacle.Field, obstacle.Value
	} else if code, about := reason(cause); code != "" {
		status.Obstacle, status.ObstacleBy = string(code), about
	}
	s.noteRestore(ctx, projectID, status)
}

// lastRestore returns how the latest restore of a project went, keeping only what is still true of a failed one: the
// project may have been started since, and a backup someone made since means that they sorted its files out.
func (s *Service) lastRestore(ctx context.Context, projectID, composeName string) (types.ProjectRestoreStatus, error) {
	latest, err := s.deps.KV.GetTyped(ctx, restorePrefix+projectID, types.ProjectRestoreStatus{}, decode[types.ProjectRestoreStatus])
	if err != nil || latest.EndedAt == nil {
		return latest, err
	}
	if latest.DownSince != nil {
		containers, listErr := s.containersOf(ctx, composeName)
		if listErr != nil {
			return latest, listErr
		}
		// A project that came back but did not start may have no container at all.
		down := !anyRunning(containers)
		if latest.Obstacle != string(types.ProjectBackupErrorStart) {
			down = stayedDown(containers, *latest.DownSince, *latest.EndedAt)
		}
		latest.DownSince = kit.Ternary(down, latest.DownSince, nil)
	}
	if latest.Unsettled {
		made, findErr := s.good(ctx, projectID, types.VolumeBackupTriggerManual)
		if findErr != nil {
			return latest, findErr
		}
		latest.Unsettled = len(made) == 0 || made[0].CreatedAt.Before(*latest.EndedAt)
	}
	return latest, nil
}

// endInterruptedRestores closes the notes of the restores a restart cut; one that resumes writes its own end.
func (s *Service) endInterruptedRestores(ctx context.Context) {
	restores, err := remembered[types.ProjectRestoreStatus](ctx, s.deps.KV, restorePrefix)
	if err != nil {
		slog.WarnContext(ctx, "Could not read how the project restores went", "error", err)
		return
	}
	for projectID, status := range restores {
		if status.Status == types.VolumeBackupStatusRunning {
			s.endRestore(ctx, projectID, errRestoreInterrupted)
		}
	}
}

// remembered returns what is saved under a prefix for each project, by project ID.
func remembered[T any](ctx context.Context, store *kv.KVService, prefix string) (map[string]T, error) {
	saved, err := store.ListByPrefix(ctx, prefix)
	if err != nil {
		return nil, fmt.Errorf("read the backup state of the projects: %w", err)
	}
	values := make(map[string]T, len(saved))
	for _, entry := range saved {
		value, decodeErr := decode[T](entry.Value)
		if decodeErr != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Key, decodeErr)
		}
		values[strings.TrimPrefix(entry.Key, prefix)] = value
	}
	return values, nil
}

func decode[T any](saved string) (T, error) {
	var value T
	err := json.Unmarshal([]byte(saved), &value)
	return value, err
}
