package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/event"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

func (s *ProjectService) EnsureGitOpsProjectLinked(ctx context.Context, gitOpsSync *GitOpsSync, project *Project) error {
	if gitOpsSync == nil || project == nil {
		return errors.New("GitOps sync and project are required")
	}
	unlock, err := s.LockProject(ctx, "link GitOps project", project.ID)
	if err != nil {
		return err
	}
	defer unlock()

	var currentProject *Project
	var currentSync *GitOpsSync
	if linkErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		freshProject, readErr := LockProjectForSync(tx, project.ID)
		if readErr != nil {
			return readErr
		}
		if freshProject.Name != project.Name || filepath.Clean(freshProject.Path) != filepath.Clean(project.Path) ||
			kit.FromPtr(freshProject.DirName) != kit.FromPtr(project.DirName) ||
			kit.FromPtr(freshProject.ComposeProjectName) != kit.FromPtr(project.ComposeProjectName) ||
			freshProject.IsArchived != project.IsArchived ||
			kit.FromPtr(freshProject.GitOpsManagedBy) != kit.FromPtr(project.GitOpsManagedBy) {
			return common.Classify(common.ErrConflict, errors.New("project changed while waiting to link its GitOps sync"))
		}
		if freshProject.IsArchived {
			return common.ErrProjectArchived
		}
		if owner := kit.FromPtr(freshProject.GitOpsManagedBy); owner != "" && owner != gitOpsSync.ID {
			return common.Classify(common.ErrConflict, errors.New("project is already managed by a different GitOps sync"))
		}
		freshSync, syncErr := loadGitOpsSyncForLink(tx, gitOpsSync)
		if syncErr != nil {
			return syncErr
		}
		if targetErr := checkGitOpsLinkTarget(tx, freshSync, project.ID); targetErr != nil {
			return targetErr
		}
		if kit.FromPtr(freshSync.ProjectID) != freshProject.ID {
			linked := tx.Model(freshSync).Omit(clause.Associations).
				Where("id = ? AND COALESCE(project_id, '') = ?", freshSync.ID, kit.FromPtr(gitOpsSync.ProjectID)).
				Update("project_id", freshProject.ID)
			if linked.Error != nil {
				return fmt.Errorf("relink GitOps sync: %w", linked.Error)
			}
			if linked.RowsAffected != 1 {
				return common.Classify(common.ErrConflict, errors.New("GitOps project binding changed before relinking"))
			}
		}
		if kit.FromPtr(freshProject.GitOpsManagedBy) != freshSync.ID {
			linked := tx.Model(freshProject).
				Where("id = ? AND COALESCE(gitops_managed_by, '') = ?", freshProject.ID, kit.FromPtr(project.GitOpsManagedBy)).
				Update("gitops_managed_by", freshSync.ID)
			if linked.Error != nil {
				return fmt.Errorf("relink project to GitOps sync: %w", linked.Error)
			}
			if linked.RowsAffected != 1 {
				return common.Classify(common.ErrConflict, errors.New("project GitOps binding changed before relinking"))
			}
			if reloadErr := tx.First(freshProject, "id = ?", freshProject.ID).Error; reloadErr != nil {
				return reloadErr
			}
		}
		currentProject, currentSync = freshProject, freshSync
		return nil
	}); linkErr != nil {
		return linkErr
	}
	*project = *currentProject
	*gitOpsSync = linkedGitOpsSync(currentSync, project)
	s.composeNames.put(projects.NormalizeProjectName(project.Name), project.ID)
	return nil
}

func loadGitOpsSyncForLink(tx *gorm.DB, expected *GitOpsSync) (*GitOpsSync, error) {
	current := *expected
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ?", expected.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.Classify(common.ErrConflict, errors.New("GitOps sync no longer exists"))
		}
		return nil, fmt.Errorf("reload GitOps sync for project binding: %w", err)
	}
	if kit.FromPtr(current.ProjectID) != kit.FromPtr(expected.ProjectID) ||
		current.EnvironmentID != expected.EnvironmentID || current.RepositoryID != expected.RepositoryID ||
		current.Branch != expected.Branch || current.ProjectName != expected.ProjectName ||
		current.ComposePath != expected.ComposePath || current.ComposeOverridePath != expected.ComposeOverridePath ||
		current.SyncDirectory != expected.SyncDirectory ||
		cmp.Or(current.TargetType, "project") != cmp.Or(expected.TargetType, "project") ||
		cmp.Or(current.Mode, types.GitOpsSyncModeDeploy) != cmp.Or(expected.Mode, types.GitOpsSyncModeDeploy) {
		return nil, common.Classify(common.ErrConflict, errors.New("GitOps sync changed before linking its project"))
	}
	return &current, nil
}

