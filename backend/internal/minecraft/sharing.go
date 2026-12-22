package minecraft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
	mobyNetwork "github.com/moby/moby/api/types/network"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/updater/labels"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/mcserver"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/types/v3"
)

// Sharing the packs on the Internet: a small container of Nestor's own image serves the packs folder, read-only, on a
// port of its own, and nothing else. The box sends that port to the server, so players outside the home network
// download the pack without Nestor itself being reachable from the Internet.

type (
	// packSharing is the sharing the user chose.
	packSharing struct {
		Address string `json:"address"`
		Port    int    `json:"port"`
		Enabled bool   `json:"enabled"`
	}

	// SharingState is what Nestor shares before taking a server over, to put it back if the take-over fails.
	SharingState struct {
		stoppedOther string
		previous     packSharing
	}
)

const (
	sharingKey = "minecraft.packSharing"
	// sharingName is the container that serves the packs.
	sharingName = "nestor-packs"
	// sharingInnerPort is where it listens inside its container.
	sharingInnerPort = 8080
	// sharingPortLabel tells which port of the host the container was made for.
	sharingPortLabel = "app.nestor.packs.port"
	// defaultSharingPort is the port proposed when no configuration already uses one.
	defaultSharingPort = 8091
	// sharingUser runs the server: no account of the image, no right but reading the packs.
	sharingUser = "65532:65532"
	// helperBinary is the Nestor binary inside its own image.
	helperBinary = "/app/arcane"
	// packsMountPoint is where the container sees the packs folder.
	packsMountPoint = "/packs"
)

var (
	// PackVariables are the variables of a server's configuration that set its pack.
	PackVariables = []string{"RESOURCE_PACK", "RESOURCE_PACK_SHA1", "RESOURCE_PACK_ENFORCE"}

	hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

	errSharingUnavailable = common.Classify(common.ErrConflict, errors.New("the packs are shared on the Internet only when Nestor runs in Docker"))
	errSharingAddress     = common.Classify(common.ErrValidation, errors.New("the public address is a name (like example.com) or an IP address"))
	errSharingPort        = common.Classify(common.ErrValidation, errors.New("the port is a number from 1 to 65535"))
	errSharingNestorPort  = common.Classify(common.ErrValidation, errors.New("this port is Nestor's own: choose another one"))
	errPortTaken          = common.Classify(common.ErrConflict, errors.New("another container uses this port"))
	errNoPacksStorage     = common.Classify(common.ErrConflict, errors.New("the packs folder is inside Nestor's container: give Nestor's data folder a volume to share the packs"))
)

// base is the start of the packs' addresses: http://address:port, without the port when it is 80.
func (p packSharing) base() string {
	if p.Port == 80 {
		if strings.Contains(p.Address, ":") {
			return "http://[" + p.Address + "]"
		}
		return "http://" + p.Address
	}
	return "http://" + net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
}

func (s *MinecraftService) loadSharing(ctx context.Context) (packSharing, error) {
	sharing := packSharing{Port: defaultSharingPort}
	if s.kv == nil {
		return sharing, nil
	}
	raw, found, err := s.kv.Get(ctx, sharingKey)
	if err != nil || !found {
		return sharing, err
	}
	if err = json.Unmarshal([]byte(raw), &sharing); err != nil {
		return packSharing{Port: defaultSharingPort}, fmt.Errorf("read the packs sharing: %w", err)
	}
	return sharing, nil
}

func (s *MinecraftService) saveSharing(ctx context.Context, sharing packSharing) error {
	raw, err := json.Marshal(sharing)
	if err != nil {
		return err
	}
	return s.kv.Set(ctx, sharingKey, string(raw))
}

// splitAddress cleans what the user typed: a name or an IP, maybe with http://, a port or a path.
func splitAddress(typed string) (string, int, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", 0, nil
	}
	if !strings.Contains(typed, "://") {
		typed = "http://" + typed
	}
	parsed, err := url.Parse(typed)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return "", 0, errSharingAddress
	}
	host := parsed.Hostname()
	if _, ipErr := netip.ParseAddr(host); ipErr != nil && !hostName.MatchString(host) {
		return "", 0, errSharingAddress
	}
	port := 0
	if parsed.Port() != "" {
		if port, err = strconv.Atoi(parsed.Port()); err != nil || port < 1 || port > 65535 {
			return "", 0, errSharingPort
		}
	}
	return strings.ToLower(host), port, nil
}

