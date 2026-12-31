package trial

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/updater/refs"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// A copy keeps the files of the original as they are. What it must do differently to run beside it goes to a Compose
// override file: other ports, its own networks and volumes, no name or route that belongs to the original, and the
// folders it does not own as read-only.

type (
	// files are those of an app that were just copied, and what is known of the original.
	files struct {
		project *composeTypes.Project
		// Volumes whose data was copied, by key.
		volumes map[string]bool
		// The very image each service runs.
		images map[string]string
		// Ports of the server in use already.
		taken map[int]bool
		// The copy's own folder on the server, and those of the original.
		folder    string
		originals []string
		// Compose name of the original.
		original string
		// Folders of the original that the copy has its own version of, in foldersDir.
		folders []types.ProjectFolder
		// Folders inside the app's own one that the backup left out.
		missing []string
	}

	// adaptation is what the override file of a copy says.
	adaptation struct {
		files
		// Where the published ports went, by the ones they had.
		moved map[string]string
		// Folders the copy only reads, and volumes it starts without the data of.
		readOnly []string
		empty    []string
	}
)

const (
	// foldersDir holds, in the copy, the folders that the original keeps elsewhere on the server.
	foldersDir   = "nestor-copy"
	overrideName = "compose.override.yaml"

	tagReset    = "!reset"
	tagOverride = "!override"
	hostNetwork = "host"
	highestPort = 65535
)

var (
	// A service that answers under a name only one may hold: a second one takes the visitors, or the connection, of the first.
	uniqueImages = regexp.MustCompile(`(^|/)(cloudflared|tailscale|gluetun|wireguard|wg-easy|zerotier|netbird|newt|frpc|playit[^/]*)$`)
	// Graphics cards and the like serve several apps at once; a radio key or a serial port does not.
	sharedDevices = regexp.MustCompile(`^/dev/(dri|kfd|nvidia[^/]*|fuse|net/tun|null|zero|random|urandom|snd)(/|$)`)
	// Where the server is commanded from, or a folder that holds it.
	engineSockets = regexp.MustCompile(`(^(/var)?/run/?|(docker|podman|containerd)\.sock)$`)
	lookLabels    = regexp.MustCompile(`^(nestor|homepage|homarr)\.(name|icon|description|hide)$`)
	addressPort   = regexp.MustCompile(`://([^/\s:@]+):(\d+)`)
	// Settings that say where the data of an app is, and what their value holds.
	databaseNames = regexp.MustCompile(`(?i)(^|_)(DB|DATABASE|DATASOURCE|POSTGRES|POSTGRESQL|PG|PGSQL|MYSQL|MARIADB|MONGO|MONGODB|REDIS|SQL)`)
	hostNames     = regexp.MustCompile(`(?i)(HOST|HOSTNAME|SERVER|ADDR|ADDRESS)$`)
	hostName      = regexp.MustCompile(`^[a-zA-Z0-9][\w.-]*$`)
	ownHosts      = regexp.MustCompile(`^(localhost|127\..*|0\.0\.0\.0|true|false|\d+)$`)
	fileAddress   = regexp.MustCompile(`^(?:jdbc:)?(sqlite\d?|file|h2)\b`)
	addressHost   = regexp.MustCompile(`^(?:jdbc:)?[a-zA-Z][\w+.-]*://(?:[^/@]*@)?([^/:?,]+)`)
)

func blocked(obstacle types.TrialObstacle, reason string) error {
	return common.Classify(common.ErrConflict, &types.FieldError{Field: string(obstacle), Err: errors.New(reason)})
}

// checkCopyable tells why a second instance of an app would disturb the first one, or could not start.
func checkCopyable(project *composeTypes.Project) error {
	for _, key := range slices.Sorted(maps.Keys(project.Services)) {
		service := project.Services[key]
		repository := service.Image
		if reference, err := refs.NormalizeReference(service.Image); err == nil {
			repository = reference.Repository
		}
		if uniqueImages.MatchString(repository) {
			return blocked(types.TrialObstacleUnique, "service "+service.Name+" holds a connection that only one app may have")
		}
		if slices.ContainsFunc(append([]string{service.Pid, service.Ipc}, service.VolumesFrom...), func(from string) bool { return strings.HasPrefix(from, "container:") }) {
			return blocked(types.TrialObstacleShared, "service "+service.Name+" uses what a container of another app holds")
		}
		if host := outsideDatabase(project, service); host != "" {
			return blocked(types.TrialObstacleShared, "service "+service.Name+" keeps data on "+host+", which is not part of the app")
		}
		if service.NetworkMode == hostNetwork || strings.HasPrefix(service.NetworkMode, "container:") {
			return blocked(types.TrialObstacleNetwork, "service "+service.Name+" does not have a network of its own")
		}
		for _, device := range service.Devices {
			if !sharedDevices.MatchString(device.Source) {
				return blocked(types.TrialObstacleDevice, "device "+device.Source+" serves only one app at a time")
			}
		}
		if controlsDocker(service) {
			return blocked(types.TrialObstacleDocker, "service "+service.Name+" controls the containers of the server")
		}
	}
	for name, network := range project.Networks {
		if network.Driver == "macvlan" || network.Driver == "ipvlan" {
			return blocked(types.TrialObstacleNetwork, "network "+name+" gives the app an address of its own")
		}
	}
	return nil
}

