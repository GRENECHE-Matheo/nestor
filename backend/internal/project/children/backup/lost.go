package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	mobyContainer "github.com/moby/moby/api/types/container"

	kit "kit.getarcane.app"
	"kit.getarcane.app/acfs"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

// A project is lost when Nestor knows it but its folder is gone, as on a new server that got only Nestor's configuration
// back. A restore gives it its folder first; its volumes then come back as those of any other project do.

// directoryLost tells whether nothing is left of the files of a project.
func directoryLost(ctx context.Context, directory string) (bool, error) {
	entries, err := acfs.Host{}.List(ctx, directory)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for the project folder: %w", err)
	}
	return len(entries) == 0, nil
}

// formerTargets restores the volumes of a lost project under the names they had, as its files give them the same ones. A
// shared volume that another app already brought back stays as it is.
func formerTargets(captured []types.ProjectBackupVolume, keys []string, inUse map[string]bool) []types.ProjectBackupRestoreVolume {
	targets := make([]types.ProjectBackupRestoreVolume, 0, len(keys))
	for _, volume := range captured {
		if volume.Included && slices.Contains(keys, volume.Key) && (volume.Kind != types.ProjectVolumeExternal || !inUse[volume.Name]) {
			targets = append(targets, types.ProjectBackupRestoreVolume{Key: volume.Key, Snapshot: volume.Name, Name: volume.Name})
		}
	}
	return targets
}

// restoreLost brings a lost project back. Once its data is there it stays, even when the project cannot start.
func (s *Service) restoreLost(ctx context.Context, input restoreRun, activityID string) error {
	asked := input.Plan
	report := func(ctx context.Context, message string) { s.report(ctx, activityID, message) }
	permissions := append([]string{input.Requester.Permission}, asked.extraPermissions()...)
	if err := s.authorize(ctx, input.Requester, permissions...); err != nil {
		return err
	}
	report(ctx, "Restoring the project files")
	if err := s.deps.FillDirectory(ctx, asked.ProjectID, func(ctx context.Context, projectPath string) error {
		return s.RestoreTo(ctx, types.ProjectBackupRestore{
			Report: report, ProjectID: asked.ProjectID, BackupID: asked.BackupID, ProjectPath: projectPath, OwnEnv: true, MayWriteFolders: true,
		})
	}); err != nil {
		return err
	}
	// The files are back, and the project starts last.
	input.Plan.Files, input.Plan.WithVersions, input.Plan.Redeploy = false, false, new(false)
	p, err := s.prepareRestore(ctx, input, report)
	if err != nil {
		return err
	}
	p.Lost = true
	if recordErr := s.record(ctx, p.ID, p); recordErr != nil {
		return recordErr
	}
	steps := s.restoreSteps(input, activityID, p)
	if len(p.safetyVolumes()) == 0 {
		steps.Safety = nil
	}
	if applyErr := steps.Apply(ctx, p.RestoreState); applyErr != nil {
		return applyErr
	}
	p.Returned = true
	if recordErr := s.record(ctx, p.ID, p); recordErr != nil {
		return recordErr
	}
	manifest, err := s.Manifest(ctx, p.ProjectID, p.BackupID)
	if err != nil {
		return err
	}
	images := s.BringVersions(ctx, p.ProjectID, manifest.Images, input.User, report)
	s.noteVersions(ctx, p)
	if !kit.FromPtr(asked.Redeploy) {
		return nil
	}
	report(ctx, "Deploying the project")
	if err = s.deps.Deploy(ctx, p.ProjectID, input.User, images); err != nil {
		return notStarted(err)
	}
	return nil
}

// notStarted is the error of a project that came back with its data, but does not run.
func notStarted(cause error) error {
	return common.Classify(backup.ErrLeftDown, &codedError{
		code: types.ProjectBackupErrorStart, error: fmt.Errorf("the project was restored, but could not be started: %w", cause),
	})
}

// Recovering tells whether projects of a recovered server may still have to come back.
func (s *Service) Recovering(ctx context.Context) (bool, error) {
	return s.deps.KV.GetBool(ctx, backup.RecoveryPendingKey, false)
}

// lostProjects returns the projects of a recovered server that are not back yet: those without their folder, those that never
// ran here and lack data that their latest backup holds, and those a restore is bringing back.
func (s *Service) lostProjects(ctx context.Context) (map[string]bool, error) {
	recovering, err := s.Recovering(ctx)
	if err != nil || !recovering {
		return nil, err
	}
	records, err := s.deps.Projects(ctx)
	if err != nil {
		return nil, err
	}
	restores, err := remembered[*types.ProjectRestoreStatus](ctx, s.deps.KV, restorePrefix)
	if err != nil {
		return nil, err
	}
	lost := map[string]bool{}
	for _, record := range records {
		if restore := restores[record.ID]; restore != nil && restore.Lost && restore.Status == types.VolumeBackupStatusRunning {
			lost[record.ID] = true
			continue
		}
		gone, lookErr := directoryLost(ctx, record.Path)
		if lookErr == nil && !gone {
			gone, lookErr = s.dataLost(ctx, record.ID)
		}
		if lookErr != nil {
			return nil, lookErr
		}
		if gone {
			lost[record.ID] = true
		}
	}
	return lost, nil
}

func (s *Service) dataLost(ctx context.Context, projectID string) (bool, error) {
	good, err := s.good(ctx, projectID)
	if err != nil || len(good) == 0 {
		return false, err
	}
	for _, volume := range good[0].Volumes {
		if !volume.Included {
			continue
		}
		_, exists, inspectErr := s.deps.Volume(ctx, volume.Name)
		if inspectErr != nil {
			return false, inspectErr
		}
		if !exists {
			containers, listErr := s.deps.ProjectContainers(ctx, projectID)
			return len(containers) == 0, listErr
		}
	}
	return false, nil
}

// settleRecovery ends the recovery of a server once each of its projects is back or was deleted.
func (s *Service) settleRecovery(ctx context.Context) error {
	recovering, err := s.Recovering(ctx)
	if err != nil || !recovering {
		return err
	}
	lost, err := s.lostProjects(ctx)
	if err != nil || len(lost) > 0 {
		return err
	}
	return s.deps.KV.Delete(ctx, backup.RecoveryPendingKey)
}

// NoteKey ends the reminder to put the key of a recovered server where Nestor was installed from.
func (s *Service) NoteKey(ctx context.Context) error {
	return s.deps.KV.Delete(ctx, backup.RecoveryKeyUnsavedKey)
}

func anyRunning(containers []mobyContainer.InspectResponse) bool {
	return slices.ContainsFunc(containers, func(container mobyContainer.InspectResponse) bool { return container.State.Running })
}