// PackSharing tells how the packs are shared on the Internet, and what the page needs to propose it.
func (s *MinecraftService) PackSharing(ctx context.Context) (types.MinecraftPackSharing, error) {
	sharing, err := s.loadSharing(ctx)
	if err != nil {
		return types.MinecraftPackSharing{}, err
	}
	out := types.MinecraftPackSharing{
		Address:      sharing.Address,
		Port:         sharing.Port,
		Enabled:      sharing.Enabled,
		Available:    selfcontainer.RunningInContainer(),
		LocalAddress: s.localAddress(),
	}
	if helper, inspectErr := s.inspect(ctx, sharingName); inspectErr == nil && helper.State != nil && helper.State.Running && helper.Config != nil {
		out.Running = helper.Config.Labels[sharingPortLabel] == strconv.Itoa(sharing.Port)
	}
	if !sharing.Enabled && sharing.Address == "" {
		if address, port := s.packAddressInUse(ctx); address != "" {
			out.SuggestedAddress, out.SuggestedPort = address, port
		}
	}
	port := sharing.Port
	if !sharing.Enabled && out.SuggestedPort > 0 {
		port = out.SuggestedPort
	}
	if user, _, usedErr := s.portUser(ctx, port); usedErr == nil {
		out.PortTakenBy = user
	}
	return out, nil
}

// SetPackSharing turns the sharing on or off, at the address and port chosen. The servers get the new address of their
// pack at their next start.
func (s *MinecraftService) SetPackSharing(ctx context.Context, actor types.Actor, input types.MinecraftPackSharingInput) (types.MinecraftPackSharing, error) {
	address, typedPort, parseErr := splitAddress(input.Address)
	if parseErr != nil {
		return types.MinecraftPackSharing{}, parseErr
	}
	port := input.Port
	if port == 0 {
		port = typedPort
	}
	if port == 0 {
		port = defaultSharingPort
	}
	if port < 1 || port > 65535 {
		return types.MinecraftPackSharing{}, errSharingPort
	}
	sharing := packSharing{Address: address, Port: port, Enabled: input.Enabled}

	s.sharingMu.Lock()
	defer s.sharingMu.Unlock()
	if sharing.Enabled {
		if address == "" {
			return types.MinecraftPackSharing{}, errSharingAddress
		}
		if !selfcontainer.RunningInContainer() {
			return types.MinecraftPackSharing{}, errSharingUnavailable
		}
		if err := s.freePort(ctx, actor, port, input.StopOther); err != nil {
			return types.MinecraftPackSharing{}, err
		}
		if err := s.startSharing(ctx, port); err != nil {
			return types.MinecraftPackSharing{}, err
		}
	} else if err := s.removeSharing(ctx); err != nil {
		return types.MinecraftPackSharing{}, err
	}
	if err := s.saveSharing(ctx, sharing); err != nil {
		return types.MinecraftPackSharing{}, err
	}
	s.refreshPackURLs(ctx)
	return s.PackSharing(ctx)
}

