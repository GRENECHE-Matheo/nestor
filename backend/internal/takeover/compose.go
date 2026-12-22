package takeover

import (
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyImage "github.com/moby/moby/api/types/image"
	mobyMount "github.com/moby/moby/api/types/mount"
	"go.yaml.in/yaml/v4"
)

// The compose file of an app Nestor takes over is written from what Docker says of its containers, so it describes
// exactly what runs: the same image, settings, storage and networks. Only what differs from the image's own defaults is
// written, to stay readable. Storage and networks are used where they are, under their names: nothing is copied, moved
// or created again.

type (
	// composeFile is the compose file Nestor writes; the fields are in the order of the file.
	composeFile struct {
		Name     string                       `yaml:"name"`
		Services map[string]*composeService   `yaml:"services"`
		Networks map[string]composeExternal   `yaml:"networks,omitempty"`
		Volumes  map[string]composeExternal   `yaml:"volumes,omitempty"`
		Configs  map[string]composeConfigFile `yaml:"configs,omitempty"`
		// Files are written in the project folder, beside the compose file: the configs read them.
		Files []stackFile `yaml:"-"`
	}

	// composeConfigFile is a file of the project folder that compose mounts in the containers that name it.
	composeConfigFile struct {
		File string `yaml:"file"`
	}

	composeConfigRef struct {
		Source string `yaml:"source"`
		Target string `yaml:"target"`
	}

	// stackFile is a file a compose stack copied into a container's own layer: a config or secret given by content.
	// Docker inspect does not show it, and recreating the container loses it, so Nestor keeps it in the project folder.
	stackFile struct {
		// Target is where the container reads it.
		Target string
		// Path is where Nestor keeps it, in the project folder.
		Path    string
		Content []byte
		Mode    fs.FileMode
	}

	// composeExternal is a network or a volume that exists already, used under its own name.
	composeExternal struct {
		Name     string `yaml:"name"`
		External bool   `yaml:"external"`
	}

	composeService struct { //nolint:govet // The order of the fields is the order of the file.
		Image           string                       `yaml:"image"`
		ContainerName   string                       `yaml:"container_name,omitempty"`
		Scale           int                          `yaml:"scale,omitempty"`
		Hostname        string                       `yaml:"hostname,omitempty"`
		Domainname      string                       `yaml:"domainname,omitempty"`
		User            string                       `yaml:"user,omitempty"`
		WorkingDir      string                       `yaml:"working_dir,omitempty"`
		Entrypoint      []string                     `yaml:"entrypoint,omitempty"`
		Command         []string                     `yaml:"command,omitempty"`
		Environment     map[string]string            `yaml:"environment,omitempty"`
		Ports           []string                     `yaml:"ports,omitempty"`
		Expose          []string                     `yaml:"expose,omitempty"`
		Volumes         []composeVolume              `yaml:"volumes,omitempty"`
		VolumesFrom     []string                     `yaml:"volumes_from,omitempty"`
		Tmpfs           []string                     `yaml:"tmpfs,omitempty"`
		Configs         []composeConfigRef           `yaml:"configs,omitempty"`
		NetworkMode     string                       `yaml:"network_mode,omitempty"`
		Networks        map[string]composeEndpoint   `yaml:"networks,omitempty"`
		DNS             []string                     `yaml:"dns,omitempty"`
		DNSSearch       []string                     `yaml:"dns_search,omitempty"`
		DNSOpt          []string                     `yaml:"dns_opt,omitempty"`
		ExtraHosts      []string                     `yaml:"extra_hosts,omitempty"`
		Restart         string                       `yaml:"restart,omitempty"`
		DependsOn       map[string]composeDependency `yaml:"depends_on,omitempty"`
		Tty             bool                         `yaml:"tty,omitempty"`
		StdinOpen       bool                         `yaml:"stdin_open,omitempty"`
		Init            bool                         `yaml:"init,omitempty"`
		Privileged      bool                         `yaml:"privileged,omitempty"`
		ReadOnly        bool                         `yaml:"read_only,omitempty"`
		CapAdd          []string                     `yaml:"cap_add,omitempty"`
		CapDrop         []string                     `yaml:"cap_drop,omitempty"`
		SecurityOpt     []string                     `yaml:"security_opt,omitempty"`
		Devices         []string                     `yaml:"devices,omitempty"`
		GroupAdd        []string                     `yaml:"group_add,omitempty"`
		Sysctls         map[string]string            `yaml:"sysctls,omitempty"`
		Ulimits         map[string]composeUlimit     `yaml:"ulimits,omitempty"`
		PidMode         string                       `yaml:"pid,omitempty"`
		IpcMode         string                       `yaml:"ipc,omitempty"`
		UsernsMode      string                       `yaml:"userns_mode,omitempty"`
		Runtime         string                       `yaml:"runtime,omitempty"`
		ShmSize         int64                        `yaml:"shm_size,omitempty"`
		MemLimit        int64                        `yaml:"mem_limit,omitempty"`
		MemReservation  int64                        `yaml:"mem_reservation,omitempty"`
		MemswapLimit    int64                        `yaml:"memswap_limit,omitempty"`
		Cpus            float64                      `yaml:"cpus,omitempty"`
		CPUShares       int64                        `yaml:"cpu_shares,omitempty"`
		CPUQuota        int64                        `yaml:"cpu_quota,omitempty"`
		CPUPeriod       int64                        `yaml:"cpu_period,omitempty"`
		Cpuset          string                       `yaml:"cpuset,omitempty"`
		PidsLimit       int64                        `yaml:"pids_limit,omitempty"`
		OomScoreAdj     int                          `yaml:"oom_score_adj,omitempty"`
		StopSignal      string                       `yaml:"stop_signal,omitempty"`
		StopGracePeriod string                       `yaml:"stop_grace_period,omitempty"`
		Healthcheck     *composeHealthcheck          `yaml:"healthcheck,omitempty"`
		Logging         *composeLogging              `yaml:"logging,omitempty"`
		Deploy          *composeDeploy               `yaml:"deploy,omitempty"`
		Labels          map[string]string            `yaml:"labels,omitempty"`
	}

	composeVolume struct { //nolint:govet // The order of the fields is the order of the file.
		Type     string             `yaml:"type"`
		Source   string             `yaml:"source,omitempty"`
		Target   string             `yaml:"target"`
		ReadOnly bool               `yaml:"read_only,omitempty"`
		Bind     *composeBindOption `yaml:"bind,omitempty"`
		Volume   *composeVolOption  `yaml:"volume,omitempty"`
	}

	composeBindOption struct {
		Propagation    string `yaml:"propagation,omitempty"`
		CreateHostPath bool   `yaml:"create_host_path"`
	}

	composeVolOption struct {
		Subpath string `yaml:"subpath,omitempty"`
		NoCopy  bool   `yaml:"nocopy,omitempty"`
	}

	composeEndpoint struct {
		IPv4Address string   `yaml:"ipv4_address,omitempty"`
		IPv6Address string   `yaml:"ipv6_address,omitempty"`
		Aliases     []string `yaml:"aliases,omitempty"`
		GwPriority  int      `yaml:"gw_priority,omitempty"`
	}

	composeDependency struct {
		Condition string `yaml:"condition"`
		Required  bool   `yaml:"required"`
		Restart   bool   `yaml:"restart,omitempty"`
	}

	composeUlimit struct {
		Soft int64 `yaml:"soft"`
		Hard int64 `yaml:"hard"`
	}

	composeHealthcheck struct { //nolint:govet // The order of the fields is the order of the file.
		Test          []string `yaml:"test,omitempty"`
		Interval      string   `yaml:"interval,omitempty"`
		Timeout       string   `yaml:"timeout,omitempty"`
		StartPeriod   string   `yaml:"start_period,omitempty"`
		StartInterval string   `yaml:"start_interval,omitempty"`
		Retries       int      `yaml:"retries,omitempty"`
		Disable       bool     `yaml:"disable,omitempty"`
	}

	composeLogging struct {
		Options map[string]string `yaml:"options,omitempty"`
		Driver  string            `yaml:"driver"`
	}

	composeDeploy struct {
		Resources composeResources `yaml:"resources"`
	}

	composeResources struct {
		Reservations composeReservations `yaml:"reservations"`
	}

	composeReservations struct {
		Devices []composeDevice `yaml:"devices"`
	}

	composeDevice struct {
		Options      map[string]string `yaml:"options,omitempty"`
		Driver       string            `yaml:"driver,omitempty"`
		Count        string            `yaml:"count,omitempty"`
		DeviceIDs    []string          `yaml:"device_ids,omitempty"`
		Capabilities []string          `yaml:"capabilities"`
	}

	// imageDefaults is what an image sets by itself: a container keeps it without anyone asking.
	imageDefaults struct {
		Labels       map[string]string
		ExposedPorts map[string]struct{}
		Health       *mobyContainer.HealthConfig
		User         string
		WorkingDir   string
		StopSignal   string
		Env          []string
		Cmd          []string
		Entrypoint   []string
	}
)

