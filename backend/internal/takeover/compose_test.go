package takeover

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
	mobyNetwork "github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"

	"getarcane.dev/arcane/v3/internal/minecraft"
)

// A Minecraft server as another tool started it: a compose project, its world in a folder of the server, reached through
// a proxy on a network of its own, its pack set in its configuration.
func minecraftServer() (mobyContainer.InspectResponse, imageDefaults) {
	imageHealth := &mobyContainer.HealthConfig{Test: []string{"CMD-SHELL", "mc-health"}, Interval: 30 * time.Second, StartPeriod: 2 * time.Minute, Retries: 2}
	image := imageDefaults{
		Env:        []string{"PATH=/usr/local/bin:/usr/bin", "UID=1000", "GID=1000", "LC_ALL=en_US.UTF-8"},
		Entrypoint: []string{"/image/scripts/start"},
		Labels:     map[string]string{"org.opencontainers.image.title": "minecraft-server"},
		Health:     imageHealth,
		WorkingDir: "/data",
		ExposedPorts: map[string]struct{}{
			"25565/tcp": {},
		},
	}
	container := mobyContainer.InspectResponse{
		ID:    "4f2a9c1e7b3d5a8f0c6e2b9d1a7f3c5e8b0d4a6f2c9e1b7d3a5f8c0e6b2d9a1f",
		Name:  "/minecraft-server",
		Image: "sha256:db6254ada05bfb87f7e6a75568f103d0561da8fdb9cd74c610cd845f1907a1dc",
		State: &mobyContainer.State{Running: true, Status: "running"},
		Config: &mobyContainer.Config{
			Hostname:   "4f2a9c1e7b3d",
			Image:      "itzg/minecraft-server",
			Entrypoint: []string{"/image/scripts/start"},
			Env: []string{
				"EULA=TRUE", "TYPE=VANILLA", "VERSION=LATEST", "MEMORY=1G", "ONLINE_MODE=TRUE",
				"WHITELIST=alice\nbob", "RCON_PASSWORD=pa$$word",
				"RESOURCE_PACK=http://203.0.113.7:8091/pack.zip", "RESOURCE_PACK_SHA1=4ff9f10e77e05e0df8acee821f8b5b6a6f01212b", "RESOURCE_PACK_ENFORCE=FALSE",
				"PATH=/usr/local/bin:/usr/bin", "UID=1000", "GID=1000", "LC_ALL=en_US.UTF-8",
			},
			WorkingDir:   "/data",
			Healthcheck:  imageHealth,
			ExposedPorts: mobyNetwork.PortSet{mobyNetwork.MustParsePort("25565/tcp"): {}},
			Labels: map[string]string{
				"com.docker.compose.project":              "minecraft",
				"com.docker.compose.service":              "mc",
				"com.docker.compose.project.config_files": "/var/lib/docker/volumes/portainer_data/_data/compose/2/docker-compose.yml",
				"org.opencontainers.image.title":          "minecraft-server",
				"com.docker.compose.container-number":     "1",
			},
		},
		HostConfig: &mobyContainer.HostConfig{
			NetworkMode:   "npm",
			RestartPolicy: mobyContainer.RestartPolicy{Name: mobyContainer.RestartPolicyUnlessStopped},
			LogConfig:     mobyContainer.LogConfig{Type: "json-file"},
			ShmSize:       64 << 20,
			IpcMode:       "private",
		},
		Mounts: []mobyContainer.MountPoint{
			{Type: mobyMount.TypeBind, Source: "/opt/minecraft/data", Destination: "/data", RW: true, Propagation: "rprivate"},
		},
		NetworkSettings: &mobyContainer.NetworkSettings{Networks: map[string]*mobyNetwork.EndpointSettings{
			"npm": {Aliases: []string{"minecraft-server", "mc"}},
		}},
	}
	return container, image
}

func TestBuildComposeKeepsTheServerAsItRuns(t *testing.T) {
	server, image := minecraftServer()
	file, notes := buildCompose("minecraft-server", []mobyContainer.InspectResponse{server}, map[string]imageDefaults{server.Image: image}, map[string][]string{server.ID: minecraft.PackVariables}, nil)
	assert.Empty(t, notes)

	service := file.Services["mc"]
	require.NotNil(t, service)
	assert.Equal(t, "itzg/minecraft-server", service.Image)
	assert.Equal(t, "minecraft-server", service.ContainerName)
	assert.Equal(t, "unless-stopped", service.Restart)
	// The image's own settings are not repeated.
	assert.Empty(t, service.Entrypoint)
	assert.Empty(t, service.Command)
	assert.Nil(t, service.Healthcheck)
	assert.Empty(t, service.Hostname)
	assert.Empty(t, service.WorkingDir)
	assert.Empty(t, service.Labels)
	assert.Empty(t, service.Expose)
	assert.Nil(t, service.Logging)
	assert.Empty(t, service.IpcMode)
	assert.Zero(t, service.ShmSize)
	// Its settings stay, its pack is left to Nestor, and a $ stays a $.
	assert.Equal(t, map[string]string{
		"EULA": "TRUE", "TYPE": "VANILLA", "VERSION": "LATEST", "MEMORY": "1G", "ONLINE_MODE": "TRUE",
		"WHITELIST": "alice\nbob", "RCON_PASSWORD": "pa$$$$word",
	}, service.Environment)
	// Its world stays in its folder, and it stays on its network under the same names.
	require.Len(t, service.Volumes, 1)
	assert.Equal(t, composeVolume{Type: "bind", Source: "/opt/minecraft/data", Target: "/data", Bind: &composeBindOption{}}, service.Volumes[0])
	assert.Equal(t, map[string]composeEndpoint{"npm": {}}, service.Networks)
	assert.Equal(t, map[string]composeExternal{"npm": {Name: "npm", External: true}}, file.Networks)
	assert.Empty(t, file.Volumes)

	rendered, err := file.render()
	require.NoError(t, err)
	var back map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(rendered), &back))
	assert.Equal(t, "minecraft-server", back["name"])
	assert.Contains(t, rendered, "create_host_path: false")
	assert.NotContains(t, rendered, "203.0.113.7")
}

