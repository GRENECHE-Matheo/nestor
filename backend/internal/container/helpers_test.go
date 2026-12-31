package container

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/types/v3"
)

func TestHideSettings(t *testing.T) {
	container := func(name string) types.ContainerSummary {
		return types.ContainerSummary{
			ID:      name + "-id",
			Names:   []string{name},
			Image:   "app:1",
			Command: "app --password=secret",
			Labels: map[string]string{
				"com.docker.compose.service":         "web",
				"nestor.name":                        "My app",
				"nestor.widget.key":                  "secret",
				"com.docker.compose.config-hash":     "abc",
				"traefik.http.routers.app.rule":      "Host(`app.example.com`)",
				"traefik.http.middlewares.auth.user": "secret",
			},
			Mounts:     []types.ContainerMount{{Source: "/srv/private"}},
			HostConfig: types.ContainerHostConfig{NetworkMode: "host", Memory: 1},
		}
	}
	ps := authz.NewPermissionSet()
	ps.AddResource(types.LocalDockerEnvironmentID, authz.ResourceTypeContainer, "open", authz.PermContainersList)
	ps.AddResource(types.LocalDockerEnvironmentID, authz.ResourceTypeContainer, "read", authz.PermContainersList, authz.PermContainersRead)
	ps.AddResource(types.LocalDockerEnvironmentID, authz.ResourceTypeContainer, "change",
		authz.PermContainersList, authz.PermContainersRead, authz.PermContainersUpdate)
	items := []types.ContainerSummary{container("open"), container("read"), container("change")}

	ctx := context.WithValue(t.Context(), middleware.ContextKeyUserPermissions, ps)
	require.NoError(t, (&ContainerService{}).hideSettings(ctx, items))

	require.Equal(t, container("change"), items[2])
	read := container("read")
	read.Command = ""
	delete(read.Labels, "nestor.widget.key")
	delete(read.Labels, "traefik.http.middlewares.auth.user")
	require.Equal(t, read, items[1])
	require.Empty(t, items[0].Command)
	require.Empty(t, items[0].Mounts)
	require.Equal(t, types.ContainerHostConfig{NetworkMode: "host"}, items[0].HostConfig)
	require.Equal(t, map[string]string{
		"com.docker.compose.service":    "web",
		"nestor.name":                   "My app",
		"traefik.http.routers.app.rule": "Host(`app.example.com`)",
	}, items[0].Labels)
}
