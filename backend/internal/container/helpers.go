package container

import (
	"context"
	"maps"
	"regexp"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/types/v3"
)

// faceLabel matches the labels that name an app, show it or say where it opens. Any other label may hold a password.
var faceLabel = regexp.MustCompile(`^(com\.docker\.compose\.(project|service)` +
	`|com\.getarcaneapp\.arcane(\.(agent|icon|icon-light|icon-dark))?` +
	`|(nestor|homepage|homarr)\.(name|url|href|icon|description|group|hide)` +
	`|traefik\.http\.routers\.[^.]+\.(rule|entrypoints|tls|tls\.certresolver))$`)

// readable tells which listed containers the caller may also read: the others show neither how they are set nor their passwords.
func (s *ContainerService) readable(ctx context.Context) (func(id string, names []string, labels map[string]string) bool, error) {
	allowedCompose, unrestricted, err := middleware.AllowedComposeProjects(ctx, s.db, types.LocalDockerEnvironmentID, authz.PermContainersRead)
	if err != nil {
		return nil, err
	}
	ps, _ := middleware.PermissionsFromContext(ctx)
	return func(id string, names []string, labels map[string]string) bool {
		return unrestricted || middleware.ContainerPermitted(ps, middleware.ContainerAccessInput{
			EnvID:          types.LocalDockerEnvironmentID,
			Permission:     authz.PermContainersRead,
			ContainerID:    id,
			Names:          names,
			Labels:         labels,
			AllowedCompose: allowedCompose,
		})
	}, nil
}

// hideSettings keeps only what shows an app in the rows the caller may not read.
func (s *ContainerService) hideSettings(ctx context.Context, items []types.ContainerSummary) error {
	readable, err := s.readable(ctx)
	if err != nil {
		return err
	}
	for i, item := range items {
		if readable(item.ID, item.Names, item.Labels) {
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
