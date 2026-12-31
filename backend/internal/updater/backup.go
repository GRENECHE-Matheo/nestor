package updater

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	mobyContainer "github.com/moby/moby/api/types/container"

	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/labels"
	"kit.getarcane.app/updater/refs"

	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/types/v3"
)

type (
	// updateTargets are the containers that a run of updates downloads each image for, and what came of the backups made
	// before these downloads, by project.
	updateTargets struct {
		containers map[string][]string
		backups    map[string]error
		mu         sync.Mutex
	}

	updateTargetsKey struct{}
	// updatedContainerKey is for a run that updates a single container, whichever image it downloads.
	updatedContainerKey struct{}
)

func (t *updateTargets) add(imageRef string, containerIDs []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	name := refs.NormalizeImageUpdateRef(imageRef)
	t.containers[name] = append(t.containers[name], containerIDs...)
}

// backUpBeforePull backs up the projects that an image is about to be downloaded for. Doing so before the download leaves
// the time limits of the update alone, and an image that a refused update would have moved stays where it is.
func (s *UpdaterService) backUpBeforePull(ctx context.Context, imageRef string) error {
	targets, ok := ctx.Value(updateTargetsKey{}).(*updateTargets)
	if !ok {
		return nil
	}
	name := refs.NormalizeImageUpdateRef(imageRef)
	targets.mu.Lock()
	wanted := slices.Clone(targets.containers[name])
	targets.mu.Unlock()
	single, _ := ctx.Value(updatedContainerKey{}).(string)
	if single == "" && len(wanted) == 0 {
		return nil
	}
	containers, _, _, _, err := s.deps.Docker.GetAllContainers(ctx)
	if err != nil {
		return err
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	everyone, _ := ctx.Value(ignoreSettingsExclusionsKey{}).(bool)
	policy := s.deps.Settings.AutoUpdatePolicy(ctx)
	begins := map[string]types.ProjectUpdateStart{}
	for _, summary := range containers {
		composeName := docker.ComposeProjectLabel(summary.Labels)
		// The engine leaves alone what does not run, or is kept out of the updates.
		listed := slices.Contains(wanted, summary.ID) && summary.State == mobyContainer.StateRunning &&
			(everyone || (!labels.IsUpdateDisabled(summary.Labels) && policy.Allows(summary.Labels, summary.Names)))
		if composeName == "" || (!listed && !isContainer(summary, single)) {
			continue
		}
		project, projectErr := s.deps.Projects.GetProjectByComposeName(ctx, composeName)
		if projectErr != nil || project == nil {
			// Nestor cannot back up what it does not manage.
			continue
		}
		// A container that is updated on request may run the newest image already.
		certain := listed || refs.NormalizeImageUpdateRef(imageref.ConfiguredImage(ctx, dockerClient, summary)) != name
		begins[project.ID] = types.ProjectUpdateStart{
			User: s.deps.SystemUser, ProjectID: project.ID, Certain: certain || begins[project.ID].Certain, Downloads: true,
		}
	}
	var refused []error
	for projectID, begin := range begins {
		backupErr, done := targets.backup(projectID)
		if !done {
			backupErr = s.deps.Projects.BeforeUpdate(ctx, begin)
			if backupErr != nil || begin.Certain {
				targets.mu.Lock()
				targets.backups[projectID] = backupErr
				targets.mu.Unlock()
			}
		}
		if backupErr != nil {
			refused = append(refused, backupErr)
		}
	}
	if len(refused) > 0 && len(refused) == len(begins) {
		return errors.Join(refused...)
	}
	return nil
}

func (t *updateTargets) backup(projectID string) (err error, done bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	err, done = t.backups[projectID]
	return err, done
}

// backedUp tells whether a run of updates already backed up a project, or why it could not.
func backedUp(ctx context.Context, projectID string) (bool, error) {
	targets, ok := ctx.Value(updateTargetsKey{}).(*updateTargets)
	if !ok {
		return false, nil
	}
	err, done := targets.backup(projectID)
	return done, err
}

func isContainer(summary mobyContainer.Summary, ref string) bool {
	return ref != "" && (strings.HasPrefix(summary.ID, ref) || slices.ContainsFunc(summary.Names, func(name string) bool {
		return strings.TrimPrefix(name, "/") == ref
	}))
}
