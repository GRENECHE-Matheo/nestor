package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/samber/mo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	buildtypes "kit.getarcane.app/builds/types"

	"getarcane.dev/arcane/v3/internal/build"
	"getarcane.dev/arcane/v3/internal/imageupdate"
	"getarcane.dev/arcane/v3/internal/middleware"
	projectsync "getarcane.dev/arcane/v3/internal/project/children/sync"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/pagination"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	builder interface {
		BuildImage(ctx context.Context, environmentID string, req buildtypes.BuildRequest, progressWriter io.Writer, serviceName string, user *types.Actor) (*buildtypes.BuildResult, error)
		BuildSettings() buildtypes.BuildSettings
		RebuildFromSource(ctx context.Context, imageRef string, options build.SourceRebuildOptions) (bool, error)
	}

	projectMetadataEnv struct {
		projectsDirectoryErr error
		gitOpsSyncs          map[string]GitOpsSync
		pathMapper           func() *projects.PathMapper
		projectsRoots        func() []types.ProjectsDirectoryStatus
		composeFiles         map[string]string
		projectsDirectory    string
		composeFilesMu       sync.Mutex
		autoInjectEnv        bool
	}

	composeNameCache struct {
		byName map[string]string
		mu     sync.RWMutex
	}

	projectCleanupDecision struct {
		reason      string
		project     Project
		checkSource bool
	}

	tagStore struct {
		tx *gorm.DB
	}
)

// searchWithinRights searches the projects and returns the order to give them. The folders only count for a caller who may
// read every project: anyone else could guess them, one letter after the other.
func searchWithinRights(ctx context.Context, query *gorm.DB, params pagination.QueryParams) (*gorm.DB, string) {
	const byName = "name LIKE ? OR status LIKE ? OR " +
		"EXISTS (SELECT 1 FROM project_tags WHERE project_tags.project_id = projects.id AND LOWER(project_tags.name) LIKE ?)"
	pattern := "%" + strings.TrimSpace(params.Search) + "%"
	readsAll := middleware.AllowedProjectIDs(ctx, types.LocalDockerEnvironmentID, authz.PermProjectsRead) == nil
	switch {
	case pattern == "%%":
	case readsAll:
		query = query.Where(byName+" OR path LIKE ? OR COALESCE(dir_name, '') LIKE ?", pattern, pattern, strings.ToLower(pattern), pattern, pattern)
	default:
		query = query.Where(byName, pattern, pattern, strings.ToLower(pattern))
	}
	if !readsAll && strings.EqualFold(params.Sort, "path") {
		return query, ""
	}
	return query, params.Sort
}

// hideSettings keeps what shows an app and how it is doing, for a caller who may not change it: its files and settings
// hold its passwords. A caller who may not even read it sees less.
func hideSettings(ctx context.Context, items []types.Project) {
	ps, ok := middleware.PermissionsFromContext(ctx)
	if !ok {
		return
	}
	for i, item := range items {
		if ps.AllowsResource(authz.PermProjectsUpdate, types.LocalDockerEnvironmentID, authz.ResourceTypeProject, item.ID) {
			continue
		}
		if ps.AllowsResource(authz.PermProjectsRead, types.LocalDockerEnvironmentID, authz.ResourceTypeProject, item.ID) {
			items[i] = withoutSettings(item)
			continue
		}
		items[i] = types.Project{
			EnvironmentTag: item.EnvironmentTag,
			ID:             item.ID,
			Name:           item.Name,
			ComposeName:    item.ComposeName,
			Status:         item.Status,
			IconLightURL:   item.IconLightURL,
			IconDarkURL:    item.IconDarkURL,
			Tags:           item.Tags,
			CreatedAt:      item.CreatedAt,
			UpdatedAt:      item.UpdatedAt,
			ArchivedAt:     item.ArchivedAt,
			RunningCount:   item.RunningCount,
			ServiceCount:   item.ServiceCount,
			IsDiscovered:   item.IsDiscovered,
			IsArchived:     item.IsArchived,
		}
	}
}

func withoutSettings(item types.Project) types.Project {
	face := func(service composeTypes.ServiceConfig) composeTypes.ServiceConfig {
		return composeTypes.ServiceConfig{Name: service.Name, Image: service.Image, Ports: service.Ports}
	}
	item.ComposeContent, item.EnvContent, item.OverrideContent = "", "", ""
	item.IncludeFiles, item.Volumes, item.Networks = nil, nil, nil
	item.Services = slices.Clone(item.Services)
	for i, service := range item.Services {
		item.Services[i] = face(service)
	}
	item.RuntimeServices = slices.Clone(item.RuntimeServices)
	for i, service := range item.RuntimeServices {
		if service.ServiceConfig != nil {
			item.RuntimeServices[i].ServiceConfig = new(face(*service.ServiceConfig))
		}
	}
	return item
}

func (env *projectMetadataEnv) composeFile(projectID string, resolve func() (string, error)) (string, error) {
	if env == nil || projectID == "" {
		return resolve()
	}
	env.composeFilesMu.Lock()
	cached, ok := env.composeFiles[projectID]
	env.composeFilesMu.Unlock()
	if ok {
		return cached, nil
	}
	path, err := resolve()
	if err != nil {
		return "", err
	}
	env.composeFilesMu.Lock()
	env.composeFiles[projectID] = path
	env.composeFilesMu.Unlock()
	return path, nil
}

func (c *composeNameCache) projectID(normalizedName string) mo.Option[string] {
	if normalizedName == "" {
		return mo.None[string]()
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	projectID, ok := c.byName[normalizedName]
	return mo.TupleToOption(projectID, ok)
}

func (c *composeNameCache) put(normalizedName, projectID string) {
	if normalizedName == "" || projectID == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.byName[normalizedName] = projectID
}

func (c *composeNameCache) invalidate(normalizedName string) {
	if normalizedName == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.byName, normalizedName)
}