const (
	composeLabelPrefix = "com.docker.compose."
	// defaultShmSize is the /dev/shm Docker gives a container unless told otherwise.
	defaultShmSize = 64 << 20
	// stackFilesDir is the folder of the project that keeps the files stacks copied into their containers.
	stackFilesDir = "fichiers-de-la-pile"
)

var serviceNameCharacters = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// defaultsOf reads what an image sets by itself.
func defaultsOf(inspected mobyImage.InspectResponse) imageDefaults {
	config := inspected.Config
	if config == nil {
		return imageDefaults{}
	}
	defaults := imageDefaults{
		Env:          config.Env,
		Cmd:          config.Cmd,
		Entrypoint:   config.Entrypoint,
		Labels:       config.Labels,
		ExposedPorts: config.ExposedPorts,
		User:         config.User,
		WorkingDir:   config.WorkingDir,
		StopSignal:   config.StopSignal,
	}
	if health := config.Healthcheck; health != nil {
		defaults.Health = &mobyContainer.HealthConfig{
			Test:          health.Test,
			Interval:      health.Interval,
			Timeout:       health.Timeout,
			StartPeriod:   health.StartPeriod,
			StartInterval: health.StartInterval,
			Retries:       health.Retries,
		}
	}
	return defaults
}

// serviceNameOf is the service a container belongs to: its compose service (sanitised), or its own name.
func serviceNameOf(inspected mobyContainer.InspectResponse) string {
	raw := containerName(inspected)
	if inspected.Config != nil {
		if service := strings.TrimSpace(inspected.Config.Labels[composeLabelPrefix+"service"]); service != "" {
			raw = service
		}
	}
	name := strings.Trim(serviceNameCharacters.ReplaceAllString(raw, "-"), "-.")
	if name == "" || name == "." || name == ".." {
		return "app"
	}
	return name
}