// controlsDocker tells whether a service reaches the Docker of the server.
func controlsDocker(service composeTypes.ServiceConfig) bool {
	if address := service.Environment["DOCKER_HOST"]; service.UseAPISocket || (address != nil && *address != "") {
		return true
	}
	return slices.ContainsFunc(service.Volumes, func(volume composeTypes.ServiceVolumeConfig) bool {
		return volume.Type == composeTypes.VolumeTypeNamedPipe || (volume.Type == composeTypes.VolumeTypeBind && engineSockets.MatchString(volume.Source))
	})
}

// outsideDatabase returns the address of a database that a service uses and that is not one of the app, if its settings name
// one. A copy would write to that same database.
func outsideDatabase(project *composeTypes.Project, service composeTypes.ServiceConfig) string {
	for _, name := range slices.Sorted(maps.Keys(service.Environment)) {
		value := service.Environment[name]
		if value == nil || !databaseNames.MatchString(name) || strings.Contains(*value, "%") {
			continue
		}
		host := ""
		if address := addressHost.FindStringSubmatch(*value); address != nil {
			host = address[1]
		} else if hostNames.MatchString(name) {
			host, _, _ = strings.Cut(*value, ":")
		}
		if hostName.MatchString(host) && !ownHosts.MatchString(host) && !fileAddress.MatchString(*value) && !holdsName(project, host) {
			return host
		}
	}
	return ""
}

// override returns the contents of the override file.
func (a *adaptation) override() ([]byte, error) {
	for _, service := range a.project.Services {
		for _, port := range service.Ports {
			if number, err := strconv.Atoi(firstPort(port.Published)); err == nil {
				a.taken[number] = true
			}
		}
	}
	a.moved, a.readOnly, a.empty = map[string]string{}, []string{}, []string{}
	document, services := map[string]any{}, map[string]any{}
	names := slices.Sorted(maps.Keys(a.project.Services))
	// Every port moves before any address is rewritten.
	for _, name := range names {
		if ports := a.ports(a.project.Services[name].Ports); ports != nil {
			services[name] = map[string]any{"ports": ports}
		}
	}
	for _, name := range names {
		changes, _ := services[name].(map[string]any)
		if changes == nil {
			changes = map[string]any{}
		}
		a.adaptService(a.project.Services[name], changes)
		if len(changes) > 0 {
			services[name] = changes
		}
	}
	document["services"] = services
	if networks := a.networks(); len(networks) > 0 {
		document["networks"] = networks
	}
	if volumes := a.volumeOverrides(); len(volumes) > 0 {
		document["volumes"] = volumes
	}
	content, err := yaml.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("write the settings of the copy: %w", err)
	}
	return append([]byte("# Written by Nestor so that this copy runs beside the original.\n"), content...), nil
}

