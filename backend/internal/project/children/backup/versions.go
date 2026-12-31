package backup

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/refs"

	"getarcane.dev/arcane/v3/internal/common"
	registryInternal "getarcane.dev/arcane/v3/internal/registry"
	"getarcane.dev/arcane/v3/pkg/imageref"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// imageSwap gives a name that a project knows an image by back to the image it had when the project was backed up.
	imageSwap struct {
		Former  types.ProjectImage `json:"former"`
		Current types.ProjectImage `json:"current"`
	}

	// versionPlan is what a restore does of the versions of a project.
	versionPlan struct {
		Swaps []imageSwap `json:"swaps,omitempty"`
		// Former are the images of the backup, and Named what the files called them before the restore.
		Former []types.ProjectImage `json:"former,omitempty"`
		Named  []types.ProjectImage `json:"named,omitempty"`
		// Back are the images that run again instead of those in Left, and Shared the names left alone.
		Back   []types.ProjectImage `json:"back,omitempty"`
		Left   []types.ProjectImage `json:"left,omitempty"`
		Shared []string             `json:"shared,omitempty"`
	}

	// leftVersions are the images a project went back from.
	leftVersions struct {
		ComposeName string               `json:"composeName"`
		Images      []types.ProjectImage `json:"images"`
	}
)

const (
	leftPrefix    = "project-left-versions:"
	stoppedPrefix = "project-stopped-versions:"
	// baseNameLabel names the distribution an image is built on, when that one also left its own version there.
	baseNameLabel  = "org.opencontainers.image.ref.name"
	longestVersion = 40
)