// replace keeps a copy, as the caller goes on reading its own map while others write to the cache.
func (c *composeNameCache) replace(byName map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.byName = maps.Clone(byName)
}

// knownServices drops services the Compose files no longer name: Compose rejects the whole command for one, and an empty list would mean every service.
func knownServices(model *composeTypes.Project, services []string) []string {
	all := model.AllServices()
	return slices.DeleteFunc(slices.Clone(services), func(name string) bool {
		_, ok := all[name]
		return !ok
	})
}

func deleteProjectWithTags(tx *gorm.DB, projectID string) error {
	if err := tx.Where("project_id = ?", projectID).Delete(&ProjectTag{}).Error; err != nil {
		return fmt.Errorf("delete project tags: %w", err)
	}
	if err := tx.Where("mode IN ? AND project_id = ?", GitOpsPushModes, projectID).Delete(&GitOpsSync{}).Error; err != nil {
		return fmt.Errorf("delete project git backups: %w", err)
	}
	if err := tx.Delete(&Project{}, "id = ?", projectID).Error; err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	// After the project row: that delete waits for an update check holding the row lock, so its rows are visible here.
	if err := tx.Where("project_id = ?", projectID).Delete(&imageupdate.ImageUpdateRecord{}).Error; err != nil {
		return fmt.Errorf("delete project image updates: %w", err)
	}
	return nil
}

func projectRecord(p Project) types.ProjectRecord {
	return types.ProjectRecord{
		ID:                 p.ID,
		Name:               p.Name,
		DirName:            p.DirName,
		Path:               p.Path,
		Status:             string(p.Status),
		StatusReason:       p.StatusReason,
		ServiceCount:       p.ServiceCount,
		RunningCount:       p.RunningCount,
		GitOpsManagedBy:    p.GitOpsManagedBy,
		ComposeProjectName: p.ComposeProjectName,
		BuildImageRefsJSON: p.BuildImageRefsJSON,
		ImageRefsJSON:      p.ImageRefsJSON,
		IsArchived:         p.IsArchived,
		ArchivedAt:         p.ArchivedAt,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}

func projectRecords(projectsList []Project) []types.ProjectRecord {
	records := make([]types.ProjectRecord, len(projectsList))
	for i, p := range projectsList {
		records[i] = projectRecord(p)
	}
	return records
}

func (s tagStore) CountTag(projectID, name string, source types.ProjectTagSource) (int64, error) {
	var count int64
	err := s.tx.Model(&ProjectTag{}).Where("project_id = ? AND name = ? AND source = ?", projectID, name, source).Count(&count).Error
	return count, err
}

func (s tagStore) CountSource(projectID string, source types.ProjectTagSource) (int64, error) {
	var count int64
	err := s.tx.Model(&ProjectTag{}).Where("project_id = ? AND source = ?", projectID, source).Count(&count).Error
	return count, err
}

func (s tagStore) StoredColor(name string) (types.ProjectTagColor, bool, error) {
	var row ProjectTag
	err := s.tx.Where("name = ?", name).Order("source DESC, color").First(&row).Error
	switch {
	case err == nil:
		return types.ProjectTagColor(row.Color), true, nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "", false, nil
	default:
		return "", false, err
	}
}

func (s tagStore) Insert(rows []types.ProjectTagAssignment) error {
	tagRows := make([]ProjectTag, 0, len(rows))
	for _, row := range rows {
		tagRows = append(tagRows, ProjectTag{ProjectID: row.ProjectID, Name: row.Name, Source: string(row.Source), Color: string(row.Color)})
	}
	return s.tx.Create(tagRows).Error
}

func (s tagStore) InsertIgnoringConflict(row types.ProjectTagAssignment) error {
	tagRow := ProjectTag{ProjectID: row.ProjectID, Name: row.Name, Source: string(row.Source), Color: string(row.Color)}
	return s.tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&tagRow).Error
}

func (s tagStore) DeleteTag(projectID, name string, source types.ProjectTagSource) error {
	return s.tx.Where("project_id = ? AND name = ? AND source = ?", projectID, name, source).Delete(&ProjectTag{}).Error
}

func (s tagStore) DeleteSource(projectID string, source types.ProjectTagSource) error {
	return s.tx.Where("project_id = ? AND source = ?", projectID, source).Delete(&ProjectTag{}).Error
}

func projectEnvDetails(ctx context.Context, projectPath string) (string, bool, error) {
	envState, err := projects.ReadProjectEnvState(ctx, projectPath)
	if err != nil {
		return "", false, fmt.Errorf("failed to read project env state: %w", err)
	}
	content, err := projectsync.ResolveStoredEffectiveEnvContent(envState)
	return content, envState.HasEffective || envState.HasGitSource || envState.HasOverride, err
}

// opensSharedFolders tells the Compose file of the project that shares folders. That project holds what people put there
// and what opens it.
func opensSharedFolders(compose string) bool {
	return strings.Contains(compose, types.FileSharingKey+":")
}

// holdsSharedFiles tells whether a folder of the project keeps files that people put there through the file sharing.
func holdsSharedFiles(ctx context.Context, projectPath string) (bool, error) {
	// An app whose files are gone or damaged can still be deleted.
	compose, _, _ := projects.ReadProjectFiles(ctx, projectPath, "")
	if !opensSharedFolders(compose) {
		return false, nil
	}
	held := false
	err := filepath.WalkDir(projectPath, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Dir(name) == filepath.Clean(projectPath) {
			return nil
		}
		held = true
		return filepath.SkipAll
	})
	return held, err
}
