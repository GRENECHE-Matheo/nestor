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
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/arcane/v3/pkg/wol"
	"getarcane.dev/types/v3"
)

type ComputerService struct {
	kv     *kv.KVService
	docker *dockerInternal.DockerClientService
	// writes keeps two changes from overwriting each other's list.
	writes sync.Mutex
}

const (
	// storageKey holds the list, as JSON, in the key-value store: a few PCs need no table of their own.
	storageKey = "computers.list"
	// maxComputers keeps the list and the status checks small.
	maxComputers = 50
	// wakeTimeout bounds the helper container that sends the packet from the host network.
	wakeTimeout = 30 * time.Second
	// helperBinary is the Nestor binary inside its own image.
	helperBinary = "/app/arcane"
)

var errNotFound = common.Classify(common.ErrNotFound, errors.New("computer not found"))

func NewComputerService(kvService *kv.KVService, docker *dockerInternal.DockerClientService) *ComputerService {
	return &ComputerService{kv: kvService, docker: docker}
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
	computers, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	states := make([]types.ComputerState, len(computers))
	var wg sync.WaitGroup
	for i, c := range computers {
		states[i] = types.ComputerState{Computer: c}
		if c.Address == "" {
			continue
		}
		wg.Go(func() {
			on := online(ctx, c.Address)
			states[i].Online = &on
		})
	}
	wg.Wait()
	return states, nil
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
	return s.save(ctx, kept)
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
	if !selfcontainer.RunningInContainer() {
		return wol.Send(mac, targets)
	}
	current, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil {
		return fmt.Errorf("find Nestor's own container: %w", err)
	}
	if hostConfig := current.HostConfig; hostConfig != nil && hostConfig.NetworkMode.IsHost() {
		return wol.Send(mac, targets)
	}
	return s.wakeFromHost(ctx, current.Image, append([]string{helperBinary, "wol", wol.Format(mac)}, targets...))
}

func (s *ComputerService) wakeFromHost(ctx context.Context, image string, command []string) error {
	created, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerCreateResult, error) {
		return dockerClient.ContainerCreate(ctx, mobyClient.ContainerCreateOptions{
			Config: &mobyContainer.Config{
				Image:      image,
				Entrypoint: []string{},
				Cmd:        command,
				Labels:     map[string]string{selfcontainer.InternalResourceLabel: "true"},
			},
			// The packet only needs the host's network: no capability, no privilege, nothing mounted.
			HostConfig: &mobyContainer.HostConfig{
				NetworkMode: "host",
				SecurityOpt: []string{"no-new-privileges:true"},
				CapDrop:     []string{"ALL"},
			},
		})
	})
	if err != nil {
		return fmt.Errorf("create wake-up helper: %w", err)
	}
	defer func() {
		cleanupCtx := context.WithoutCancel(ctx)
		if _, removeErr := s.docker.Call(cleanupCtx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerRemoveResult, error) {
			return dockerClient.ContainerRemove(ctx, created.ID, mobyClient.ContainerRemoveOptions{Force: true})
		}); removeErr != nil && !errdefs.IsNotFound(removeErr) {
			slog.WarnContext(cleanupCtx, "failed to remove wake-up helper", "containerId", created.ID, "error", removeErr)
		}
	}()
	if _, startErr := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, dockerClient *mobyClient.Client) (mobyClient.ContainerStartResult, error) {
		return dockerClient.ContainerStart(ctx, created.ID, mobyClient.ContainerStartOptions{})
	}); startErr != nil {
		return fmt.Errorf("start wake-up helper: %w", startErr)
	}
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return fmt.Errorf("connect to Docker: %w", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, wakeTimeout)
	defer cancel()
	wait := dockerClient.ContainerWait(waitCtx, created.ID, mobyClient.ContainerWaitOptions{Condition: mobyContainer.WaitConditionNotRunning})
	select {
	case result := <-wait.Result:
		if result.Error != nil && result.Error.Message != "" {
			return fmt.Errorf("wake-up helper: %s", result.Error.Message)
		}
		if result.StatusCode != 0 {
			return fmt.Errorf("wake-up helper exited with code %d", result.StatusCode)
		}
		return nil
	case waitErr := <-wait.Error:
		return fmt.Errorf("wait for wake-up helper: %w", waitErr)
	}
}