// KeepSharing starts the packs container again when Nestor starts, made from Nestor's current image: after an update
// it runs the new one.
func (s *MinecraftService) KeepSharing(ctx context.Context) {
	for attempt := range 10 {
		done, err := s.keepSharingOnce(ctx)
		if done {
			return
		}
		if attempt == 9 {
			slog.WarnContext(ctx, "Could not start sharing the Minecraft packs", "error", err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

// keepSharingOnce checks the packs container once, and makes it again when it is missing, stopped or from another
// image of Nestor; it tells whether there is nothing left to do.
func (s *MinecraftService) keepSharingOnce(ctx context.Context) (bool, error) {
	s.sharingMu.Lock()
	defer s.sharingMu.Unlock()
	sharing, err := s.loadSharing(ctx)
	if err != nil {
		return false, err
	}
	if !sharing.Enabled || !selfcontainer.RunningInContainer() {
		return true, nil
	}
	current, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil {
		return false, err
	}
	helper, inspectErr := s.inspect(ctx, sharingName)
	if inspectErr == nil && helper.State != nil && helper.State.Running && helper.Image == current.Image &&
		helper.Config != nil && helper.Config.Labels[sharingPortLabel] == strconv.Itoa(sharing.Port) {
		return true, nil
	}
	if startErr := s.startSharing(ctx, sharing.Port); startErr != nil {
		return false, startErr
	}
	return true, nil
}

// localAddress is this server's address on the home network, where the box sends the port: Nestor's own address when
// it is a private one.
func (s *MinecraftService) localAddress() string {
	if s.appURL == nil {
		return ""
	}
	parsed, err := url.Parse(s.appURL())
	if err != nil {
		return ""
	}
	ip, err := netip.ParseAddr(parsed.Hostname())
	if err != nil || !ip.IsPrivate() {
		return ""
	}
	return ip.String()
}

// packAddressInUse is the address and port a server's configuration already gives its pack, when it is a public one:
// the place players already download packs from.
func (s *MinecraftService) packAddressInUse(ctx context.Context) (string, int) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return "", 0
	}
	for _, summary := range listed.Items {
		if !mcserver.IsImage(summary.Image) {
			continue
		}
		inspected, inspectErr := s.inspect(ctx, summary.ID)
		if inspectErr != nil || inspected.Config == nil {
			continue
		}
		pack := strings.TrimSpace(envMap(inspected.Config.Env)["RESOURCE_PACK"])
		parsed, parseErr := url.Parse(pack)
		if pack == "" || parseErr != nil || parsed.Scheme != "http" || !reachableFromInternet(pack) {
			continue
		}
		port, _ := strconv.Atoi(parsed.Port())
		return parsed.Hostname(), max(port, 80)
	}
	return "", 0
}

// portUser names the running container that publishes a port of the host, other than the packs container, and tells
// whether it is Nestor itself.
func (s *MinecraftService) portUser(ctx context.Context, port int) (string, bool, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{})
	})
	if err != nil {
		return "", false, err
	}
	selfID := ""
	if selfcontainer.RunningInContainer() {
		if current, selfErr := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer); selfErr == nil {
			selfID = current.ID
		}
	}
	for _, summary := range listed.Items {
		name := strings.TrimPrefix(firstOf(summary.Names), "/")
		if name == sharingName {
			continue
		}
		for _, published := range summary.Ports {
			if int(published.PublicPort) == port && published.Type == "tcp" {
				return name, summary.ID == selfID, nil
			}
		}
	}
	return "", false, nil
}

// freePort makes sure the port is free for the packs: another container that publishes it is stopped (kept, never
// deleted) when the user agreed.
func (s *MinecraftService) freePort(ctx context.Context, actor types.Actor, port int, stopOther bool) error {
	user, isNestor, err := s.portUser(ctx, port)
	if err != nil || user == "" {
		return err
	}
	if isNestor {
		return errSharingNestorPort
	}
	if !stopOther {
		return common.Classify(common.ErrConflict, fmt.Errorf("%w: %s", errPortTaken, user))
	}
	inspected, err := s.inspect(ctx, user)
	if err != nil {
		return err
	}
	// A container told to always restart would come back at the next start of the server and take the port again.
	if inspected.HostConfig != nil && inspected.HostConfig.RestartPolicy.Name == mobyContainer.RestartPolicyAlways {
		if _, updateErr := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerUpdateResult, error) {
			return cli.ContainerUpdate(ctx, inspected.ID, mobyClient.ContainerUpdateOptions{
				RestartPolicy: &mobyContainer.RestartPolicy{Name: mobyContainer.RestartPolicyUnlessStopped},
			})
		}); updateErr != nil {
			return fmt.Errorf("keep %s stopped: %w", user, updateErr)
		}
	}
	return s.containers.StopContainer(ctx, inspected.ID, actor)
}