func checkGitOpsLinkTarget(tx *gorm.DB, sync *GitOpsSync, projectID string) error {
	previousID := kit.FromPtr(sync.ProjectID)
	if previousID == "" || previousID == projectID {
		return nil
	}
	var count int64
	if err := tx.Model(&Project{}).Where("id = ?", previousID).Count(&count).Error; err != nil {
		return fmt.Errorf("check previous GitOps project: %w", err)
	}
	if count > 0 {
		return common.Classify(common.ErrConflict, errors.New("GitOps sync still references another existing project"))
	}
	return nil
}

func linkedGitOpsSync(gitOpsSync *GitOpsSync, project *Project) GitOpsSync {
	return GitOpsSync{ //exhaustruct:enforce
		BaseModel:              gitOpsSync.BaseModel,
		Environment:            gitOpsSync.Environment,
		Repository:             gitOpsSync.Repository,
		ProjectID:              &project.ID,
		Project:                project,
		SyncedFiles:            gitOpsSync.SyncedFiles,
		LastSyncAt:             gitOpsSync.LastSyncAt,
		LastSyncStatus:         gitOpsSync.LastSyncStatus,
		LastSyncError:          gitOpsSync.LastSyncError,
		LastSyncCommit:         gitOpsSync.LastSyncCommit,
		PendingRedeploy:        gitOpsSync.PendingRedeploy,
		PreDeployScriptPath:    gitOpsSync.PreDeployScriptPath,
		PreDeployRunnerImage:   gitOpsSync.PreDeployRunnerImage,
		PreDeployEnv:           gitOpsSync.PreDeployEnv,
		PreDeployExtraMounts:   gitOpsSync.PreDeployExtraMounts,
		EnvContent:             gitOpsSync.EnvContent,
		PreDeployLastRunAt:     gitOpsSync.PreDeployLastRunAt,
		PreDeployLastRunStatus: gitOpsSync.PreDeployLastRunStatus,
		PreDeployLastRunOutput: gitOpsSync.PreDeployLastRunOutput,
		Name:                   gitOpsSync.Name,
		EnvironmentID:          gitOpsSync.EnvironmentID,
		RepositoryID:           gitOpsSync.RepositoryID,
		Branch:                 gitOpsSync.Branch,
		ComposePath:            gitOpsSync.ComposePath,
		ComposeOverridePath:    gitOpsSync.ComposeOverridePath,
		TargetType:             gitOpsSync.TargetType,
		ProjectName:            gitOpsSync.ProjectName,
		PreDeployNetworkMode:   gitOpsSync.PreDeployNetworkMode,
		SyncInterval:           gitOpsSync.SyncInterval,
		MaxSyncFiles:           gitOpsSync.MaxSyncFiles,
		MaxSyncTotalSize:       gitOpsSync.MaxSyncTotalSize,
		MaxSyncBinarySize:      gitOpsSync.MaxSyncBinarySize,
		PreDeployTimeoutSec:    gitOpsSync.PreDeployTimeoutSec,
		AutoSync:               gitOpsSync.AutoSync,
		SyncDirectory:          gitOpsSync.SyncDirectory,
		PullImageAfterSync:     gitOpsSync.PullImageAfterSync,
		RedeployAfterSync:      gitOpsSync.RedeployAfterSync,
		RedeployPolicy:         gitOpsSync.RedeployPolicy,
		Mode:                   gitOpsSync.Mode,
		BackupDirectory:        gitOpsSync.BackupDirectory,
		BackupPaths:            gitOpsSync.BackupPaths,
		BackupOnSave:           gitOpsSync.BackupOnSave,
		BackupPending:          gitOpsSync.BackupPending,
		BackupPendingSince:     gitOpsSync.BackupPendingSince,
		BackupConflict:         gitOpsSync.BackupConflict,
		BackupFailureReason:    gitOpsSync.BackupFailureReason,
		LastBackupAt:           gitOpsSync.LastBackupAt,
		LastBackupSnapshot:     gitOpsSync.LastBackupSnapshot,
	}
}