func containerName(inspected mobyContainer.InspectResponse) string {
	return strings.TrimPrefix(inspected.Name, "/")
}

// buildCompose describes containers as one compose project. leaveOut names, per container identifier, variables not to
// keep, and copied the files their stack copied into them. It returns the file and what could not be kept as it was.
func buildCompose(
	project string,
	containers []mobyContainer.InspectResponse,
	images map[string]imageDefaults,
	leaveOut map[string][]string,
	copied map[string][]stackFile,
) (composeFile, []string) {
	file := composeFile{Name: project, Services: map[string]*composeService{}}
	var notes []string
	serviceOf := map[string]string{}
	groups := map[string][]mobyContainer.InspectResponse{}
	for _, inspected := range containers {
		service := serviceNameOf(inspected)
		serviceOf[inspected.ID] = service
		groups[service] = append(groups[service], inspected)
	}
	for _, service := range slices.Sorted(maps.Keys(groups)) {
		members := groups[service]
		slices.SortFunc(members, func(a, b mobyContainer.InspectResponse) int { return strings.Compare(a.Name, b.Name) })
		built, serviceNotes := describe(members[0], images[members[0].Image], leaveOut[members[0].ID], serviceOf, containers, &file)
		if len(members) > 1 {
			// Several containers of one service cannot share a name: compose names them.
			built.ContainerName = ""
			built.Scale = len(members)
		}
		file.Services[service] = built
		notes = append(notes, serviceNotes...)
		notes = append(notes, keepStackFiles(service, built, copied[members[0].ID], &file)...)
	}
	return file, notes
}

