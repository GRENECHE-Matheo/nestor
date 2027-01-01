// Package computer keeps the PCs of the home network that Nestor can wake up (« Mes PC »), tells whether they are
// on, and wakes them with a Wake-on-LAN packet.
package computer

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	mobyStdCopy "github.com/moby/moby/api/pkg/stdcopy"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/pkg/lanscan"
	"getarcane.dev/arcane/v3/pkg/linkcode"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/arcane/v3/pkg/wol"
	"getarcane.dev/types/v3"
)

type (
	probeCacheEntry struct {
		checkedAt time.Time
		online    bool
	}

	ComputerService struct {
		kv              *kv.KVService
		docker          *dockerInternal.DockerClientService
		probeCache      map[string]probeCacheEntry
		subscribers     map[chan []types.ComputerState]struct{}
		watchWake       chan struct{}
		watchCancel     context.CancelFunc
		helperSem       chan struct{}
		lastSnapshot    []types.ComputerState
		helperCachedImg string
		lastSig         string
		helperCachedAt  time.Time
		agents          agentState
		linkCodes       linkcode.Codes[struct{}]
		writes          sync.Mutex
		probeMu         sync.Mutex
		helperMu        sync.Mutex
		watchMu         sync.Mutex
		helperCachedSet bool
	}

	helperOptions struct {
		rawNet     bool
		wantOutput bool
	}
)

const (
	// storageKey holds the list, as JSON, in the key-value store: a few PCs need no table of their own.
	storageKey = "computers.list"
	// maxComputers keeps the list and the status checks small.
	maxComputers = 50
	// wakeTimeout bounds the helper container that reaches the home network from the host: a wake-up packet or a
	// network search.
	wakeTimeout = 30 * time.Second
	// probeCacheTTL avoids opening hundreds of TCP probes per second while keeping status changes snappy.
	probeCacheTTL = 750 * time.Millisecond
	// watchInterval probes offline/pending PCs once per second while at least one client watches « Mes PC ».
	watchInterval = 1 * time.Second
	// helperBinary is the Nestor binary inside its own image.
	helperBinary = "/app/arcane"
	// helperCacheTTL avoids inspecting Nestor's own container on every wake-up click.
	helperCacheTTL = 60 * time.Second
	// maxConcurrentHelpers limits simultaneous host-network helper containers.
	maxConcurrentHelpers = 2
	// helperMemoryBytes caps helper container memory.
	helperMemoryBytes = 64 << 20
	// helperPidsLimit caps helper container processes.
	helperPidsLimit int64 = 64
	// helperUser runs unprivileged helpers as non-root UID/GID 65532.
	helperUser = "65532:65532"
)

var errNotFound = common.Classify(common.ErrNotFound, errors.New("computer not found"))

func NewComputerService(kvService *kv.KVService, docker *dockerInternal.DockerClientService) *ComputerService {
	return &ComputerService{
		kv:          kvService,
		docker:      docker,
		probeCache:  map[string]probeCacheEntry{},
		subscribers: map[chan []types.ComputerState]struct{}{},
		watchWake:   make(chan struct{}, 1),
		helperSem:   make(chan struct{}, maxConcurrentHelpers),
	}
}

func (s *ComputerService) load(ctx context.Context) ([]types.Computer, error) {
	raw, found, err := s.kv.Get(ctx, storageKey)
	if err != nil {
		return nil, fmt.Errorf("read computers: %w", err)
	}
	computers := []types.Computer{}
	if !found || strings.TrimSpace(raw) == "" {
		return computers, nil
	}
	if decodeErr := json.Unmarshal([]byte(raw), &computers); decodeErr != nil {
		return nil, fmt.Errorf("read computers: %w", decodeErr)
	}
	return computers, nil
}

func (s *ComputerService) save(ctx context.Context, computers []types.Computer) error {
	raw, err := json.Marshal(computers)
	if err != nil {
		return fmt.Errorf("save computers: %w", err)
	}
	if setErr := s.kv.Set(ctx, storageKey, string(raw)); setErr != nil {
		return fmt.Errorf("save computers: %w", setErr)
	}
	return nil
}