func (s *ProjectService) CreateGitOpsManagedProject(ctx context.Context, req GitOpsProjectRequest) error {
	if req.Sync == nil || req.Project == nil {
		return errors.New("GitOps sync and project are required")
	}
	created := Project{ //exhaustruct:enforce
		BaseModel: database.BaseModel{
			ID:        cmp.Or(req.Project.ID, uuid.New().String()),
			CreatedAt: req.Project.CreatedAt,
			UpdatedAt: req.Project.UpdatedAt,
		},
		Name:               req.Project.Name,
		DirName:            req.Project.DirName,
		Path:               req.Project.Path,
		Status:             req.Project.Status,
		StatusReason:       req.Project.StatusReason,
		ServiceCount:       req.Project.ServiceCount,
		RunningCount:       req.Project.RunningCount,
		GitOpsManagedBy:    &req.Sync.ID,
		ComposeProjectName: req.Project.ComposeProjectName,
		ImageRefsJSON:      req.Project.ImageRefsJSON,
		BuildImageRefsJSON: req.Project.BuildImageRefsJSON,
		IsArchived:         req.Project.IsArchived,
		ArchivedAt:         req.Project.ArchivedAt,
	}
	unlock, err := s.LockProject(ctx, "create GitOps project", created.ID)
	if err != nil {
		return err
	}
	defer unlock()
	// Imports take the project lock before syncMu; scans never wait on a project lock.
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	var currentSync *GitOpsSync
	var rollbackFiles func(context.Context) error
	if createErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		freshSync, syncErr := loadGitOpsSyncForLink(tx, req.Sync)
		if syncErr != nil {
			return syncErr
		}
		if targetErr := checkGitOpsLinkTarget(tx, freshSync, created.ID); targetErr != nil {
			return targetErr
		}
		if req.PromoteFiles != nil {
			var promoteErr error
			rollbackFiles, promoteErr = req.PromoteFiles(ctx)
			if promoteErr != nil {
				return fmt.Errorf("promote GitOps project directory: %w", promoteErr)
			}
		}
		if insertErr := tx.Create(&created).Error; insertErr != nil {
			return fmt.Errorf("create GitOps-managed project: %w", insertErr)
		}
		linked := tx.Model(freshSync).Omit(clause.Associations).
			Where("id = ? AND COALESCE(project_id, '') = ?", freshSync.ID, kit.FromPtr(req.Sync.ProjectID)).
			Update("project_id", created.ID)
		if linked.Error != nil {
			return fmt.Errorf("link GitOps sync to created project: %w", linked.Error)
		}
		if linked.RowsAffected != 1 {
			return common.Classify(common.ErrConflict, errors.New("GitOps project binding changed before creation"))
		}
		currentSync = freshSync
		return nil
	}); createErr != nil {
		if rollbackFiles != nil {
			if rollbackErr := rollbackFiles(context.WithoutCancel(ctx)); rollbackErr != nil {
				return errors.Join(createErr, fmt.Errorf("remove uncommitted GitOps project directory: %w", rollbackErr))
			}
		}
		return createErr
	}
	*req.Project = created
	*req.Sync = linkedGitOpsSync(currentSync, req.Project)
	s.composeNames.put(projects.NormalizeProjectName(created.Name), created.ID)
	if tagsErr := s.reconcileComposeTagsForProject(ctx, req.Project, types.ComposeIdentity{}, nil); tagsErr != nil {
		slog.WarnContext(ctx, "failed to reconcile Compose project tags during GitOps project creation", "projectId", created.ID, "error", tagsErr)
	}
	if !req.SkipEvent {
		s.logProjectEvent(
			ctx, event.EventTypeProjectCreate, created.ID, created.Name, req.Actor,
			database.JSON{"action": "create", "projectID": created.ID, "projectName": created.Name, "path": created.Path},
			"could not log project creation",
		)
	}
	return nil
}
