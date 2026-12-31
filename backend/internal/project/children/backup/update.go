package backup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"

	kit "kit.getarcane.app"
	"kit.getarcane.app/updater/refs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/timeouts"
	"getarcane.dev/types/v3"
)

const (
	updateSeriesPrefix = "before-update:"
	// updatesKept is how many versions of a project its updates leave a backup of.
	updatesKept = 3
	// freshBackup is the age below which a backup of the same versions spares another one, such as when an update is tried again.
	freshBackup = 10 * time.Minute
	// longestBackup is the time an update waits for the backup that comes first.
	longestBackup = 24 * time.Hour
)

// updateSeries is what the backups made before the updates of a project belong to.
func updateSeries(projectID string) string { return updateSeriesPrefix + projectID }

// BeforeUpdate backs up a project whose images are about to change, so that one can go back to the version it runs with its
// data as they were. It returns once the backup is done, and an error when the project has none to go back to.
func (s *Service) BeforeUpdate(ctx context.Context, update types.ProjectUpdateStart) error {
	if !s.deps.Settings.GetBoolSetting(ctx, "backupBeforeUpdate") {
		return nil
	}
	project, err := s.deps.Project(ctx, update.ProjectID, projectDetails)
	if err != nil {
		return err
	}
	// An archived project, or one with broken compose files, refuses its update by itself.
	if project.IsArchived || project.ComposeName == "" {
		return nil
	}
	if arcane, runsErr := s.deps.RunsArcane(ctx, project.ID); runsErr != nil || arcane {
		return runsErr
	}
	images, err := s.imagesOf(ctx, project)
	if err != nil {
		return err
	}
	if !update.Certain {
		changes, changesErr := s.changesImages(ctx, project, images, update.Downloads)
		if changesErr != nil || !changes {
			return changesErr
		}
	}
	// The time that the update has does not count the backup.
	ctx, done := timeouts.Extend(ctx, longestBackup)
	defer done()
	if _, err = s.backUpFirst(ctx, project.ID, images, update.User); err != nil {
		return fmt.Errorf("%s was not updated, as the backup that comes first failed: %w", project.Name, err)
	}
	return nil
}

// changesImages tells whether deploying a project now gives one of its services another image than the one it runs, or ran
// until it was stopped.
func (s *Service) changesImages(ctx context.Context, project types.Project, running []types.ProjectImage, downloads bool) (bool, error) {
	containers, err := s.containersOf(ctx, project.ComposeName)
	if err != nil {
		return false, err
	}
	if len(containers) == 0 {
		stopped, stoppedErr := s.stoppedVersions(ctx, project.ID)
		if stoppedErr != nil || len(stopped) == 0 {
			return false, stoppedErr
		}
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return false, err
	}
	for _, service := range project.Services {
		index := slices.IndexFunc(running, func(image types.ProjectImage) bool { return image.Service == service.Name })
		if index < 0 || service.Image == "" {
			continue
		}
		if refs.NormalizeImageUpdateRef(service.Image) != refs.NormalizeImageUpdateRef(running[index].Ref) {
			return true, nil
		}
		next, inspectErr := inspectImage(ctx, dockerClient, types.ProjectImage{Service: service.Name, Ref: service.Image}, service.Image)
		if inspectErr != nil {
			return false, inspectErr
		}
		if next.ID != "" && next.ID != running[index].ID {
			return true, nil
		}
		if service.Build == nil && (next.ID == "" || downloads || service.PullPolicy == composeTypes.PullPolicyAlways) && s.newerOnline(ctx, running[index]) {
			return true, nil
		}
	}
	return false, nil
}

// newerOnline tells whether downloading an image now may give another one. It may when nothing tells that it does not.
func (s *Service) newerOnline(ctx context.Context, image types.ProjectImage) bool {
	if refs.IsImmutableReference(image.Ref) {
		return false
	}
	latest, err := s.deps.LatestDigest(ctx, image.Ref)
	if err != nil {
		slog.WarnContext(ctx, "Could not tell whether an image has a newer version", "image", image.Ref, "error", err)
	}
	return err != nil || latest != image.Digest
}

// BackUpNow returns the ID of a backup that holds a project as it is, taken now unless one was moments ago.
func (s *Service) BackUpNow(ctx context.Context, projectID string, user types.Actor) (string, error) {
	project, err := s.deps.Project(ctx, projectID, projectDetails)
	if err != nil {
		return "", err
	}
	images, err := s.imagesOf(ctx, project)
	if err != nil {
		return "", err
	}
	return s.backUpFirst(ctx, projectID, images, user)
}