// List returns every PC, each with whether it answers on the network right now.
func (s *ComputerService) List(ctx context.Context) ([]types.ComputerState, error) {
	return s.list(ctx, true)
}

func (s *ComputerService) list(ctx context.Context, useCache bool) ([]types.ComputerState, error) {
	computers, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	agents, err := s.agentStates(ctx)
	if err != nil {
		return nil, err
	}
	states := make([]types.ComputerState, len(computers))
	var wg sync.WaitGroup
	for i, c := range computers {
		states[i] = types.ComputerState{Computer: c, Agent: agents[c.ID]}
		// An active app poll proves the PC is on, unless a power order was sent or its connection dropped unexpectedly.
		if agent := agents[c.ID]; agent != nil && agent.Connected && !s.needsProbe(c.ID) {
			on := true
			states[i].Online = &on
			continue
		}
		if c.Address == "" {
			continue
		}
		wg.Go(func() {
			on := s.probeOnline(ctx, c.Address, useCache)
			states[i].Online = &on
		})
	}
	wg.Wait()
	return states, nil
}

func (s *ComputerService) probeOnline(ctx context.Context, address string, useCache bool) bool {
	if useCache {
		now := time.Now()
		s.probeMu.Lock()
		if s.probeCache == nil {
			s.probeCache = map[string]probeCacheEntry{}
		}
		if entry, ok := s.probeCache[address]; ok && now.Sub(entry.checkedAt) < probeCacheTTL {
			s.probeMu.Unlock()
			return entry.online
		}
		s.probeMu.Unlock()
	}

	on := online(ctx, address)
	s.probeMu.Lock()
	if s.probeCache == nil {
		s.probeCache = map[string]probeCacheEntry{}
	}
	s.probeCache[address] = probeCacheEntry{checkedAt: time.Now(), online: on}
	s.probeMu.Unlock()
	return on
}

func (s *ComputerService) clearProbeCache(address string) {
	if address == "" {
		return
	}
	s.probeMu.Lock()
	delete(s.probeCache, address)
	s.probeMu.Unlock()
}

func (s *ComputerService) clearAllProbeCache() {
	s.probeMu.Lock()
	clear(s.probeCache)
	s.probeMu.Unlock()
}

// Subscribe streams live computer states to one client. The background probe loop only runs while at least one client
// is subscribed, so idle servers spend zero CPU and send zero probes.
func (s *ComputerService) Subscribe(parentCtx context.Context) (<-chan []types.ComputerState, func()) {
	ch := make(chan []types.ComputerState, 1)

	s.watchMu.Lock()
	if s.subscribers == nil {
		s.subscribers = map[chan []types.ComputerState]struct{}{}
	}
	if s.watchWake == nil {
		s.watchWake = make(chan struct{}, 1)
	}
	s.subscribers[ch] = struct{}{}
	if len(s.lastSnapshot) > 0 {
		sendLatest(ch, slices.Clone(s.lastSnapshot))
	}
	startWatcher := s.watchCancel == nil
	if startWatcher {
		watchCtx, cancel := context.WithCancel(context.WithoutCancel(parentCtx))
		s.watchCancel = cancel
		go s.runWatch(watchCtx)
	}
	s.watchMu.Unlock()

	if !startWatcher {
		s.notifyChange()
	}

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			s.watchMu.Lock()
			delete(s.subscribers, ch)
			if len(s.subscribers) == 0 && s.watchCancel != nil {
				cancel := s.watchCancel
				s.watchCancel = nil
				s.lastSnapshot = nil
				s.lastSig = ""
				s.watchMu.Unlock()
				cancel()
				return
			}
			s.watchMu.Unlock()
		})
	}
	return ch, unsubscribe
}

