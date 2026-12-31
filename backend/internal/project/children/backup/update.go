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
	project, err := s.deps.Project(ctx, update.ProjectID, types.ProjectDetailsOptions{
		IncludeServiceConfigs: true, IncludeIncludeFiles: true, IncludeUpdateInfo: !update.Certain,
	})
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
	if err = s.backUpFirst(ctx, project.ID, images, update.User); err != nil {
		return fmt.Errorf("%s was not updated, as the backup that comes first failed: %w", project.Name, err)
	}
	return nil
}

// changesImages tells whether deploying a project now gives one of its services another image than the one it runs.
func (s *Service) changesImages(ctx context.Context, project types.Project, running []types.ProjectImage, downloads bool) (bool, error) {
	downloads = downloads || slices.ContainsFunc(project.Services, func(service composeTypes.ServiceConfig) bool {
		return service.PullPolicy == composeTypes.PullPolicyAlways
	})
	if downloads && project.UpdateInfo != nil && project.UpdateInfo.HasUpdate {
		return true, nil
	}
	containers, err := s.containersOf(ctx, project.ComposeName)
	if err != nil || len(containers) == 0 {
		return false, err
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
	}
	return false, nil
}

func (s *Service) backUpFirst(ctx context.Context, projectID string, images []types.ProjectImage, user types.Actor) error {
	series := seriesRun{trigger: types.VolumeBackupTriggerUpdate, policyID: updateSeries(projectID)}
	admitted, err := s.admitScheduled(ctx, projectID, series, func(context.Context) (types.CreateProjectBackupRequest, error) {
		return types.CreateProjectBackupRequest{Destination: types.VolumeBackupDestinationLocal, AllowMissing: true}, nil
	})
	if err != nil {
		return err
	}
	fresh, err := s.backedUp(ctx, projectID, images)
	if err != nil || fresh {
		release(context.WithoutCancel(ctx), admitted.leases)
		return err
	}
	entry, activityID, err := s.launch(ctx, admitted, series.trigger, user, runInput{Plan: admitted.plan, System: true})
	if err != nil {
		return err
	}
	outcome, err := s.flow.Wait(ctx, s.workflow, activityID)
	if err != nil {
		return err
	}
	if outcome.Status != types.RunStatusSucceeded {
		saved, getErr := s.load(ctx, entry.ID)
		if getErr != nil {
			return errors.Join(errors.New(outcome.Message), getErr)
		}
		return &codedError{code: saved.ErrorCode, about: saved.ErrorAbout, error: common.Classify(common.ErrConflict, errors.New(cmp.Or(saved.Error, outcome.Message)))}
	}
	if expireErr := s.expireUpdates(ctx, projectID); expireErr != nil {
		slog.WarnContext(ctx, "Could not delete the oldest backups made before the updates of a project", "projectId", projectID, "error", expireErr)
	}
	return nil
}

// backedUp tells whether the newest backup of a project is a whole one, made moments ago with the images it runs.
func (s *Service) backedUp(ctx context.Context, projectID string, images []types.ProjectImage) (bool, error) {
	good, err := s.good(ctx, projectID)
	if err != nil || len(good) == 0 {
		return false, err
	}
	return time.Since(good[0].CreatedAt) < freshBackup && good[0].Files && sameImages(good[0].Images, images) && newestWhole(good) == 0, nil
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
