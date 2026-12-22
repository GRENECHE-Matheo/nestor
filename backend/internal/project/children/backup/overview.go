package backup

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/types/v3"
)

// standing is where a project's backups are at: the ones worth showing, by ID.
type standing struct {
	good, run, undo string
	count           int
}

const (
	choicesPrefix = "project-backup-choices:"
	// undoWindow is how long a restore can be undone from the overview.
	undoWindow = 7 * 24 * time.Hour
)

// Overview tells when each project the caller may see was last backed up, and what came of it.
func (s *Service) Overview(ctx context.Context) (types.ProjectBackupsOverview, error) {
	references, err := s.deps.ListProjects(ctx)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	allowed := middleware.AllowedProjectIDs(ctx, types.LocalDockerEnvironmentID, authz.PermProjectsRead)
	references = slices.DeleteFunc(references, func(project types.ProjectReference) bool {
		return project.IsArchived || (allowed != nil && !slices.Contains(allowed, project.ID))
	})
	ids := make([]string, 0, len(references))
	for _, project := range references {
		ids = append(ids, project.ID)
	}
	var runs []ProjectBackup
	if err = s.deps.DB.WithContext(ctx).Select("id", "project_id", "status", "trigger", "created_at").
		Where("project_id IN ?", ids).Order("created_at DESC").Find(&runs).Error; err != nil {
		return types.ProjectBackupsOverview{}, fmt.Errorf("failed to load project backups: %w", err)
	}
	standings := standingsOf(runs, time.Now())
	entries, err := s.shown(ctx, standings)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	choices, err := s.allChoices(ctx)
	if err != nil {
		return types.ProjectBackupsOverview{}, err
	}
	overview := types.ProjectBackupsOverview{Apps: make([]types.ProjectBackupStatus, 0, len(references))}
	if allowed == nil {
		overview.Store = s.store(ctx)
	}
	for _, project := range references {
		at := standings[project.ID]
		overview.Apps = append(overview.Apps, types.ProjectBackupStatus{ //exhaustruct:enforce
			LastGood:    entries[at.good],
			LastRun:     entries[at.run],
			Undo:        entries[at.undo],
			Choices:     choices[choicesPrefix+project.ID],
			ProjectID:   project.ID,
			ProjectName: project.Name,
			Count:       at.count,
		})
	}
	return overview, nil
}

// standingsOf reads backups sorted newest first.
func standingsOf(runs []ProjectBackup, now time.Time) map[string]standing {
	standings := map[string]standing{}
	seen := map[string]bool{}
	for i := range runs {
		run := &runs[i]
		at := standings[run.ProjectID]
		succeeded := run.Status == types.VolumeBackupStatusSucceeded
		switch {
		case run.Trigger == types.VolumeBackupTriggerSafety:
			if succeeded && now.Sub(run.CreatedAt) < undoWindow {
				at.undo = cmp.Or(at.undo, run.ID)
			}
		case succeeded:
			at.good = cmp.Or(at.good, run.ID)
			at.count++
			seen[run.ProjectID] = true
		case !seen[run.ProjectID]:
			at.run = run.ID
			seen[run.ProjectID] = true
		}
		standings[run.ProjectID] = at
	}
	return standings
}

func (s *Service) shown(ctx context.Context, standings map[string]standing) (map[string]*types.ProjectBackup, error) {
	ids := make([]string, 0, 3*len(standings))
	for at := range maps.Values(standings) {
		ids = append(ids, at.good, at.run, at.undo)
	}
	entries, err := s.backupsByID(ctx, slices.DeleteFunc(ids, func(id string) bool { return id == "" }))
	if err != nil {
		return nil, err
	}
	shown := make(map[string]*types.ProjectBackup, len(entries))
	for _, entry := range entries {
		shown[entry.ID] = new(entry.DTO(DTOOptions{}))
	}
	return shown, nil
}

func (s *Service) store(ctx context.Context) *types.ProjectBackupStore {
	usage, _, err := storeDisk(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Could not read the disk that holds the backups", "error", err)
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
	choices, err := s.deps.KV.GetTyped(ctx, choicesPrefix+projectID, types.ProjectBackupChoices{}, decodeChoices)
	if err != nil {
		return types.ProjectBackupChoices{}, fmt.Errorf("read what the project's backups hold: %w", err)
	}
	return choices, nil
}

// allChoices returns the choices made for every project, by key.
func (s *Service) allChoices(ctx context.Context) (map[string]types.ProjectBackupChoices, error) {
	saved, err := s.deps.KV.ListByPrefix(ctx, choicesPrefix)
	if err != nil {
		return nil, fmt.Errorf("read what the projects' backups hold: %w", err)
	}
	choices := make(map[string]types.ProjectBackupChoices, len(saved))
	for _, entry := range saved {
		if choices[entry.Key], err = decodeChoices(entry.Value); err != nil {
			return nil, fmt.Errorf("read what the backups of %s hold: %w", entry.Key, err)
		}
	}
	return choices, nil
}

func decodeChoices(saved string) (types.ProjectBackupChoices, error) {
	var choices types.ProjectBackupChoices
	err := json.Unmarshal([]byte(saved), &choices)
	return choices, err
}