// keepStackFiles mounts the files a stack copied into the service's container where they were, from the project folder,
// so the container gets them back each time compose creates it.
func keepStackFiles(service string, built *composeService, files []stackFile, file *composeFile) []string {
	if len(files) == 0 {
		return nil
	}
	if file.Configs == nil {
		file.Configs = map[string]composeConfigFile{}
	}
	folder := path.Join(stackFilesDir, service)
	if !strings.HasPrefix(folder, stackFilesDir+"/") || slices.Contains(strings.Split(folder, "/"), "..") {
		return nil
	}
	targets := make([]string, 0, len(files))
	for _, kept := range files {
		cleanTarget := strings.TrimPrefix(path.Clean("/"+kept.Target), "/")
		kept.Path = path.Clean(path.Join(folder, cleanTarget))
		if !strings.HasPrefix(kept.Path, folder+"/") || slices.Contains(strings.Split(kept.Path, "/"), "..") {
			continue
		}
		key := strings.Trim(serviceNameCharacters.ReplaceAllString(service+kept.Target, "-"), "-")
		for base, n := key, 2; ; n++ {
			if _, taken := file.Configs[key]; !taken {
				break
			}
			key = base + "-" + strconv.Itoa(n)
		}
		// Both paths come from inside the container: as literals, compose never reads « ${…} » in them as a variable.
		file.Configs[key] = composeConfigFile{File: "./" + literal(kept.Path)}
		built.Configs = append(built.Configs, composeConfigRef{Source: key, Target: literal(kept.Target)})
		file.Files = append(file.Files, kept)
		targets = append(targets, kept.Target)
	}
	return []string{service + ": " + strings.Join(targets, ", ") + " came from its stack, not from its storage: Nestor keeps a copy in " + folder +
		" and mounts it at the same place, read-only"}
}

