package updater

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/refs"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/imageupdate"
	"getarcane.dev/arcane/v3/internal/scheduler/jobcontext"
	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/types/v3"
)

// withoutFollowed leaves out the updates of the apps that follow a repository. The next version of such an app is another image,
// which its project names: the engine cannot replace it under the same name.
func (s *UpdaterService) withoutFollowed(ctx context.Context, records []imageupdate.ImageUpdateRecord) ([]imageupdate.ImageUpdateRecord, error) {
	fromSource := func(record imageupdate.ImageUpdateRecord) bool {
		return record.UpdateType == imageupdate.UpdateTypeSource
	}
	if !slices.ContainsFunc(records, fromSource) {
		return records, nil
	}
	listed, err := s.deps.Docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ImageListResult, error) {
		return dockerClient.ImageList(ctx, mobyClient.ImageListOptions{Filters: make(mobyClient.Filters).Add("label", imageref.SourceBranchLabel)})
	})
	if err != nil {
		return nil, fmt.Errorf("list the images of apps from a repository: %w", err)
	}
	followed := map[string]bool{}
	for _, image := range listed.Items {
		followed[image.ID] = true
		for _, tag := range image.RepoTags {
			followed[refs.NormalizeImageUpdateRef(tag)] = true
		}
	}
	return slices.DeleteFunc(records, func(record imageupdate.ImageUpdateRecord) bool {
		return fromSource(record) &&
			(followed[record.ID] || followed[record.ImageID] || followed[refs.NormalizeImageUpdateRef(record.Repository+":"+record.Tag)])
	}), nil
}

// followers returns the containers that run an app from a repository among those asked for, by compose project.
func (s *UpdaterService) followers(ctx context.Context, containerIDs []string) (map[string][]mobyContainer.Summary, error) {
	if len(containerIDs) == 0 {
		return nil, nil
	}
	containers, _, _, _, err := s.deps.Docker.GetAllContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	found := map[string][]mobyContainer.Summary{}
	for _, summary := range containers {
		project := docker.ComposeProjectLabel(summary.Labels)
		if project == "" || summary.Labels[imageref.SourceBranchLabel] == "" {
			continue
		}
		for _, wanted := range containerIDs {
			if isContainer(summary, wanted) {
				found[project] = append(found[project], summary)
				break
			}
		}
	}
	return found, nil
}

// moveFollowers brings apps from a repository to its newest version, and adds what came of it to the result of the run.
func (s *UpdaterService) moveFollowers(ctx context.Context, followers map[string][]mobyContainer.Summary, options types.UpdaterOptions, out *types.UpdaterResult) error {
	var failures []error
	for project, containers := range followers {
		status, reason, move := s.moveFollower(ctx, project, options)
		run := types.RunStatusSucceeded
		switch status {
		case types.UpdaterStatusFailed:
			run = types.RunStatusFailed
			failures = append(failures, fmt.Errorf("%s: %s", project, reason))
			out.Failed += len(containers)
		case types.UpdaterStatusSkipped:
			run = types.RunStatusSkipped
			out.Skipped += len(containers)
		case types.UpdaterStatusUpdated:
			out.Updated += len(containers)
		}
		out.Checked += len(containers)
		moved := &types.UpdaterResult{}
		for _, summary := range containers {
			name := summary.ID
			if len(summary.Names) > 0 {
				name = strings.TrimPrefix(summary.Names[0], "/")
			}
			moved.Items = append(moved.Items, types.UpdaterResourceResult{ //exhaustruct:enforce
				OldImages:       map[string]string{"main": cmp.Or(move.From, summary.Image)},
				NewImages:       map[string]string{"main": cmp.Or(move.To, summary.Image)},
				Details:         nil,
				ResourceID:      summary.ID,
				ResourceName:    name,
				ResourceType:    "container",
				Status:          status,
				Error:           reason,
				UpdateAvailable: status != types.UpdaterStatusUpToDate && status != types.UpdaterStatusSkipped,
				UpdateApplied:   status == types.UpdaterStatusUpdated,
			})
			if err := jobcontext.Progress(ctx, types.TargetOutcome{ID: summary.ID, ResourceType: "container", Status: run, Message: reason}); err != nil {
				return errors.Join(append(failures, err)...)
			}
		}
		s.logResultItems(ctx, moved)
		out.Items = append(out.Items, moved.Items...)
	}
	if len(failures) > 0 {
		out.Success = false
	}
	return nil
}

func (s *UpdaterService) moveFollower(ctx context.Context, composeName string, options types.UpdaterOptions) (status, reason string, move types.OriginMove) {
	project, err := s.deps.Projects.GetProjectByComposeName(ctx, composeName)
	if err != nil {
		return types.UpdaterStatusFailed, err.Error(), move
	}
	if options.DryRun {
		return types.UpdaterStatusSkipped, "dry run", move
	}
	if move, err = s.deps.Projects.MoveToLatest(ctx, project.ID, s.deps.SystemUser); err != nil {
		return types.UpdaterStatusFailed, err.Error(), move
	}
	switch move.To {
	case "":
		return types.UpdaterStatusSkipped, "this app does not follow its repository", move
	case move.From:
		return types.UpdaterStatusUpToDate, "", move
	}
	return types.UpdaterStatusUpdated, "", move
}