func TestBuildComposeKeepsVolumesPortsAndSettings(t *testing.T) {
	pids := int64(200)
	init := true
	timeout := 45
	app := mobyContainer.InspectResponse{
		ID:    "aaaaaaaaaaaa1111",
		Name:  "/photos",
		Image: "sha256:abc",
		Config: &mobyContainer.Config{
			Hostname:    "photos-box",
			Image:       "example/photos:2",
			Cmd:         []string{"serve", "--port", "8080"},
			Env:         []string{"TZ=Europe/Paris"},
			StopTimeout: &timeout,
			Healthcheck: &mobyContainer.HealthConfig{Test: []string{"NONE"}},
			ExposedPorts: mobyNetwork.PortSet{
				mobyNetwork.MustParsePort("8080/tcp"): {},
				mobyNetwork.MustParsePort("9000/udp"): {},
			},
			Labels: map[string]string{"traefik.enable": "true"},
		},
		HostConfig: &mobyContainer.HostConfig{
			NetworkMode: "bridge",
			PortBindings: mobyNetwork.PortMap{
				mobyNetwork.MustParsePort("8080/tcp"): {{HostPort: "8080"}, {HostIP: netip.MustParseAddr("::"), HostPort: "8080"}},
				mobyNetwork.MustParsePort("9000/udp"): {{HostIP: netip.MustParseAddr("192.168.1.50"), HostPort: "9000"}},
			},
			RestartPolicy: mobyContainer.RestartPolicy{Name: "on-failure", MaximumRetryCount: 3},
			Init:          &init,
			CapAdd:        []string{"NET_ADMIN"},
			Resources: mobyContainer.Resources{
				Memory: 512 << 20, MemorySwap: 768 << 20, NanoCPUs: 1_500_000_000, PidsLimit: &pids,
				Devices:        []mobyContainer.DeviceMapping{{PathOnHost: "/dev/dri", PathInContainer: "/dev/dri", CgroupPermissions: "rwm"}},
				DeviceRequests: []mobyContainer.DeviceRequest{{Driver: "nvidia", Count: -1, Capabilities: [][]string{{"gpu"}}}},
			},
			Tmpfs: map[string]string{"/cache": "size=64m"},
		},
		Mounts: []mobyContainer.MountPoint{
			{Type: mobyMount.TypeVolume, Name: "photos_library", Destination: "/library", RW: true},
			{Type: mobyMount.TypeVolume, Name: "3f1c0e7d9b2a4c6e8f0a1b3c5d7e9f1a3b5c7d9e1f3a5b7c9d1e3f5a7b9c1d3e", Destination: "/var/lib/photos", RW: true},
			{Type: mobyMount.TypeBind, Source: "/etc/localtime", Destination: "/etc/localtime", RW: false},
		},
		NetworkSettings: &mobyContainer.NetworkSettings{Networks: map[string]*mobyNetwork.EndpointSettings{"bridge": {}}},
	}
	image := imageDefaults{Cmd: []string{"serve"}, ExposedPorts: map[string]struct{}{"8080/tcp": {}}}
	file, _ := buildCompose("photos", []mobyContainer.InspectResponse{app}, map[string]imageDefaults{app.Image: image}, nil, nil)

	service := file.Services["photos"]
	require.NotNil(t, service)
	assert.Equal(t, "example/photos:2", service.Image)
	assert.Equal(t, "photos-box", service.Hostname)
	assert.Equal(t, []string{"serve", "--port", "8080"}, service.Command)
	assert.Equal(t, "bridge", service.NetworkMode)
	assert.Nil(t, service.Networks)
	assert.Equal(t, []string{"192.168.1.50:9000:9000/udp", "8080:8080"}, service.Ports)
	assert.Empty(t, service.Expose)
	assert.Equal(t, "on-failure:3", service.Restart)
	assert.Equal(t, "45s", service.StopGracePeriod)
	assert.Equal(t, &composeHealthcheck{Disable: true}, service.Healthcheck)
	assert.True(t, service.Init)
	assert.Equal(t, int64(512<<20), service.MemLimit)
	assert.Equal(t, int64(768<<20), service.MemswapLimit)
	assert.InDelta(t, 1.5, service.Cpus, 0.001)
	assert.Equal(t, int64(200), service.PidsLimit)
	assert.Equal(t, []string{"/dev/dri:/dev/dri"}, service.Devices)
	assert.Equal(t, []string{"/cache:size=64m"}, service.Tmpfs)
	require.NotNil(t, service.Deploy)
	assert.Equal(t, "all", service.Deploy.Resources.Reservations.Devices[0].Count)
	assert.Equal(t, map[string]string{"traefik.enable": "true"}, service.Labels)

	// Volumes, anonymous ones included, are used where they are.
	require.Len(t, service.Volumes, 3)
	assert.Equal(t, "/etc/localtime", service.Volumes[0].Target)
	assert.True(t, service.Volumes[0].ReadOnly)
	assert.Equal(t, composeVolume{Type: "volume", Source: "photos_library", Target: "/library"}, service.Volumes[1])
	assert.Equal(t, "/var/lib/photos", service.Volumes[2].Target)
	anonymous := file.Volumes[service.Volumes[2].Source]
	assert.Equal(t, composeExternal{Name: "3f1c0e7d9b2a4c6e8f0a1b3c5d7e9f1a3b5c7d9e1f3a5b7c9d1e3f5a7b9c1d3e", External: true}, anonymous)
	assert.Equal(t, composeExternal{Name: "photos_library", External: true}, file.Volumes["photos_library"])

	rendered, err := file.render()
	require.NoError(t, err)
	assert.Contains(t, rendered, "external: true")
}

