package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/project/children/hosting"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type hostingSource struct {
	info    os.FileInfo
	path    string
	content []byte
}

const (
	hostingPlanLifetime = 30 * time.Second
	hostingSourceLimit  = 1024 * 1024
)

// PlanHostingApplication keeps project operations serialized while reading an expiring proposal.
// It deliberately avoids getters which create directories and all recovery or deployment helpers.
func (s *ProjectService) PlanHostingApplication(ctx context.Context, spaceID string, request types.PlanHostingApplication) (types.HostingApplicationPlan, error) {
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(request.ProjectID) == "" || len(request.ProjectID) > 128 || request.Revision < 1 || request.PolicyRevision < 1 {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrValidation, errors.New("space, project and current positive revisions are required"))
	}
	plannedAt := time.Now().UTC()
	ctx, cancel := context.WithTimeout(ctx, hostingPlanLifetime)
	defer cancel()
	unlock, err := s.LockProject(ctx, "plan hosting application", request.ProjectID)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	defer unlock()
	project, err := s.hostingPlanningProject(ctx, request.ProjectID)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	source, err := s.hostingPlanSource(ctx, project)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	plan, err := s.hostingSpaces.PlanApplication(ctx, spaceID, request, hosting.ApplicationSource{ //exhaustruct:enforce
		PlannedAt: plannedAt, Content: source.content, ProjectID: project.ID, ProjectName: project.Name,
		Directory: filepath.Dir(source.path), ComposeFile: source.path,
	})
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	latest, err := s.hostingPlanningProject(ctx, request.ProjectID)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if latest.Name != project.Name || latest.Path != project.Path || kit.FromPtr(latest.ComposeProjectName) != kit.FromPtr(project.ComposeProjectName) {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New("project identity changed while planning; refresh and retry"))
	}
	finalSource, err := s.hostingPlanSource(ctx, latest)
	if err != nil {
		return types.HostingApplicationPlan{}, err
	}
	if source.path != finalSource.path || !os.SameFile(source.info, finalSource.info) || !bytes.Equal(source.content, finalSource.content) ||
		ctx.Err() != nil || !time.Now().Before(plan.ExpiresAt) {
		return types.HostingApplicationPlan{}, common.Classify(common.ErrConflict, errors.New("compose source changed or the hosting plan expired; refresh and retry"))
	}
	return plan, nil
}

func (s *ProjectService) hostingPlanningProject(ctx context.Context, id string) (*Project, error) {
	project, err := s.GetProjectFromDatabaseByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if project.IsArchived || project.ArchivedAt != nil || strings.TrimSpace(kit.FromPtr(project.GitOpsManagedBy)) != "" ||
		project.Status == ProjectStatusDeploying || project.Status == ProjectStatusRestarting {
		return nil, common.Classify(common.ErrConflict, errors.New("hosting application planning requires an unarchived non-GitOps project with no deployment in progress"))
	}
	var syncs int64
	if err = s.db.WithContext(ctx).Model(&GitOpsSync{}).Where("project_id = ?", id).Count(&syncs).Error; err != nil {
		return nil, fmt.Errorf("read project GitOps ownership for hosting plan: %w", err)
	}
	if syncs != 0 {
		return nil, common.Classify(common.ErrConflict, errors.New("hosting application planning does not support a project linked to GitOps"))
	}
	return project, nil
}

func (s *ProjectService) hostingPlanSource(ctx context.Context, project *Project) (hostingSource, error) {
	primary := projects.ResolveConfiguredContainerDirectory(ctx, s.settingsService.GetStringSetting(ctx, "projectsDirectory"), "/app/data/projects")
	roots := []string{primary}
	additional, err := s.settingsService.ProjectsDirectories()
	if err != nil {
		return hostingSource{}, err
	}
	for _, entry := range additional {
		if entry.Enabled {
			roots = append(roots, projects.ResolveConfiguredContainerDirectory(ctx, entry.Path, ""))
		}
	}
	absPath, err := filepath.Abs(project.Path)
	if err != nil {
		return hostingSource{}, err
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return hostingSource{}, fmt.Errorf("read hosting project directory: %w", err)
	}
	underRoot := false
	for _, root := range roots {
		underRoot = underRoot || projects.IsSafeSubdirectory(root, absPath)
	}
	if !underRoot || resolved != absPath {
		return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting application planning requires a project inside a configured directory without symlink paths"))
	}
	for _, path := range []string{
		filepath.Join(primary, projects.GlobalEnvFileName), filepath.Join(absPath, projects.EffectiveEnvFileName),
		filepath.Join(absPath, projects.GitSourceEnvFileName), filepath.Join(absPath, projects.OverrideEnvFileName),
	} {
		info, statErr := os.Lstat(path)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return hostingSource{}, fmt.Errorf("inspect hosting project environment: %w", statErr)
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting application planning requires a literal Compose source without environment files"))
		}
	}
	for _, name := range projects.ComposeOverrideFileCandidates {
		if _, statErr := os.Lstat(filepath.Join(absPath, name)); !errors.Is(statErr, os.ErrNotExist) {
			if statErr != nil {
				return hostingSource{}, statErr
			}
			return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting application planning does not support Compose override files"))
		}
	}
	root, err := os.OpenRoot(absPath)
	if err != nil {
		return hostingSource{}, err
	}
	defer func() { _ = root.Close() }()
	var relative string
	var info os.FileInfo
	for _, candidate := range projects.ComposeFileCandidates {
		candidateInfo, statErr := root.Lstat(candidate)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return hostingSource{}, fmt.Errorf("inspect hosting Compose source: %w", statErr)
		}
		if relative != "" {
			return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting application planning does not support multiple canonical Compose sources"))
		}
		if !candidateInfo.Mode().IsRegular() || candidateInfo.Size() > hostingSourceLimit {
			return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting Compose source must be a regular file of at most 1 MiB"))
		}
		relative, info = candidate, candidateInfo
	}
	if relative == "" {
		return hostingSource{}, common.Classify(common.ErrConflict, fmt.Errorf("hosting application planning requires one canonical Compose source: %s", strings.Join(projects.ComposeFileCandidates, ", ")))
	}
	file, err := root.Open(relative)
	if err != nil {
		return hostingSource{}, err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, hostingSourceLimit+1))
	if err != nil {
		return hostingSource{}, err
	}
	finalInfo, err := file.Stat()
	if err != nil {
		return hostingSource{}, err
	}
	if len(content) > hostingSourceLimit || !os.SameFile(info, finalInfo) || info.Size() != finalInfo.Size() || !info.ModTime().Equal(finalInfo.ModTime()) {
		return hostingSource{}, common.Classify(common.ErrConflict, errors.New("hosting Compose source changed while it was read"))
	}
	return hostingSource{content: content, path: filepath.Join(absPath, relative), info: finalInfo}, nil
}
