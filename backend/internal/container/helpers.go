package container

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/types/v3"
)

var (
	// faceLabel matches the labels that name an app, show it or say where it opens. Any other label may hold a password.
	faceLabel = regexp.MustCompile(`^(com\.docker\.compose\.(project|service)` +
		`|com\.getarcaneapp\.arcane(\.(agent|icon|icon-light|icon-dark))?` +
		`|(nestor|homepage|homarr)\.(name|url|href|icon|description|group|hide)` +
		`|traefik\.http\.routers\.[^.]+\.(rule|entrypoints|tls|tls\.certresolver))$`)

	// toolLabel matches the labels Docker, Podman, Nestor and the makers of images write: they say where an app comes
	// from, never what opens it.
	toolLabel = regexp.MustCompile(`^(com\.docker\.(compose|stack|swarm)\.|com\.getarcaneapp\.|org\.opencontainers\.image\.` +
		`|io\.podman\.|PODMAN_SYSTEMD_UNIT$)`)
)

// permitted tells for which listed containers the caller holds a permission.
func (s *ContainerService) permitted(ctx context.Context, permission string) (func(id string, names []string, labels map[string]string) bool, error) {
	allowedCompose, unrestricted, err := middleware.AllowedComposeProjects(ctx, s.db, types.LocalDockerEnvironmentID, permission)
	if err != nil {
		return nil, err
	}
	ps, _ := middleware.PermissionsFromContext(ctx)
	return func(id string, names []string, labels map[string]string) bool {
		return unrestricted || middleware.ContainerPermitted(ps, middleware.ContainerAccessInput{
			EnvID:          types.LocalDockerEnvironmentID,
			Permission:     permission,
			ContainerID:    id,
			Names:          names,
			Labels:         labels,
			AllowedCompose: allowedCompose,
		})
	}, nil
}

// hideSettings keeps what shows an app and how it is doing in the rows the caller may not change: the way it is set
// holds its passwords. The rows the caller may not even read show less.
func (s *ContainerService) hideSettings(ctx context.Context, items []types.ContainerSummary) error {
	changeable, err := s.permitted(ctx, authz.PermContainersUpdate)
	if err != nil {
		return err
	}
	readable, err := s.permitted(ctx, authz.PermContainersRead)
	if err != nil {
		return err
	}
	for i, item := range items {
		if changeable(item.ID, item.Names, item.Labels) {
			continue
		}
		if readable(item.ID, item.Names, item.Labels) {
			items[i].Command = ""
			items[i].Labels = withoutSettings(item.Labels)
			continue
		}
		labels := maps.Clone(item.Labels)
		maps.DeleteFunc(labels, func(key, _ string) bool { return !faceLabel.MatchString(key) })
		items[i] = types.ContainerSummary{
			EnvironmentTag:  item.EnvironmentTag,
			ID:              item.ID,
			Names:           item.Names,
			Image:           item.Image,
			ImageID:         item.ImageID,
			Created:         item.Created,
			Ports:           item.Ports,
			Labels:          labels,
			State:           item.State,
			Status:          item.Status,
			HostConfig:      types.ContainerHostConfig{NetworkMode: item.HostConfig.NetworkMode},
			NetworkSettings: types.ContainerNetworkSettings{Networks: map[string]types.ContainerNetworkEndpoint{}},
			Hidden:          item.Hidden,
		}
	}
	return nil
}

func withoutSettings(labels map[string]string) map[string]string {
	kept := maps.Clone(labels)
	maps.DeleteFunc(kept, func(key, _ string) bool { return !faceLabel.MatchString(key) && !toolLabel.MatchString(key) })
	return kept
}

// shownDetails gives the details of a container, without the way it is set when the caller may not change it.
func (s *ContainerService) shownDetails(ctx context.Context, envID, containerID string) (types.ContainerDetails, error) {
	details, err := s.GetContainerDetails(ctx, containerID)
	if err != nil || s.CheckContainerAccess(ctx, envID, authz.PermContainersUpdate, details.ID) == nil {
		return details, err
	}
	details.Config = types.ContainerConfig{WorkingDir: details.Config.WorkingDir, User: details.Config.User, Hostname: details.Config.Hostname}
	details.Labels = withoutSettings(details.Labels)
	if details.State.Health != nil {
		details.State.Health = &types.ContainerHealth{Status: details.State.Health.Status, FailingStreak: details.State.Health.FailingStreak}
	}
	return details, nil
}

// shownProcesses gives the processes of a container; a caller who may not change it sees the programs without what they
// were started with.
func (s *ContainerService) shownProcesses(ctx context.Context, envID, containerID string) (types.ContainerProcesses, error) {
	processes, err := s.GetContainerProcesses(ctx, containerID)
	if err != nil || s.CheckContainerAccess(ctx, envID, authz.PermContainersUpdate, containerID) == nil {
		return processes, err
	}
	column := slices.IndexFunc(processes.Titles, func(title string) bool { return title == "CMD" || title == "COMMAND" || title == "ARGS" })
	for _, row := range processes.Processes {
		if column < 0 || column >= len(row) {
			clear(row)
			continue
		}
		program, _, _ := strings.Cut(strings.TrimSpace(row[column]), " ")
		row[column] = program
	}
	return processes, nil
}