func TestBuildComposeKeepsAProjectTogether(t *testing.T) {
	database := mobyContainer.InspectResponse{
		ID: "db000000000000", Name: "/notes-db", Image: "sha256:db",
		Config: &mobyContainer.Config{Image: "postgres:17", Labels: map[string]string{
			"com.docker.compose.project": "notes", "com.docker.compose.service": "db",
		}},
		HostConfig: &mobyContainer.HostConfig{NetworkMode: "notes_default"},
		NetworkSettings: &mobyContainer.NetworkSettings{Networks: map[string]*mobyNetwork.EndpointSettings{
			"notes_default": {Aliases: []string{"notes-db", "db", "database"}},
		}},
	}
	web := mobyContainer.InspectResponse{
		ID: "web00000000000", Name: "/notes-web", Image: "sha256:web",
		Config: &mobyContainer.Config{Image: "example/notes", Labels: map[string]string{
			"com.docker.compose.project": "notes", "com.docker.compose.service": "web",
			"com.docker.compose.depends_on": "db:service_healthy:false",
		}},
		HostConfig: &mobyContainer.HostConfig{NetworkMode: "notes_default"},
		NetworkSettings: &mobyContainer.NetworkSettings{Networks: map[string]*mobyNetwork.EndpointSettings{
			"notes_default": {Aliases: []string{"notes-web", "web"}},
		}},
	}
	sidecar := mobyContainer.InspectResponse{
		ID: "side0000000000", Name: "/notes-vpn", Image: "sha256:side",
		Config: &mobyContainer.Config{Image: "example/vpn", Labels: map[string]string{
			"com.docker.compose.project": "notes", "com.docker.compose.service": "vpn",
		}},
		HostConfig: &mobyContainer.HostConfig{NetworkMode: "container:web00000000000"},
	}
	file, _ := buildCompose("notes-nestor", []mobyContainer.InspectResponse{web, database, sidecar}, map[string]imageDefaults{}, nil, nil)

	assert.Equal(t, map[string]composeDependency{"db": {Condition: "service_healthy", Required: true}}, file.Services["web"].DependsOn)
	assert.Equal(t, map[string]composeEndpoint{"notes_default": {Aliases: []string{"database"}}}, file.Services["db"].Networks)
	assert.Equal(t, "service:web", file.Services["vpn"].NetworkMode)
	// The old project's network is used as it is: other containers may be on it too.
	assert.Equal(t, composeExternal{Name: "notes_default", External: true}, file.Networks["notes_default"])
}

func TestKeepStackFilesKeepsDollarSignsLiteral(t *testing.T) {
	// A container can name its own folders like compose variables; read as one, « ${A:-..} » would climb out of the
	// project and mount a host file such as the Docker socket.
	built := &composeService{}
	file := &composeFile{}
	keepStackFiles("web", built, []stackFile{{Target: "/x/${A:-..}/${A:-..}/var/run/docker.sock"}}, file)

	require.Len(t, built.Configs, 1)
	require.NotContains(t, strings.ReplaceAll(built.Configs[0].Target, "$$", ""), "$")
	for _, config := range file.Configs {
		require.NotContains(t, strings.ReplaceAll(config.File, "$$", ""), "$")
	}
}