func (a *adaptation) adaptService(service composeTypes.ServiceConfig, changes map[string]any) {
	if service.ContainerName != "" {
		changes["container_name"] = reset()
	}
	if image := a.images[service.Name]; image != "" {
		changes["image"] = image
		if service.Build != nil {
			changes["build"] = reset()
		}
		if service.PullPolicy != "" {
			changes["pull_policy"] = composeTypes.PullPolicyMissing
		}
	} else if service.Build != nil && service.Image != "" {
		// Building the copy again must not take the name of the original's image.
		changes["image"] = reset()
	}
	changes["labels"] = replacement(a.labels(service.Labels))
	if len(service.ExternalLinks) > 0 {
		changes["external_links"] = reset()
	}
	// Docker starts such an app again with the server, even once it was stopped.
	if service.Restart == composeTypes.RestartPolicyAlways || (service.Restart == "" && service.Deploy != nil && service.Deploy.RestartPolicy != nil) {
		changes["restart"] = composeTypes.RestartPolicyUnlessStopped
	}
	if environment := a.environment(service.Environment); len(environment) > 0 {
		changes["environment"] = environment
	}
	if mounts := a.mounts(service.Volumes); len(mounts) > 0 {
		changes["volumes"] = mounts
	}
	fixed := slices.ContainsFunc(slices.Collect(maps.Values(service.Networks)), func(network *composeTypes.ServiceNetworkConfig) bool {
		return network != nil && (network.Ipv4Address != "" || network.Ipv6Address != "" || network.MacAddress != "" || len(network.LinkLocalIPs) > 0)
	})
	if len(service.Networks) > 0 && (fixed || service.ContainerName != "") {
		joined := make(map[string]any, len(service.Networks))
		for name, network := range service.Networks {
			var aliases []string
			if fixed && network != nil {
				aliases = slices.Clone(network.Aliases)
			}
			// The other services of the app may only know this one by the name its container had.
			if service.ContainerName != "" && !slices.Contains(aliases, service.ContainerName) {
				aliases = append(aliases, service.ContainerName)
			}
			joined[name] = map[string]any{}
			if len(aliases) > 0 {
				joined[name] = map[string]any{"aliases": aliases}
			}
		}
		changes["networks"] = joined
		if fixed {
			changes["networks"] = replacement(joined)
		}
	}
	if service.MacAddress != "" {
		changes["mac_address"] = reset()
	}
}

// labels says what the copy is one of. Other apps find by labels which addresses, tasks or tiles belong to an app: the
// copy only keeps those that tell how it looks.
func (a *adaptation) labels(original composeTypes.Labels) map[string]string {
	labels := map[string]string{types.TrialCopyLabel: a.original}
	for key, value := range original {
		if lookLabels.MatchString(key) {
			labels[key] = value
		}
	}
	return labels
}

func firstPort(published string) string {
	first, _, _ := strings.Cut(published, "-")
	return first
}

// ports gives every published port the next free one.
func (a *adaptation) ports(published []composeTypes.ServicePortConfig) *yaml.Node {
	if len(published) == 0 {
		return nil
	}
	ports := make([]map[string]any, 0, len(published))
	for _, port := range published {
		entry := map[string]any{"target": port.Target, "protocol": cmp.Or(port.Protocol, "tcp")}
		former := firstPort(port.Published)
		if number, err := strconv.Atoi(former); err == nil && number > 0 {
			if a.moved[former] == "" {
				for a.taken[number] && number < highestPort {
					number++
				}
				a.taken[number] = true
				a.moved[former] = strconv.Itoa(number)
			}
			entry["published"] = a.moved[former]
		}
		if port.HostIP != "" {
			entry["host_ip"] = port.HostIP
		}
		ports = append(ports, entry)
	}
	return replacement(ports)
}

// environment returns the variables that hold the app's own address, with the port of the copy.
func (a *adaptation) environment(variables composeTypes.MappingWithEquals) map[string]string {
	changed := map[string]string{}
	for name, value := range variables {
		if value == nil {
			continue
		}
		next := addressPort.ReplaceAllStringFunc(*value, func(address string) string {
			parts := addressPort.FindStringSubmatch(address)
			port, moved := a.moved[parts[2]]
			// The other services of the app are still reached at the ports they listen to.
			if !moved || parts[1] == "localhost" || parts[1] == "127.0.0.1" || holdsName(a.project, parts[1]) {
				return address
			}
			return "://" + parts[1] + ":" + port
		})
		if next != *value {
			// Compose reads a dollar sign as the start of a variable.
			changed[name] = strings.ReplaceAll(next, "$", "$$")
		}
	}
	return changed
}

// holdsName tells whether a name leads to a container of the app.
func holdsName(project *composeTypes.Project, name string) bool {
	for key, service := range project.Services {
		if key == name || service.ContainerName == name || service.Hostname == name {
			return true
		}
		if slices.ContainsFunc(service.Links, func(link string) bool { return strings.HasSuffix(link, ":"+name) }) {
			return true
		}
		for _, network := range service.Networks {
			if network != nil && slices.Contains(network.Aliases, name) {
				return true
			}
		}
	}
	return false
}