// imagesOf tells which image each service of a project runs, or the one it would start with when it has no container. The
// name of an image may already lead to a newer one than the container runs.
func (s *Service) imagesOf(ctx context.Context, project types.Project) ([]types.ProjectImage, error) {
	containers, err := s.containersOf(ctx, project.ComposeName)
	if err != nil {
		return nil, err
	}
	used := make(map[string]types.ProjectImage, len(project.Services))
	built := make(map[string]bool, len(project.Services))
	for _, service := range project.Services {
		used[service.Name] = types.ProjectImage{Service: service.Name, Ref: service.Image}
		// Docker gives a digest to an image that was built here too, though no registry has it.
		built[service.Name] = service.Build != nil
	}
	if len(containers) == 0 {
		stopped, stoppedErr := s.stoppedVersions(ctx, project.ID)
		if stoppedErr != nil {
			return nil, stoppedErr
		}
		for _, image := range stopped {
			used[image.Service] = image
		}
	}
	for _, container := range containers {
		config := container.Config
		if config == nil || config.Labels[api.OneoffLabel] == "True" || config.Labels[projects.JobRunLabel] != "" {
			continue
		}
		if service := docker.ComposeServiceLabel(config.Labels); service != "" {
			ref := kit.Ternary(refs.IsImageIDLikeReference(config.Image), used[service].Ref, config.Image)
			used[service] = types.ProjectImage{Service: service, Ref: ref, ID: container.Image}
		}
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	images := make([]types.ProjectImage, 0, len(used))
	for _, service := range slices.Sorted(maps.Keys(used)) {
		image := used[service]
		if image.Ref == "" {
			continue
		}
		known, inspectErr := inspectImage(ctx, dockerClient, image, cmp.Or(image.ID, image.Ref))
		if inspectErr != nil {
			return nil, inspectErr
		}
		if known.ID == "" {
			continue
		}
		if built[service] {
			known.Digest = ""
		}
		images = append(images, known)
	}
	return images, nil
}

// RememberVersions notes which images a project runs, as nothing else tells once it has no container left.
func (s *Service) RememberVersions(ctx context.Context, projectID string) {
	err := func() error {
		project, err := s.deps.Project(ctx, projectID, projectDetails)
		if err != nil || project.ComposeName == "" {
			return err
		}
		containers, err := s.containersOf(ctx, project.ComposeName)
		if err != nil || len(containers) == 0 {
			return err
		}
		images, err := s.imagesOf(ctx, project)
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(images)
		if err != nil {
			return err
		}
		return s.deps.KV.Set(ctx, stoppedPrefix+projectID, string(encoded))
	}()
	if err != nil {
		slog.WarnContext(ctx, "Could not note which versions a project runs", "projectId", projectID, "error", err)
	}
}

// stoppedVersions returns the images that a project without containers ran last, if they are known.
func (s *Service) stoppedVersions(ctx context.Context, projectID string) ([]types.ProjectImage, error) {
	images, err := s.deps.KV.GetTyped(ctx, stoppedPrefix+projectID, nil, decode[[]types.ProjectImage])
	if err != nil {
		return nil, fmt.Errorf("read the versions of the stopped project: %w", err)
	}
	return images, nil
}

// inspectImage completes what is known of an image. One that is not on this server keeps what it had.
func inspectImage(ctx context.Context, dockerClient *mobyClient.Client, image types.ProjectImage, name string) (types.ProjectImage, error) {
	inspected, err := dockerClient.ImageInspect(ctx, name)
	if errdefs.IsNotFound(err) {
		return image, nil
	}
	if err != nil {
		return types.ProjectImage{}, fmt.Errorf("inspect image %s: %w", name, err)
	}
	var labels map[string]string
	if inspected.Config != nil {
		labels = inspected.Config.Labels
	}
	digest := ""
	if digests := imageref.RepositoryDigests(inspected.RepoDigests, image.Ref); len(digests) > 0 {
		digest = digests[0]
	} else if inspected.Descriptor != nil {
		// Docker forgets where an image comes from once its name leads to a newer one, but not what registries know it by.
		digest = inspected.Descriptor.Digest.String()
	}
	return types.ProjectImage{ //exhaustruct:enforce
		Service: image.Service,
		Ref:     image.Ref,
		ID:      inspected.ID,
		Digest:  digest,
		Version: imageVersion(labels, image.Ref),
	}, nil
}

// imageVersion returns the version people know an image by, or nothing when it only tells that it is the latest one.
func imageVersion(labels map[string]string, ref string) string {
	telling := func(version string) bool {
		return version != "" && len(version) <= longestVersion && strings.ContainsFunc(version, unicode.IsDigit)
	}
	if version := labels[registryInternal.OCIImageVersionLabel]; telling(version) && labels[baseNameLabel] != "ubuntu" {
		return version
	}
	name, err := refs.NormalizeReference(ref)
	if err != nil || !telling(name.Tag) || !unicode.IsDigit(rune(strings.TrimPrefix(name.Tag, "v")[0])) {
		return ""
	}
	return name.Tag
}

func sameImage(a, b types.ProjectImage) bool {
	return (a.ID != "" && a.ID == b.ID) || (a.Digest != "" && a.Digest == b.Digest)
}

// sameImages tells whether a project ran the same images at two moments.
func sameImages(before, now []types.ProjectImage) bool {
	return len(before) == len(now) && !slices.ContainsFunc(now, func(image types.ProjectImage) bool {
		return !slices.ContainsFunc(before, func(former types.ProjectImage) bool {
			return former.Service == image.Service && sameImage(former, image)
		})
	})
}

// settleVersions works out which images a restore brings back, and makes sure that they are on this server while the
// project still runs.
func (s *Service) settleVersions(ctx context.Context, project types.Project, former []types.ProjectImage, user types.Actor, report func(context.Context, string)) (versionPlan, error) {
	if len(former) == 0 {
		return versionPlan{}, nil
	}
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return versionPlan{}, err
	}
	current, err := s.imagesOf(ctx, project)
	if err != nil {
		return versionPlan{}, err
	}
	runs := func(service string) types.ProjectImage {
		index := slices.IndexFunc(current, func(image types.ProjectImage) bool { return image.Service == service })
		if index < 0 {
			return types.ProjectImage{}
		}
		return current[index]
	}
	settled := versionPlan{Former: former, Named: make([]types.ProjectImage, 0, len(project.Services))}
	for _, service := range project.Services {
		settled.Named = append(settled.Named, types.ProjectImage{Service: service.Name, Ref: service.Image})
	}
	comes := map[string]bool{}
	for _, image := range former {
		// A name that holds a digest always leads to the same image.
		name := refs.NormalizeImageUpdateRef(image.Ref)
		if name == "" {
			continue
		}
		now := runs(image.Service)
		if _, seen := comes[name]; !seen {
			tagged, inspectErr := inspectImage(ctx, dockerClient, types.ProjectImage{Service: image.Service, Ref: image.Ref}, image.Ref)
			if inspectErr != nil {
				return versionPlan{}, inspectErr
			}
			// What ran comes back when the restore fails, even if a newer image is there already.
			if refs.NormalizeImageUpdateRef(now.Ref) == name {
				tagged = now
			}
			shared, sharedErr := s.runsElsewhere(ctx, dockerClient, project.ComposeName, image)
			if sharedErr != nil {
				return versionPlan{}, sharedErr
			}
			if shared {
				comes[name] = false
				if !sameImage(tagged, image) {
					report(ctx, image.Ref+" stays at its current version, as another app runs it too")
					settled.Shared = append(settled.Shared, image.Ref)
				}
				continue
			}
			found, fetchErr := s.fetch(ctx, dockerClient, image, user, report)
			if fetchErr != nil {
				return versionPlan{}, fetchErr
			}
			comes[name] = found.ID != ""
			if comes[name] {
				settled.Swaps = append(settled.Swaps, imageSwap{Former: found, Current: tagged})
			}
		}
		if comes[name] && now.ID != "" && !sameImage(now, image) {
			settled.Back, settled.Left = append(settled.Back, image), append(settled.Left, now)
		}
	}
	return settled, nil
}

