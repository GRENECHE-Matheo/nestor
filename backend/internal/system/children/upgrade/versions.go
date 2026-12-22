package upgrade

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyImage "github.com/moby/moby/api/types/image"
	mobyClient "github.com/moby/moby/client"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/version"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/types/v3"
)

const (
	imageSourceLabel = "org.opencontainers.image.source"
	untaggedImage    = "<none>:<none>"
)

// RemoveOldVersions deletes the images Nestor's updates left on this server. It keeps the version that runs and the
// one before it, to be able to go back.
func (s *Service) RemoveOldVersions(ctx context.Context) (int, error) {
	if !selfcontainer.RunningInContainer() {
		return 0, nil
	}
	current, err := s.dockerService.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil {
		return 0, fmt.Errorf("find Nestor's container: %w", err)
	}
	images, err := s.dockerService.Call(ctx, dockerInternal.TimeoutImage, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ImageListResult, error) {
		return cli.ImageList(ctx, mobyClient.ImageListOptions{
			Filters: make(mobyClient.Filters).Add("label", imageSourceLabel+"="+version.RepositoryURL),
		})
	})
	if err != nil {
		return 0, fmt.Errorf("list Nestor's images: %w", err)
	}
	containers, err := s.dockerService.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return 0, fmt.Errorf("list the containers: %w", err)
	}
	removed := 0
	var failures []error
	for _, id := range oldVersions(images.Items, containers.Items, current.Image) {
		if removeErr := s.imageService.RemoveImage(ctx, id, false, types.SystemUser); removeErr != nil {
			failures = append(failures, removeErr)
			continue
		}
		removed++
	}
	return removed, errors.Join(failures...)
}

// oldVersions returns Nestor's images that are older than the version before the one that runs. An image that has a
// name was kept on purpose, and one that a container uses cannot go.
func oldVersions(images []mobyImage.Summary, containers []mobyContainer.Summary, currentID string) []string {
	newestFirst := slices.SortedStableFunc(slices.Values(images), func(a, b mobyImage.Summary) int {
		return cmp.Compare(b.Created, a.Created)
	})
	current := slices.IndexFunc(newestFirst, func(image mobyImage.Summary) bool { return image.ID == currentID })
	if current < 0 {
		return nil
	}
	var old []string
	for _, image := range newestFirst[min(current+2, len(newestFirst)):] {
		named := slices.ContainsFunc(image.RepoTags, func(tag string) bool { return tag != untaggedImage })
		used := slices.ContainsFunc(containers, func(container mobyContainer.Summary) bool { return container.ImageID == image.ID })
		if !named && !used {
			old = append(old, image.ID)
		}
	}
	return old
}