// describe writes one container as a compose service, adding the networks and volumes it uses to the file.
func describe(
	inspected mobyContainer.InspectResponse,
	image imageDefaults,
	leaveOut []string,
	serviceOf map[string]string,
	all []mobyContainer.InspectResponse,
	file *composeFile,
) (*composeService, []string) {
	config := inspected.Config
	host := inspected.HostConfig
	if config == nil {
		config = &mobyContainer.Config{}
	}
	if host == nil {
		host = &mobyContainer.HostConfig{}
	}
	var notes []string
	service := &composeService{
		Image:         imageReference(config.Image, inspected.Image),
		ContainerName: containerName(inspected),
		Domainname:    config.Domainname,
		Tty:           config.Tty,
		StdinOpen:     config.OpenStdin,
		Privileged:    host.Privileged,
		ReadOnly:      host.ReadonlyRootfs,
		CapAdd:        host.CapAdd,
		CapDrop:       host.CapDrop,
		SecurityOpt:   host.SecurityOpt,
		GroupAdd:      host.GroupAdd,
		Sysctls:       host.Sysctls,
		DNSSearch:     host.DNSSearch,
		DNSOpt:        host.DNSOptions,
		ExtraHosts:    host.ExtraHosts,
		OomScoreAdj:   host.OomScoreAdj,
		Init:          host.Init != nil && *host.Init,
	}
	if config.Hostname != "" && !strings.HasPrefix(inspected.ID, config.Hostname) {
		service.Hostname = config.Hostname
	}
	if config.User != image.User {
		service.User = config.User
	}
	if config.WorkingDir != image.WorkingDir {
		service.WorkingDir = config.WorkingDir
	}
	// Docker takes the image's command only when the entrypoint is the image's too.
	if !slices.Equal(config.Entrypoint, image.Entrypoint) {
		service.Entrypoint = literals(config.Entrypoint)
		service.Command = literals(config.Cmd)
	} else if !slices.Equal(config.Cmd, image.Cmd) {
		service.Command = literals(config.Cmd)
	}
	service.Environment = environmentOf(config.Env, image.Env, leaveOut)
	service.Labels = labelsOf(config.Labels, image.Labels)
	if config.StopSignal != "" && config.StopSignal != image.StopSignal {
		service.StopSignal = config.StopSignal
	}
	if config.StopTimeout != nil {
		service.StopGracePeriod = strconv.Itoa(*config.StopTimeout) + "s"
	}
	service.Healthcheck = healthcheckOf(config.Healthcheck, image.Health)

	service.Ports, service.Expose = portsOf(inspected, image)
	service.Volumes, service.Tmpfs = mountsOf(inspected, file)
	for _, source := range host.VolumesFrom {
		service.VolumesFrom = append(service.VolumesFrom, "container:"+source)
	}
	var networkNotes []string
	service.NetworkMode, service.Networks, networkNotes = networksOf(inspected, serviceOf, all, file)
	notes = append(notes, networkNotes...)
	for _, address := range host.DNS {
		service.DNS = append(service.DNS, address.String())
	}
	if len(host.Links) > 0 {
		notes = append(notes, containerName(inspected)+": the old links between containers (--link) are not kept; containers on one network reach each other by name")
	}

	if name := string(host.RestartPolicy.Name); name != "" && name != "no" {
		service.Restart = name
		if name == "on-failure" && host.RestartPolicy.MaximumRetryCount > 0 {
			service.Restart = "on-failure:" + strconv.Itoa(host.RestartPolicy.MaximumRetryCount)
		}
	}
	service.DependsOn = dependenciesOf(config.Labels[composeLabelPrefix+"depends_on"], serviceOf)
	if mode := string(host.PidMode); mode != "" {
		service.PidMode = mode
	}
	if mode := string(host.IpcMode); mode != "" && mode != "private" && mode != "shareable" {
		service.IpcMode = mode
	}
	if mode := string(host.UsernsMode); mode != "" {
		service.UsernsMode = mode
	}
	if host.Runtime != "" && host.Runtime != "runc" {
		service.Runtime = host.Runtime
	}
	if host.ShmSize > 0 && host.ShmSize != defaultShmSize {
		service.ShmSize = host.ShmSize
	}
	resources(service, host.Resources)
	if logConfig := host.LogConfig; logConfig.Type != "" && (logConfig.Type != "json-file" || len(logConfig.Config) > 0) {
		service.Logging = &composeLogging{Driver: logConfig.Type, Options: logConfig.Config}
	}
	return service, notes
}

// imageReference names the image as the container was given it, or by its identifier when it was given none.
func imageReference(configured, id string) string {
	if configured != "" && !strings.HasPrefix(configured, "sha256:") {
		return configured
	}
	return cmp.Or(configured, id)
}

// environmentOf keeps the variables set for the container, not those its image sets by itself.
func environmentOf(env, imageEnv, leaveOut []string) map[string]string {
	fromImage := map[string]bool{}
	for _, entry := range imageEnv {
		fromImage[entry] = true
	}
	values := map[string]string{}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || fromImage[entry] || slices.Contains(leaveOut, key) {
			continue
		}
		values[key] = literal(value)
	}
	return values
}

