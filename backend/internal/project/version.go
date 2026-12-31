package project

import (
	"context"
	"fmt"
	"io"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// BuildVersion builds the images that another Compose file of a project describes. The project runs on, with its own.
func (s *ProjectService) BuildVersion(ctx context.Context, projectID, compose, env string, progress io.Writer, user types.Actor) error {
	built, err := s.getMutableProject(ctx, projectID)
	if err != nil {
		return err
	}
	projectsDirectory, err := s.GetProjectsDirectory(ctx)
	if err != nil {
		return fmt.Errorf("get the projects directory: %w", err)
	}
	model, err := projects.LoadComposeProjectFromContent(ctx, types.ComposeContentOptions{
		ProjectName: projects.SanitizeProjectName(built.Name), ComposeContent: compose, EnvContent: env, WorkingDir: built.Path, ProjectsDirectory: projectsDirectory,
	})
	if err != nil {
		return fmt.Errorf("read the new version of %s: %w", built.Name, err)
	}
	return s.composeCoordinator.BuildServices(ctx, projectID, model, types.ProjectBuildOptions{}, progress, s.deployment.ImageOperations(&user, nil, nil))
}

// RewriteProject gives a project the files made from those that it has. Nobody else changes them meanwhile.
func (s *ProjectService) RewriteProject(ctx context.Context, projectID string, user types.Actor, rewrite func(compose, env string) (string, string, error)) error {
	unlock, err := s.LockProject(ctx, "rewrite project", projectID)
	if err != nil {
		return err
	}
	defer unlock()
	rewritten, err := s.getMutableProject(ctx, projectID)
	if err != nil {
		return err
	}
	compose, env, err := projects.ReadProjectFiles(ctx, rewritten.Path, "")
	if err != nil {
		return fmt.Errorf("read the files of %s: %w", rewritten.Name, err)
	}
	compose, env, err = rewrite(compose, env)
	if err != nil {
		return err
	}
	_, err = s.updateProject(ctx, projectID, nil, &compose, &env, nil, user)
	return err
}

// DeployBackedUpProject starts a project whose data someone backed up already, if they had to be.
func (s *ProjectService) DeployBackedUpProject(ctx context.Context, projectID string, user types.Actor, options *types.ProjectDeployOptions) error {
	unlock, err := s.LockProject(ctx, "deploy project", projectID)
	if err != nil {
		return err
	}
	defer unlock()
	return s.deployProject(ctx, projectID, user, options, nil)
}

// OnTrial tells whether a project is a copy on which an app is tried.
func (s *ProjectService) OnTrial(ctx context.Context, projectID string) (bool, error) {
	copies, err := s.hostingSpaces.Copies(ctx)
	_, trying := copies[projectID]
	return trying, err
}