// BackupSize returns how much data a restore of a backup writes.
func (s *Service) BackupSize(ctx context.Context, projectID, backupID string) (int64, error) {
	entry, err := s.restorable(ctx, projectID, backupID)
	if err != nil {
		return 0, err
	}
	return entry.Size, nil
}

func (s *Service) backUpFirst(ctx context.Context, projectID string, images []types.ProjectImage, user types.Actor) (string, error) {
	series := seriesRun{trigger: types.VolumeBackupTriggerUpdate, policyID: updateSeries(projectID)}
	admitted, err := s.admitScheduled(ctx, projectID, series, func(context.Context) (types.CreateProjectBackupRequest, error) {
		return types.CreateProjectBackupRequest{Destination: types.VolumeBackupDestinationLocal, AllowMissing: true}, nil
	})
	if err != nil {
		return "", err
	}
	fresh, err := s.backedUp(ctx, projectID, images)
	if err != nil || fresh != "" {
		release(context.WithoutCancel(ctx), admitted.leases)
		return fresh, err
	}
	// The files of a project whose folder is also that of others are not its own to bring back. Its data and versions are.
	if soleErr := s.deps.SoleDirectory(ctx, admitted.project); errors.Is(soleErr, common.ErrValidation) {
		admitted.plan.Files = false
	}
	entry, activityID, err := s.launch(ctx, admitted, series.trigger, user, runInput{Plan: admitted.plan, System: true})
	if err != nil {
		return "", err
	}
	outcome, err := s.flow.Wait(ctx, s.workflow, activityID)
	if err != nil {
		return "", err
	}
	if outcome.Status != types.RunStatusSucceeded {
		saved, getErr := s.load(ctx, entry.ID)
		if getErr != nil {
			return "", errors.Join(errors.New(outcome.Message), getErr)
		}
		if saved.Status != types.VolumeBackupStatusSucceeded {
			return "", &codedError{code: saved.ErrorCode, about: saved.ErrorAbout, error: common.Classify(common.ErrConflict, errors.New(cmp.Or(saved.Error, outcome.Message)))}
		}
		// The project was copied, though a file could not be read or something went wrong afterwards. Its backup tells it.
		slog.WarnContext(ctx, "A project is updated after a backup that is not perfect", "projectId", projectID, "error", saved.Error)
	}
	if expireErr := s.expireUpdates(ctx, projectID); expireErr != nil {
		slog.WarnContext(ctx, "Could not delete the oldest backups made before the updates of a project", "projectId", projectID, "error", expireErr)
	}
	return entry.ID, nil
}

// backedUp returns the ID of the newest backup of a project if it was made moments ago with the images it runs, and is as
// good as another one would be.
func (s *Service) backedUp(ctx context.Context, projectID string, images []types.ProjectImage) (string, error) {
	good, err := s.good(ctx, projectID)
	if err != nil || len(good) == 0 {
		return "", err
	}
	latest := good[0]
	whole := latest.Trigger == types.VolumeBackupTriggerUpdate || (latest.Files && newestWhole(good) == 0)
	if !whole || time.Since(kit.FromPtr(latest.CompletedAt)) >= freshBackup || !sameImages(latest.Images, images) {
		return "", nil
	}
	// A restore since then has changed the data.
	restore, err := s.deps.KV.GetTyped(ctx, restorePrefix+projectID, types.ProjectRestoreStatus{}, decode[types.ProjectRestoreStatus])
	if err != nil || !restore.StartedAt.Before(kit.FromPtr(latest.CompletedAt)) {
		return "", err
	}
	return latest.ID, nil
}

// expireUpdates keeps one backup for each of the latest versions that a project was updated from.
func (s *Service) expireUpdates(ctx context.Context, projectID string) error {
	releaseBackups, err := s.HoldBackups(ctx, projectID)
	if err != nil {
		return err
	}
	defer releaseBackups(context.WithoutCancel(ctx))
	var series []ProjectBackup
	if err = s.deps.DB.WithContext(ctx).Where("policy_id = ? AND status = ?", updateSeries(projectID), types.VolumeBackupStatusSucceeded).
		Order("created_at DESC").Find(&series).Error; err != nil {
		return fmt.Errorf("failed to load the backups made before updates: %w", err)
	}
	kept := keepers(series, time.Now())
	var replaced []*ProjectBackup
	for index := range series {
		if index > 0 && !slices.Contains(kept, series[index].ID) && sameImages(series[index].Images, series[0].Images) {
			replaced = append(replaced, &series[index])
		}
	}
	if removeErr := s.removeAll(ctx, replaced); removeErr != nil {
		return removeErr
	}
	return s.expire(ctx, updateSeries(projectID), updatesKept)
}