// mounts returns the folders that the copy finds elsewhere than the original, or only reads.
func (a *adaptation) mounts(volumes []composeTypes.ServiceVolumeConfig) []map[string]any {
	var mounts []map[string]any
	for _, volume := range volumes {
		source := volume.Source
		if volume.Type == composeTypes.VolumeTypeVolume {
			device, linked := projects.BindVolumeDevice(a.project.Volumes[volume.Source])
			if !linked {
				continue
			}
			source = device
		} else if volume.Type != composeTypes.VolumeTypeBind || projects.HoldsFolder(a.folder, source) {
			continue
		}
		mount := map[string]any{"type": composeTypes.VolumeTypeBind, "target": volume.Target}
		if own := a.ownFolder(source); own != "" {
			mount["source"] = own
			if volume.ReadOnly {
				mount["read_only"] = true
			}
		} else {
			if volume.ReadOnly && volume.Type == composeTypes.VolumeTypeBind {
				continue
			}
			mount["source"], mount["read_only"] = source, true
			if !slices.Contains(a.readOnly, source) {
				a.readOnly = append(a.readOnly, source)
			}
		}
		mounts = append(mounts, mount)
	}
	return mounts
}

// ownFolder returns where the copy has its own version of a folder of the original, or nothing when it has none.
func (a *adaptation) ownFolder(source string) string {
	for _, folder := range a.folders {
		inside, within := projects.FolderWithin(folder.Path, source)
		if !within && !projects.SameFolder(folder.Path, source) {
			continue
		}
		own := path.Join(foldersDir, folder.Key, inside)
		if folder.File {
			own = path.Join(own, path.Base(projects.ServerPath(folder.Path)))
		}
		return "./" + own
	}
	for _, original := range a.originals {
		if inside, within := projects.FolderWithin(original, source); within {
			return "./" + inside
		}
		if projects.SameFolder(original, source) {
			return "."
		}
	}
	return ""
}

// networks makes every network the copy's own: on a shared one, both apps would answer to the same names.
func (a *adaptation) networks() map[string]any {
	networks := map[string]any{}
	for key, network := range a.project.Networks {
		if !network.External && len(network.Ipam.Config) == 0 && network.Name == a.project.Name+"_"+key {
			continue
		}
		own := map[string]any{}
		if network.Internal {
			own["internal"] = true
		}
		networks[key] = replacement(own)
	}
	return networks
}

// volumeOverrides makes every volume the copy's own, wherever the original keeps it.
func (a *adaptation) volumeOverrides() map[string]any {
	volumes := map[string]any{}
	for key, volume := range a.project.Volumes {
		if _, linked := projects.BindVolumeDevice(volume); !linked && !a.volumes[key] {
			a.empty = append(a.empty, key)
		}
		if volume.External || len(volume.DriverOpts) > 0 || cmp.Or(volume.Driver, "local") != "local" || volume.Name != a.project.Name+"_"+key {
			volumes[key] = replacement(map[string]any{})
		}
	}
	for _, folder := range a.missing {
		if !slices.Contains(a.empty, folder) {
			a.empty = append(a.empty, folder)
		}
	}
	slices.Sort(a.empty)
	return volumes
}

// replacement returns a value that takes the place of the one in the Compose file, instead of joining it.
func replacement(value any) *yaml.Node {
	node := &yaml.Node{}
	if err := node.Encode(value); err != nil {
		return reset()
	}
	node.Tag = tagOverride
	return node
}

func reset() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tagReset, Value: "null"}
}

// singleFile returns the file that describes an app by itself, or why a copy cannot be described by adding one.
func singleFile(ctx context.Context, projectsDirectory, dir string) (string, error) {
	file, err := projects.DetectComposeFile(ctx, projectsDirectory, dir)
	if err != nil {
		return "", err
	}
	content, err := acfs.Host{}.ReadFile(ctx, file)
	if err != nil {
		return "", fmt.Errorf("read the files of the app: %w", err)
	}
	var document map[string]any
	if err = yaml.Unmarshal(content, &document); err != nil {
		return "", fmt.Errorf("read the files of the app: %w", err)
	}
	selected, err := projects.ComposeFileEnvSelection(ctx, projectsDirectory, dir)
	if err != nil {
		return "", err
	}
	if document["include"] != nil || len(selected) > 0 || projects.DetectComposeOverrideFile(ctx, dir) != "" {
		return "", blocked(types.TrialObstacleFiles, "the app is described by several files")
	}
	return file, nil
}

// writeOverride writes the override file next to the Compose file of the copy, under a name that lets it join in.
func (a *adaptation) writeOverride(ctx context.Context, dir string) error {
	content, err := a.override()
	if err != nil {
		return err
	}
	if err = (acfs.Root{Path: dir}).Write(ctx, "/"+overrideName, content, acfs.WriteOptions{Mode: 0o644}); err != nil {
		return fmt.Errorf("write the settings of the copy: %w", err)
	}
	return nil
}