// labelsOf keeps the labels set for the container, not those of its image or the ones compose writes itself.
func labelsOf(labels, imageLabels map[string]string) map[string]string {
	kept := map[string]string{}
	for key, value := range labels {
		if strings.HasPrefix(key, composeLabelPrefix) || strings.HasPrefix(key, "desktop.docker.io/") {
			continue
		}
		if imageValue, fromImage := imageLabels[key]; fromImage && imageValue == value {
			continue
		}
		kept[key] = literal(value)
	}
	return kept
}

func healthcheckOf(health, imageHealth *mobyContainer.HealthConfig) *composeHealthcheck {
	if health == nil || sameHealth(health, imageHealth) {
		return nil
	}
	if len(health.Test) > 0 && health.Test[0] == "NONE" {
		return &composeHealthcheck{Disable: true}
	}
	check := &composeHealthcheck{Test: literals(health.Test), Retries: health.Retries}
	check.Interval = duration(health.Interval)
	check.Timeout = duration(health.Timeout)
	check.StartPeriod = duration(health.StartPeriod)
	check.StartInterval = duration(health.StartInterval)
	return check
}

func sameHealth(a, b *mobyContainer.HealthConfig) bool {
	if b == nil {
		return len(a.Test) == 0
	}
	return slices.Equal(a.Test, b.Test) && a.Interval == b.Interval && a.Timeout == b.Timeout &&
		a.StartPeriod == b.StartPeriod && a.StartInterval == b.StartInterval && a.Retries == b.Retries
}

func duration(value time.Duration) string {
	if value <= 0 {
		return ""
	}
	return value.String()
}

// portsOf writes the published ports, and the ports opened to other containers beyond the image's.
func portsOf(inspected mobyContainer.InspectResponse, image imageDefaults) ([]string, []string) {
	host := inspected.HostConfig
	if host == nil {
		return nil, nil
	}
	var published []string
	seen := map[string]bool{}
	for port, bindings := range host.PortBindings {
		inside := strings.TrimSuffix(port.String(), "/tcp")
		for _, binding := range bindings {
			entry := inside
			if binding.HostPort != "" {
				entry = binding.HostPort + ":" + inside
			}
			if address := binding.HostIP; address.IsValid() && !address.IsUnspecified() {
				ip := address.String()
				if address.Is6() {
					ip = "[" + ip + "]"
				}
				entry = ip + ":" + entry
			}
			if !seen[entry] {
				seen[entry] = true
				published = append(published, entry)
			}
		}
	}
	slices.Sort(published)
	var exposed []string
	if inspected.Config != nil {
		for port := range inspected.Config.ExposedPorts {
			key := port.String()
			if _, fromImage := image.ExposedPorts[key]; fromImage {
				continue
			}
			if _, isPublished := host.PortBindings[port]; isPublished {
				continue
			}
			exposed = append(exposed, strings.TrimSuffix(key, "/tcp"))
		}
	}
	slices.Sort(exposed)
	return published, exposed
}

// mountsOf writes the container's storage where it is: folders of the server as they are, volumes under their names
// (anonymous ones included, which compose would otherwise make anew, empty).
func mountsOf(inspected mobyContainer.InspectResponse, file *composeFile) ([]composeVolume, []string) {
	var volumes []composeVolume
	var tmpfs []string
	declared := map[string]mobyMount.Mount{}
	if inspected.HostConfig != nil {
		for _, mount := range inspected.HostConfig.Mounts {
			declared[mount.Target] = mount
		}
		for target, options := range inspected.HostConfig.Tmpfs {
			tmpfs = append(tmpfs, strings.TrimSuffix(target+":"+options, ":"))
		}
	}
	for _, point := range inspected.Mounts {
		switch point.Type {
		case mobyMount.TypeBind:
			volume := composeVolume{Type: "bind", Source: point.Source, Target: point.Destination, ReadOnly: !point.RW}
			option := &composeBindOption{Propagation: string(point.Propagation)}
			if option.Propagation == "rprivate" {
				option.Propagation = ""
			}
			volume.Bind = option
			volumes = append(volumes, volume)
		case mobyMount.TypeVolume:
			if point.Name == "" {
				continue
			}
			key := volumeKey(point.Name, file)
			volume := composeVolume{Type: "volume", Source: key, Target: point.Destination, ReadOnly: !point.RW}
			if mount, ok := declared[point.Destination]; ok && mount.VolumeOptions != nil && mount.VolumeOptions.Subpath != "" {
				volume.Volume = &composeVolOption{Subpath: mount.VolumeOptions.Subpath}
			}
			volumes = append(volumes, volume)
		case mobyMount.TypeTmpfs:
			if !slices.ContainsFunc(tmpfs, func(entry string) bool { return strings.HasPrefix(entry, point.Destination) }) {
				tmpfs = append(tmpfs, point.Destination)
			}
		default:
		}
	}
	slices.SortFunc(volumes, func(a, b composeVolume) int { return strings.Compare(a.Target, b.Target) })
	slices.Sort(tmpfs)
	return volumes, tmpfs
}