// packsMount is how the packs container sees the packs folder: only that part of Nestor's own storage, read-only.
func packsMount(current *mobyContainer.InspectResponse) (mobyMount.Mount, error) {
	folder, err := filepath.Abs(packsDir)
	if err != nil {
		return mobyMount.Mount{}, err
	}
	folder = filepath.ToSlash(folder)
	var holder *mobyContainer.MountPoint
	for i := range current.Mounts {
		point := &current.Mounts[i]
		destination := strings.TrimRight(point.Destination, "/")
		if (folder == destination || strings.HasPrefix(folder, destination+"/")) && (holder == nil || len(point.Destination) > len(holder.Destination)) {
			holder = point
		}
	}
	if holder == nil {
		return mobyMount.Mount{}, errNoPacksStorage
	}
	inside := strings.TrimPrefix(strings.TrimPrefix(folder, strings.TrimRight(holder.Destination, "/")), "/")
	switch holder.Type {
	case mobyMount.TypeVolume:
		return mobyMount.Mount{
			Type:          mobyMount.TypeVolume,
			Source:        holder.Name,
			Target:        packsMountPoint,
			ReadOnly:      true,
			VolumeOptions: &mobyMount.VolumeOptions{NoCopy: true, Subpath: inside},
		}, nil
	case mobyMount.TypeBind:
		return mobyMount.Mount{Type: mobyMount.TypeBind, Source: path.Join(holder.Source, inside), Target: packsMountPoint, ReadOnly: true}, nil
	default:
		return mobyMount.Mount{}, errNoPacksStorage
	}
}

// startSharing (re)creates the packs container for a port of the host.
func (s *MinecraftService) startSharing(ctx context.Context, port int) error {
	current, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil {
		return fmt.Errorf("find Nestor's own container: %w", err)
	}
	mount, err := packsMount(current)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(packsDir, 0o755); err != nil {
		return fmt.Errorf("prepare the packs folder: %w", err)
	}
	if removeErr := s.removeSharing(ctx); removeErr != nil {
		return removeErr
	}
	inner := mobyNetwork.MustParsePort(strconv.Itoa(sharingInnerPort) + "/tcp")
	pids := int64(64)
	created, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerCreateResult, error) {
		return cli.ContainerCreate(ctx, mobyClient.ContainerCreateOptions{
			Name: sharingName,
			Config: &mobyContainer.Config{
				Image:        current.Image,
				Entrypoint:   []string{},
				Cmd:          []string{helperBinary, "serve-packs", "--dir", packsMountPoint, "--listen", ":" + strconv.Itoa(sharingInnerPort)},
				User:         sharingUser,
				ExposedPorts: mobyNetwork.PortSet{inner: {}},
				Labels: map[string]string{
					selfcontainer.InternalResourceLabel: "true",
					sharingPortLabel:                    strconv.Itoa(port),
					// Made from Nestor's image, it must not pass for Nestor itself.
					labels.LabelArcane: "false",
				},
			},
			// It only reads the packs: no capability, no privilege, a read-only system and little memory.
			HostConfig: &mobyContainer.HostConfig{
				PortBindings:   mobyNetwork.PortMap{inner: {{HostPort: strconv.Itoa(port)}}},
				Mounts:         []mobyMount.Mount{mount},
				RestartPolicy:  mobyContainer.RestartPolicy{Name: mobyContainer.RestartPolicyUnlessStopped},
				ReadonlyRootfs: true,
				CapDrop:        []string{"ALL"},
				SecurityOpt:    []string{"no-new-privileges:true"},
				Resources:      mobyContainer.Resources{Memory: 128 << 20, PidsLimit: &pids},
			},
		})
	})
	if err != nil {
		return fmt.Errorf("create the packs container: %w", err)
	}
	if _, err = s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerStartResult, error) {
		return cli.ContainerStart(ctx, created.ID, mobyClient.ContainerStartOptions{})
	}); err != nil {
		_ = s.removeSharing(context.WithoutCancel(ctx))
		if strings.Contains(err.Error(), "allocated") || strings.Contains(err.Error(), "address already in use") {
			return common.Classify(common.ErrConflict, fmt.Errorf("port %d is already used on the server, outside Docker", port))
		}
		return fmt.Errorf("start the packs container: %w", err)
	}
	return nil
}

// removeSharing deletes the packs container, if there is one.
func (s *MinecraftService) removeSharing(ctx context.Context) error {
	_, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerRemoveResult, error) {
		return cli.ContainerRemove(ctx, sharingName, mobyClient.ContainerRemoveOptions{Force: true})
	})
	if err != nil && !errdefs.IsNotFound(err) {
		return fmt.Errorf("remove the packs container: %w", err)
	}
	return nil
}