// fetch makes sure that an image to bring back is on this server, downloading it when it is gone. It returns none for an
// image built here that is gone, as deploying the project builds it again.
func (s *Service) fetch(
	ctx context.Context, dockerClient *mobyClient.Client, former types.ProjectImage, user types.Actor, report func(context.Context, string),
) (types.ProjectImage, error) {
	_, err := dockerClient.ImageInspect(ctx, former.ID)
	if err == nil {
		return former, nil
	}
	if !errdefs.IsNotFound(err) {
		return types.ProjectImage{}, fmt.Errorf("inspect image %s: %w", former.ID, err)
	}
	if former.Digest == "" {
		report(ctx, former.Ref+" was built on this server and its earlier version is gone, so it is built again")
		return types.ProjectImage{}, nil
	}
	pinned, err := pinnedRef(former)
	if err != nil {
		return types.ProjectImage{}, err
	}
	report(ctx, strings.Join(slices.DeleteFunc([]string{"Downloading", former.Ref, former.Version}, func(part string) bool { return part == "" }), " "))
	if pullErr := s.deps.PullImage(ctx, pinned, user); pullErr != nil {
		return types.ProjectImage{}, &codedError{code: types.ProjectBackupErrorVersion, about: cmp.Or(former.Version, former.Ref), error: common.Classify(common.ErrUnavailable, fmt.Errorf(
			"the version of %s that the backup was made with cannot be downloaded anymore: %w", former.Ref, pullErr,
		))}
	}
	return inspectImage(ctx, dockerClient, types.ProjectImage{Service: former.Service, Ref: former.Ref, Digest: former.Digest}, pinned)
}

// BringVersions gives a project restored as a new one the images of its backup, and returns those to deploy it with, by
// name. It goes without those it cannot have.
func (s *Service) BringVersions(ctx context.Context, projectID string, former []types.ProjectImage, user types.Actor, report func(context.Context, string)) map[string]string {
	images, err := func() ([]types.ProjectImage, error) {
		if err := s.nameInFiles(ctx, projectID, former); err != nil {
			return nil, err
		}
		project, err := s.deps.Project(ctx, projectID, projectDetails)
		if err != nil {
			return nil, err
		}
		settled, err := s.settleVersions(ctx, project, former, user, report)
		if err != nil {
			return nil, err
		}
		return settled.images(true), s.name(ctx, settled.images(true))
	}()
	if err != nil {
		report(ctx, "The project starts with the current versions of its images: "+err.Error())
		return nil
	}
	return pinned(images)
}