// volumeKey declares an existing volume in the file, under a short key, and returns the key.
func volumeKey(name string, file *composeFile) string {
	if file.Volumes == nil {
		file.Volumes = map[string]composeExternal{}
	}
	for key, volume := range file.Volumes {
		if volume.Name == name {
			return key
		}
	}
	key := strings.Trim(serviceNameCharacters.ReplaceAllString(name, "_"), "_.-")
	if len(key) > 40 {
		key = "volume_" + key[:12]
	}
	key = cmp.Or(key, "data")
	base := key
	for i := 2; ; i++ {
		if _, taken := file.Volumes[key]; !taken {
			break
		}
		key = base + "_" + strconv.Itoa(i)
	}
	file.Volumes[key] = composeExternal{Name: name, External: true}
	return key
}

// networksOf keeps the container on the same networks, with the same names and addresses: they are used as they are.
func networksOf(inspected mobyContainer.InspectResponse, serviceOf map[string]string, all []mobyContainer.InspectResponse, file *composeFile) (string, map[string]composeEndpoint, []string) {
	mode := ""
	if inspected.HostConfig != nil {
		mode = string(inspected.HostConfig.NetworkMode)
	}
	switch {
	case mode == "host" || mode == "none":
		return mode, nil, nil
	case strings.HasPrefix(mode, "container:"):
		target := strings.TrimPrefix(mode, "container:")
		for _, other := range all {
			if other.ID == target || strings.HasPrefix(other.ID, target) || containerName(other) == target {
				return "service:" + serviceOf[other.ID], nil, nil
			}
		}
		return mode, nil, nil
	}
	var endpoints map[string]composeEndpoint
	var notes []string
	if inspected.NetworkSettings == nil {
		return "", nil, nil
	}
	names := slices.Sorted(maps.Keys(inspected.NetworkSettings.Networks))
	if len(names) == 1 && names[0] == "bridge" {
		return "bridge", nil, nil
	}
	own := map[string]bool{containerName(inspected): true, serviceNameOf(inspected): true}
	for _, name := range names {
		if name == "bridge" {
			notes = append(notes, containerName(inspected)+": it leaves Docker's default network, it stays on its other networks")
			continue
		}
		settings := inspected.NetworkSettings.Networks[name]
		endpoint := composeEndpoint{}
		if settings != nil {
			for _, alias := range settings.Aliases {
				if !own[alias] && !strings.HasPrefix(inspected.ID, alias) && !slices.Contains(endpoint.Aliases, alias) {
					endpoint.Aliases = append(endpoint.Aliases, alias)
				}
			}
			if settings.IPAMConfig != nil {
				if settings.IPAMConfig.IPv4Address.IsValid() {
					endpoint.IPv4Address = settings.IPAMConfig.IPv4Address.String()
				}
				if settings.IPAMConfig.IPv6Address.IsValid() {
					endpoint.IPv6Address = settings.IPAMConfig.IPv6Address.String()
				}
			}
			endpoint.GwPriority = settings.GwPriority
		}
		if endpoints == nil {
			endpoints = map[string]composeEndpoint{}
		}
		endpoints[networkKey(name, file)] = endpoint
	}
	return "", endpoints, notes
}