func (s *ComputerService) notifyChange() {
	s.watchMu.Lock()
	wake := s.watchWake
	active := s.watchCancel != nil
	s.watchMu.Unlock()
	if !active || wake == nil {
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (s *ComputerService) runWatch(ctx context.Context) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()

	check := func() {
		if ctx.Err() != nil {
			return
		}
		states, err := s.list(ctx, false)
		if err != nil || ctx.Err() != nil {
			return
		}
		sig := stateSignature(states)
		s.watchMu.Lock()
		if ctx.Err() != nil || len(s.subscribers) == 0 {
			s.watchMu.Unlock()
			return
		}
		if s.lastSnapshot != nil && sig == s.lastSig {
			s.watchMu.Unlock()
			return
		}
		s.lastSig = sig
		s.lastSnapshot = slices.Clone(states)
		for sub := range s.subscribers {
			sendLatest(sub, slices.Clone(states))
		}
		s.watchMu.Unlock()
	}

	check()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		case <-s.watchWake:
			check()
		}
	}
}

func sendLatest(ch chan []types.ComputerState, snapshot []types.ComputerState) {
	for {
		select {
		case ch <- snapshot:
			return
		default:
			select {
			case <-ch:
			default:
				return
			}
		}
	}
}

// stateSignature ignores volatile SeenAt timestamps so normal long-poll rotations do not emit redundant SSE frames.
func stateSignature(states []types.ComputerState) string {
	var b strings.Builder
	for _, st := range states {
		b.WriteString(st.ID)
		b.WriteByte('|')
		b.WriteString(st.Name)
		b.WriteByte('|')
		b.WriteString(st.MAC)
		b.WriteByte('|')
		b.WriteString(st.Address)
		b.WriteByte('|')
		switch {
		case st.Online == nil:
			b.WriteByte('?')
		case *st.Online:
			b.WriteByte('1')
		default:
			b.WriteByte('0')
		}
		b.WriteByte('|')
		if st.Agent != nil {
			b.WriteString(strconv.FormatBool(st.Agent.Connected))
			b.WriteByte('|')
			b.WriteString(st.Agent.OS)
			b.WriteByte('|')
			b.WriteString(st.Agent.Version)
			b.WriteByte('|')
			b.WriteString(strconv.FormatBool(st.Agent.Restart))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (s *ComputerService) Create(ctx context.Context, input types.ComputerInput) (types.Computer, error) {
	computer, err := normalize(input)
	if err != nil {
		return types.Computer{}, err
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	computers, err := s.load(ctx)
	if err != nil {
		return types.Computer{}, err
	}
	if len(computers) >= maxComputers {
		return types.Computer{}, common.Classify(common.ErrValidation, fmt.Errorf("at most %d computers", maxComputers))
	}
	if sameMAC(computers, computer.MAC, "") {
		return types.Computer{}, common.Classify(common.ErrConflict, errors.New("a computer with this MAC address already exists"))
	}
	computer.ID = strings.ToLower(rand.Text())
	if saveErr := s.save(ctx, append(computers, computer)); saveErr != nil {
		return types.Computer{}, saveErr
	}
	s.notifyChange()
	return computer, nil
}

func (s *ComputerService) Update(ctx context.Context, id string, input types.ComputerInput) (types.Computer, error) {
	computer, err := normalize(input)
	if err != nil {
		return types.Computer{}, err
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	computers, err := s.load(ctx)
	if err != nil {
		return types.Computer{}, err
	}
	index := slices.IndexFunc(computers, func(c types.Computer) bool { return c.ID == id })
	if index < 0 {
		return types.Computer{}, errNotFound
	}
	if sameMAC(computers, computer.MAC, id) {
		return types.Computer{}, common.Classify(common.ErrConflict, errors.New("a computer with this MAC address already exists"))
	}
	computer.ID = id
	computers[index] = computer
	if saveErr := s.save(ctx, computers); saveErr != nil {
		return types.Computer{}, saveErr
	}
	s.notifyChange()
	return computer, nil
}

func (s *ComputerService) Delete(ctx context.Context, id string) error {
	s.writes.Lock()
	defer s.writes.Unlock()
	computers, err := s.load(ctx)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(computers), func(c types.Computer) bool { return c.ID == id })
	if len(kept) == len(computers) {
		return errNotFound
	}
	if unlinkErr := s.unlinkLocked(ctx, id); unlinkErr != nil {
		return unlinkErr
	}
	if saveErr := s.save(ctx, kept); saveErr != nil {
		return saveErr
	}
	s.notifyChange()
	return nil
}

// Wake sends the Wake-on-LAN packet for one PC. Inside a container on a Docker network, a broadcast stays on that
// network, so a short-lived copy of Nestor's own image sends it from the host network instead.
func (s *ComputerService) Wake(ctx context.Context, id string) error {
	computers, err := s.load(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(computers, func(c types.Computer) bool { return c.ID == id })
	if index < 0 {
		return errNotFound
	}
	computer := computers[index]
	mac, err := wol.ParseMAC(computer.MAC)
	if err != nil {
		return common.Classify(common.ErrValidation, err)
	}
	targets := wol.Broadcasts(computer.Address)
	// Also pass the PC's private IPv4 directly in case the router/switch has a cached ARP entry for directed WoL.
	if ip := computer.Address; ip != "" && localAddress(ip) != "" {
		targets = append(targets, ip)
	}
	s.clearProbeCache(computer.Address)
	s.notifyChange()
	image, err := s.helperImage(ctx)
	if err != nil {
		return err
	}
	if image == "" {
		return wol.Send(mac, targets)
	}
	_, err = s.runOnHost(ctx, image, append([]string{helperBinary, "wol", wol.Format(mac)}, targets...), helperOptions{
		rawNet:     true,
		wantOutput: false,
	})
	return err
}

// Scan lists the devices of the home network, to pick a PC from them; those already in the list are marked.
func (s *ComputerService) Scan(ctx context.Context) ([]types.NetworkDevice, error) {
	image, err := s.helperImage(ctx)
	if err != nil {
		return nil, err
	}
	var found []lanscan.Device
	if image == "" {
		if found, err = lanscan.Scan(ctx); err != nil {
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("search the network: %w", err))
		}
	} else {
		output, runErr := s.runOnHost(ctx, image, []string{helperBinary, "lan-scan"}, helperOptions{
			rawNet:     false,
			wantOutput: true,
		})
		if runErr != nil {
			return nil, runErr
		}
		if err = json.Unmarshal([]byte(output), &found); err != nil {
			return nil, fmt.Errorf("read the network search: %w", err)
		}
	}
	computers, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]types.NetworkDevice, 0, len(found))
	for _, device := range found {
		devices = append(devices, types.NetworkDevice{
			IP:     device.IP,
			MAC:    device.MAC,
			Name:   device.Name,
			Vendor: device.Vendor,
			Kind:   string(device.Kind),
			Router: device.Router,
			Self:   device.Self,
			Known:  !device.Self && sameMAC(computers, device.MAC, ""),
		})
	}
	return devices, nil
}

// helperImage tells how to reach the home network: directly (""), or from a helper container of this image on the
// host network, when Nestor runs in a container on a Docker network, where broadcasts and neighbours stay unseen.
func (s *ComputerService) helperImage(ctx context.Context) (string, error) {
	if !selfcontainer.RunningInContainer() {
		return "", nil
	}
	s.helperMu.Lock()
	if s.helperCachedSet && time.Since(s.helperCachedAt) < helperCacheTTL {
		cached := s.helperCachedImg
		s.helperMu.Unlock()
		return cached, nil
	}
	s.helperMu.Unlock()

	current, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil {
		return "", fmt.Errorf("find Nestor's own container: %w", err)
	}
	image := current.Image
	if hostConfig := current.HostConfig; hostConfig != nil && hostConfig.NetworkMode.IsHost() {
		image = ""
	}
	s.helperMu.Lock()
	s.helperCachedImg = image
	s.helperCachedAt = time.Now()
	s.helperCachedSet = true
	s.helperMu.Unlock()
	return image, nil
}

// runOnHost runs a Nestor command in a short-lived container of Nestor's image on the host network, and returns
// what it wrote. Cleanup runs asynchronously on success so Wake returns immediately once the packet is sent.
func (s *ComputerService) runOnHost(ctx context.Context, image string, command []string, opts helperOptions) (string, error) {
	releaseSem := func() {}
	if s.helperSem != nil {
		select {
		case s.helperSem <- struct{}{}:
			releaseSem = func() { <-s.helperSem }
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	user := helperUser
	var capAdd []string
	if opts.rawNet {
		// NET_RAW enables Layer-2 EtherType 0x0842 Wake-on-LAN and SO_BINDTODEVICE inside the ephemeral helper.
		user = "0:0"
		capAdd = []string{"NET_RAW"}
	}
	pidsLimit := helperPidsLimit
	created, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerCreateResult, error) {
		return dockerClient.ContainerCreate(ctx, mobyClient.ContainerCreateOptions{
			Config: &mobyContainer.Config{
				Image:      image,
				User:       user,
				Entrypoint: []string{},
				Cmd:        command,
				Labels:     map[string]string{selfcontainer.InternalResourceLabel: "true"},
			},
			// It only needs the host's network: read-only rootfs, minimal caps, tight memory/PID caps.
			HostConfig: &mobyContainer.HostConfig{
				NetworkMode:    "host",
				ReadonlyRootfs: true,
				SecurityOpt:    []string{"no-new-privileges:true"},
				CapDrop:        []string{"ALL"},
				CapAdd:         capAdd,
				Resources: mobyContainer.Resources{
					Memory:    helperMemoryBytes,
					PidsLimit: &pidsLimit,
				},
			},
		})
	})
	if err != nil {
		releaseSem()
		return "", fmt.Errorf("create network helper: %w", err)
	}
	cleanup := func(baseCtx context.Context) {
		defer releaseSem()
		cleanupCtx := context.WithoutCancel(baseCtx)
		if _, removeErr := s.docker.Call(cleanupCtx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerRemoveResult, error) {
			return dockerClient.ContainerRemove(ctx, created.ID, mobyClient.ContainerRemoveOptions{Force: true})
		}); removeErr != nil && !errdefs.IsNotFound(removeErr) {
			slog.WarnContext(cleanupCtx, "failed to remove network helper", "containerId", created.ID, "error", removeErr)
		}
	}
	if _, startErr := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerStartResult, error) {
		return dockerClient.ContainerStart(ctx, created.ID, mobyClient.ContainerStartOptions{})
	}); startErr != nil {
		cleanup(ctx)
		return "", fmt.Errorf("start network helper: %w", startErr)
	}
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		cleanup(ctx)
		return "", fmt.Errorf("connect to Docker: %w", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, wakeTimeout)
	defer cancel()
	wait := dockerClient.ContainerWait(waitCtx, created.ID, mobyClient.ContainerWaitOptions{Condition: mobyContainer.WaitConditionNotRunning})
	select {
	case result := <-wait.Result:
		if result.Error != nil && result.Error.Message != "" {
			cleanup(ctx)
			return "", fmt.Errorf("network helper: %s", result.Error.Message)
		}
		if result.StatusCode != 0 {
			_, stderr := helperOutput(waitCtx, dockerClient, created.ID)
			cleanup(ctx)
			return "", fmt.Errorf("network helper exited with code %d: %s", result.StatusCode, strings.TrimSpace(stderr))
		}
		if !opts.wantOutput {
			go cleanup(ctx)
			return "", nil
		}
		stdout, _ := helperOutput(waitCtx, dockerClient, created.ID)
		cleanup(ctx)
		return stdout, nil
	case waitErr := <-wait.Error:
		cleanup(ctx)
		return "", fmt.Errorf("wait for network helper: %w", waitErr)
	}
}

// helperOutput reads what the helper wrote, split into its standard output and its errors.
func helperOutput(ctx context.Context, dockerClient *mobyClient.Client, id string) (string, string) {
	logs, err := dockerClient.ContainerLogs(ctx, id, mobyClient.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return "", err.Error()
	}
	defer func() { _ = logs.Close() }()
	var stdout, stderr strings.Builder
	if _, copyErr := mobyStdCopy.StdCopy(&stdout, &stderr, logs); copyErr != nil {
		return stdout.String(), copyErr.Error()
	}
	return stdout.String(), stderr.String()
}