// nameInFiles makes the files of a project name the given images. Those of a backup may name others already, when someone
// changed them before the update that the backup came with.
func (s *Service) nameInFiles(ctx context.Context, projectID string, images []types.ProjectImage) error {
	project, err := s.deps.Project(ctx, projectID, projectDetails)
	if err != nil {
		return err
	}
	changes := map[string]string{}
	about := ""
	for _, service := range project.Services {
		index := slices.IndexFunc(images, func(image types.ProjectImage) bool { return image.Service == service.Name })
		if index < 0 || service.Build != nil || service.Image == "" {
			continue
		}
		wanted := refs.NormalizeImageUpdateRef(images[index].Ref)
		if wanted != "" && wanted != refs.NormalizeImageUpdateRef(service.Image) {
			changes[service.Name] = images[index].Ref
			about = cmp.Or(about, images[index].Version, images[index].Ref)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	if err = s.deps.NameImages(ctx, project, changes); err != nil {
		return &codedError{
			code:  types.ProjectBackupErrorNamed,
			about: about,
			error: common.Classify(common.ErrConflict, fmt.Errorf("the files of the project name another version than the one it ran, and could not be changed: %w", err)),
		}
	}
	return nil
}

// runsElsewhere tells whether another app uses another image of the same name: giving the name to an older one would take
// that app back too, without its data, the next time it is deployed.
func (s *Service) runsElsewhere(ctx context.Context, dockerClient *mobyClient.Client, composeName string, image types.ProjectImage) (bool, error) {
	listed, err := dockerClient.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return false, fmt.Errorf("list the containers that run %s: %w", image.Ref, err)
	}
	name := refs.NormalizeImageUpdateRef(image.Ref)
	for _, container := range listed.Items {
		if docker.ComposeProjectLabel(container.Labels) != composeName && container.ImageID != image.ID &&
			refs.NormalizeImageUpdateRef(imageref.ConfiguredImage(ctx, dockerClient, container)) == name {
			return true, nil
		}
	}
	// A stopped app has no container, but its files still name the image.
	others, err := s.deps.Projects(ctx)
	if err != nil {
		return false, err
	}
	for _, other := range others {
		otherName := cmp.Or(kit.FromPtr(other.ComposeProjectName), other.Name)
		if otherName == composeName || !slices.ContainsFunc(projects.ParseImageRefsJSON(other.ImageRefsJSON), func(ref string) bool { return refs.NormalizeImageUpdateRef(ref) == name }) ||
			slices.ContainsFunc(listed.Items, func(container mobyContainer.Summary) bool {
				return docker.ComposeProjectLabel(container.Labels) == otherName
			}) {
			continue
		}
		stopped, stoppedErr := s.stoppedVersions(ctx, other.ID)
		if stoppedErr != nil {
			return false, stoppedErr
		}
		if !slices.ContainsFunc(stopped, func(ran types.ProjectImage) bool {
			return refs.NormalizeImageUpdateRef(ran.Ref) == name && sameImage(ran, image)
		}) {
			return true, nil
		}
	}
	return false, nil
}

func pinnedRef(image types.ProjectImage) (string, error) {
	name, err := refs.NormalizeReference(image.Ref)
	if err != nil {
		return "", err
	}
	return name.RegistryHost + "/" + name.Repository + "@" + image.Digest, nil
}

// images returns those that a project runs once a restore is done, or once it is undone.
func (v versionPlan) images(back bool) []types.ProjectImage {
	images := make([]types.ProjectImage, 0, len(v.Swaps))
	for _, swap := range v.Swaps {
		images = append(images, kit.Ternary(back, swap.Former, swap.Current))
	}
	return images
}

// name gives each image the name its project knows it by.
func (s *Service) name(ctx context.Context, images []types.ProjectImage) error {
	dockerClient, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	for _, image := range images {
		if image.ID == "" {
			continue
		}
		if _, tagErr := dockerClient.ImageTag(ctx, mobyClient.ImageTagOptions{Source: image.ID, Target: image.Ref}); tagErr != nil {
			return fmt.Errorf("bring back the version of %s: %w", image.Ref, tagErr)
		}
	}
	return nil
}

// pinned maps the name of each image to the very image to download, for a service that asks for a download at each start.
func pinned(images []types.ProjectImage) map[string]string {
	pins := make(map[string]string, len(images))
	for _, image := range images {
		if image.Digest == "" {
			continue
		}
		if ref, err := pinnedRef(image); err == nil {
			pins[refs.NormalizeImageUpdateRef(image.Ref)] = ref
		}
	}
	return pins
}

// noteVersions keeps what a restore made of the versions, and the ones that automatic updates must not bring back.
func (s *Service) noteVersions(ctx context.Context, p restorePlan) {
	// What ran before a stopped project was restored is not what its data comes from anymore.
	if err := s.deps.KV.Delete(ctx, stoppedPrefix+p.ProjectID); err != nil {
		slog.WarnContext(ctx, "Could not forget which versions a stopped project ran", "projectId", p.ProjectID, "error", err)
	}
	if len(p.Versions.Left)+len(p.Versions.Shared) == 0 {
		return
	}
	status, err := s.deps.KV.GetTyped(ctx, restorePrefix+p.ProjectID, types.ProjectRestoreStatus{}, decode[types.ProjectRestoreStatus])
	if err == nil {
		status.Images, status.Shared = p.Versions.Back, p.Versions.Shared
		s.noteRestore(ctx, p.ProjectID, status)
	}
	if len(p.Versions.Left) > 0 {
		encoded, encodeErr := json.Marshal(leftVersions{ComposeName: p.ComposeName, Images: p.Versions.Left})
		err = errors.Join(err, encodeErr)
		if encodeErr == nil {
			err = errors.Join(err, s.deps.KV.Set(ctx, leftPrefix+p.ProjectID, string(encoded)))
		}
	}
	if err != nil {
		slog.WarnContext(ctx, "Could not note which versions a project went back from", "projectId", p.ProjectID, "error", err)
	}
}

// LeftVersions returns the images that the projects went back from, by Compose name.
func (s *Service) LeftVersions(ctx context.Context) (map[string][]types.ProjectImage, error) {
	saved, err := remembered[leftVersions](ctx, s.deps.KV, leftPrefix)
	if err != nil {
		return nil, err
	}
	left := make(map[string][]types.ProjectImage, len(saved))
	for _, versions := range saved {
		left[versions.ComposeName] = versions.Images
	}
	return left, nil
}