// networkKey declares an existing network in the file under its own name.
func networkKey(name string, file *composeFile) string {
	if file.Networks == nil {
		file.Networks = map[string]composeExternal{}
	}
	file.Networks[name] = composeExternal{Name: name, External: true}
	return name
}

// dependenciesOf reads the order compose started the services in, as it wrote it on the container.
func dependenciesOf(label string, serviceOf map[string]string) map[string]composeDependency {
	known := map[string]bool{}
	for _, service := range serviceOf {
		known[service] = true
	}
	var dependencies map[string]composeDependency
	for entry := range strings.SplitSeq(label, ",") {
		parts := strings.Split(strings.TrimSpace(entry), ":")
		if len(parts) < 2 || !known[parts[0]] {
			continue
		}
		dependency := composeDependency{Condition: parts[1], Required: true}
		if len(parts) > 2 {
			dependency.Restart = parts[2] == "true"
		}
		if dependencies == nil {
			dependencies = map[string]composeDependency{}
		}
		dependencies[parts[0]] = dependency
	}
	return dependencies
}

// resources writes the container's limits: memory, processors, devices.
func resources(service *composeService, limits mobyContainer.Resources) {
	service.MemLimit = limits.Memory
	service.MemReservation = limits.MemoryReservation
	// Docker allows twice the memory limit in all, swap included, unless told otherwise.
	if limits.MemorySwap != 0 && limits.MemorySwap != 2*limits.Memory {
		service.MemswapLimit = limits.MemorySwap
	}
	if limits.NanoCPUs > 0 {
		service.Cpus = float64(limits.NanoCPUs) / 1e9
	}
	service.CPUShares = limits.CPUShares
	service.CPUQuota = limits.CPUQuota
	service.CPUPeriod = limits.CPUPeriod
	service.Cpuset = limits.CpusetCpus
	if limits.PidsLimit != nil && *limits.PidsLimit > 0 {
		service.PidsLimit = *limits.PidsLimit
	}
	for _, device := range limits.Devices {
		entry := device.PathOnHost + ":" + device.PathInContainer
		if device.CgroupPermissions != "" && device.CgroupPermissions != "rwm" {
			entry += ":" + device.CgroupPermissions
		}
		service.Devices = append(service.Devices, entry)
	}
	for _, limit := range limits.Ulimits {
		if limit == nil {
			continue
		}
		if service.Ulimits == nil {
			service.Ulimits = map[string]composeUlimit{}
		}
		service.Ulimits[limit.Name] = composeUlimit{Soft: limit.Soft, Hard: limit.Hard}
	}
	for _, request := range limits.DeviceRequests {
		device := composeDevice{Driver: request.Driver, DeviceIDs: request.DeviceIDs, Options: request.Options}
		switch {
		case request.Count < 0:
			device.Count = "all"
		case request.Count > 0:
			device.Count = strconv.Itoa(request.Count)
		}
		for _, capabilities := range request.Capabilities {
			device.Capabilities = append(device.Capabilities, capabilities...)
		}
		if service.Deploy == nil {
			service.Deploy = &composeDeploy{}
		}
		service.Deploy.Resources.Reservations.Devices = append(service.Deploy.Resources.Reservations.Devices, device)
	}
}

// literal keeps a value as it is: compose would read a $ as the start of a variable.
func literal(value string) string {
	return strings.ReplaceAll(value, "$", "$$")
}

func literals(values []string) []string {
	if values == nil {
		return nil
	}
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = literal(value)
	}
	return out
}

// render writes the compose file.
func (f composeFile) render() (string, error) {
	out, err := yaml.Marshal(f)
	if err != nil {
		return "", fmt.Errorf("write the compose file: %w", err)
	}
	return string(out), nil
}