// refreshPackURLs gives every server that offers a pack from Nestor the pack's current address: it applies at its next
// start.
func (s *MinecraftService) refreshPackURLs(ctx context.Context) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return
	}
	base := s.packBase(ctx)
	for _, summary := range listed.Items {
		if !mcserver.IsImage(summary.Image) {
			continue
		}
		inspected, inspectErr := s.inspect(ctx, summary.ID)
		if inspectErr != nil || inspected.Config == nil || strings.TrimSpace(envMap(inspected.Config.Env)["RESOURCE_PACK"]) != "" {
			continue
		}
		info, ok := readPackInfo(inspected)
		if !ok {
			continue
		}
		content, _, readErr := s.readProperties(ctx, summary.ID)
		if readErr != nil {
			continue
		}
		current := readProperties(string(content))["resource-pack"]
		if !strings.HasSuffix(current, "/"+info.File) || current == base+"/"+info.File {
			continue
		}
		if _, writeErr := s.writeSettings(ctx, summary.ID, map[string]string{"resource-pack": base + "/" + info.File}); writeErr != nil {
			slog.WarnContext(ctx, "Could not give a Minecraft server the new address of its pack", "container", summary.ID, "error", writeErr)
		}
	}
}

// IsServer tells whether a container is a Minecraft server Nestor manages.
func IsServer(inspected mobyContainer.InspectResponse) bool {
	return inspected.Config != nil && mcserver.IsImage(inspected.Config.Image)
}

// PlayersOnline names the players online on a running server.
func (s *MinecraftService) PlayersOnline(ctx context.Context, id string) []string {
	return s.onlinePlayers(ctx, id)
}

// ConfiguredPack describes the pack a server's configuration sets, for Nestor to take it over with the server: where
// it is offered, and whether a container of this server serves it at a public address Nestor could serve its packs at.
func (s *MinecraftService) ConfiguredPack(ctx context.Context, inspected mobyContainer.InspectResponse) *types.TakeoverPack {
	if inspected.Config == nil {
		return nil
	}
	values := envMap(inspected.Config.Env)
	address := strings.TrimSpace(values["RESOURCE_PACK"])
	if address == "" {
		return nil
	}
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil
	}
	pack := &types.TakeoverPack{URL: address, Required: strings.EqualFold(values["RESOURCE_PACK_ENFORCE"], "true")}
	if sharing, loadErr := s.loadSharing(ctx); loadErr == nil && sharing.Enabled {
		pack.Shared = true
		return pack
	}
	if parsed.Scheme != "http" || !reachableFromInternet(address) {
		return pack
	}
	port, _ := strconv.Atoi(parsed.Port())
	port = max(port, 80)
	if user, isNestor, usedErr := s.portUser(ctx, port); usedErr == nil && user != "" && !isNestor && selfcontainer.RunningInContainer() {
		pack.ShareAddress, pack.SharePort, pack.PortTakenBy = parsed.Hostname(), port, user
	}
	return pack
}

// ShareAt shares the packs at an address and port, stopping the container that serves that port now; the state it
// returns puts things back with RestoreSharing.
func (s *MinecraftService) ShareAt(ctx context.Context, actor types.Actor, address string, port int) (SharingState, error) {
	previous, err := s.loadSharing(ctx)
	if err != nil {
		return SharingState{}, err
	}
	other, _, err := s.portUser(ctx, port)
	if err != nil {
		return SharingState{}, err
	}
	if _, err = s.SetPackSharing(ctx, actor, types.MinecraftPackSharingInput{Address: address, Port: port, Enabled: true, StopOther: true}); err != nil {
		return SharingState{}, err
	}
	return SharingState{previous: previous, stoppedOther: other}, nil
}

// RestoreSharing puts the sharing back as it was, and starts again the container it stopped.
func (s *MinecraftService) RestoreSharing(ctx context.Context, actor types.Actor, state SharingState) {
	if _, err := s.SetPackSharing(ctx, actor, types.MinecraftPackSharingInput{Address: state.previous.Address, Port: state.previous.Port, Enabled: state.previous.Enabled}); err != nil {
		slog.WarnContext(ctx, "Could not put the packs sharing back", "error", err)
	}
	if state.stoppedOther != "" {
		if err := s.containers.StartContainer(ctx, state.stoppedOther, actor); err != nil {
			slog.WarnContext(ctx, "Could not start again the container that served the packs", "container", state.stoppedOther, "error", err)
		}
	}
}
