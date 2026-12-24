// Package remote lets the user's own devices reach Nestor and its apps away from home (« Accéder de partout »), through
// their private network. It is off until someone turns it on, and nothing is ever opened on the Internet.
package remote

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/pkg/tailnet"
	"getarcane.dev/types/v3"
)

type (
	// choices is what the user decided, kept in the key-value store.
	choices struct {
		Enabled bool `json:"enabled"`
		// AppsHidden keeps the apps at home: only Nestor answers on the private address.
		AppsHidden bool `json:"appsHidden,omitzero"`
	}

	RemoteService struct {
		life   context.Context //nolint:containedctx // The device outlives the request that turns it on.
		kv     *kv.KVService
		server *serverApps
		web    *http.Server
		node   *tailnet.Node
		// work is held while the choices change, and while the device starts or leaves the network.
		work    *semaphore.Weighted
		problem string
		// mu protects life, web, node and problem.
		mu sync.Mutex
	}
)

const (
	storageKey = "remote.access"
	// stateDir keeps the identity of the device on the private network.
	stateDir = "data/remote-access"
	// goodbyeFile says that the sign-in in stateDir is over. What is left there gives the server the same address back.
	goodbyeFile = "signed-out"
	// deviceName is the name of the server on the private network, and the first word of its address.
	deviceName = "nestor"

	stateOff    = "off"
	stateFailed = "failed"
	// answerDelay leaves the time to answer someone who turns the access off through the private address itself.
	answerDelay  = time.Second
	closeTimeout = 4 * time.Second
	// logoutTimeout bounds the goodbye to the network, for a server without Internet.
	logoutTimeout = 10 * time.Second
)

var errOff = common.Classify(common.ErrConflict, errors.New("the access from anywhere is off"))

func NewRemoteService(kvService *kv.KVService, docker *dockerInternal.DockerClientService) *RemoteService {
	return &RemoteService{kv: kvService, server: &serverApps{docker: docker}, work: semaphore.NewWeighted(1)}
}

// Start takes the access up again if the user turned it on. Web is the server of the home address: the private one
// answers like it.
func (s *RemoteService) Start(ctx context.Context, web *http.Server) error {
	s.mu.Lock()
	s.life, s.web = ctx, web
	s.mu.Unlock()
	if err := s.work.Acquire(ctx, 1); err != nil {
		return err
	}
	defer s.work.Release(1)
	chosen, err := s.choices(ctx)
	if err != nil {
		return err
	}
	s.server.hidden.Store(chosen.AppsHidden)
	if chosen.Enabled {
		return s.join()
	}
	if _, statErr := os.Stat(filepath.Join(stateDir, goodbyeFile)); statErr != nil {
		return os.RemoveAll(stateDir)
	}
	return nil
}

func (s *RemoteService) Stop(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	if err := s.work.Acquire(waitCtx, 1); err != nil {
		return fmt.Errorf("wait for the private network: %w", err)
	}
	defer s.work.Release(1)
	node := s.take()
	if node == nil {
		return nil
	}
	return closeNode(waitCtx, node)
}

func (s *RemoteService) Status(ctx context.Context) (types.RemoteAccess, error) {
	chosen, err := s.choices(ctx)
	if err != nil {
		return types.RemoteAccess{}, err
	}
	s.mu.Lock()
	node, problem := s.node, s.problem
	s.mu.Unlock()

	access := types.RemoteAccess{State: stateOff, Devices: []types.RemoteDevice{}, Apps: !chosen.AppsHidden}
	if !chosen.Enabled {
		return access, nil
	}
	if node == nil {
		access.State, access.Problem = string(tailnet.StateStarting), problem
		if problem != "" {
			access.State = stateFailed
		}
		return access, nil
	}
	status, err := node.Status(ctx)
	if err != nil {
		return types.RemoteAccess{}, err
	}
	access.State, access.ActionURL, access.Account, access.Problem = string(status.State), status.ActionURL, status.Account, status.Problem
	access.Linked = status.Linked
	if status.Host != "" {
		access.Address = "https://" + status.Host
	}
	if !status.Expires.IsZero() {
		access.ExpiresAt = &status.Expires
	}
	for _, device := range status.Devices {
		access.Devices = append(access.Devices, deviceDto(device))
	}
	access.AppsBlocked = status.State == tailnet.StateReady && access.Apps && s.server.blocked(ctx)
	return access, nil
}

// Connect turns the access on.
func (s *RemoteService) Connect(ctx context.Context) (types.RemoteAccess, error) {
	if err := s.work.Acquire(ctx, 1); err != nil {
		return types.RemoteAccess{}, err
	}
	defer s.work.Release(1)
	chosen, err := s.choices(ctx)
	if err != nil {
		return types.RemoteAccess{}, err
	}
	chosen.Enabled = true
	if saveErr := s.keep(ctx, chosen); saveErr != nil {
		return types.RemoteAccess{}, saveErr
	}
	if joinErr := s.join(); joinErr != nil {
		return types.RemoteAccess{}, joinErr
	}
	return s.Status(ctx)
}

// Update chooses whether the apps answer on the private address too.
func (s *RemoteService) Update(ctx context.Context, input types.RemoteAccessInput) (types.RemoteAccess, error) {
	if err := s.work.Acquire(ctx, 1); err != nil {
		return types.RemoteAccess{}, err
	}
	defer s.work.Release(1)
	chosen, err := s.choices(ctx)
	if err != nil {
		return types.RemoteAccess{}, err
	}
	chosen.AppsHidden = !input.Apps
	if saveErr := s.keep(ctx, chosen); saveErr != nil {
		return types.RemoteAccess{}, saveErr
	}
	s.server.hidden.Store(chosen.AppsHidden)
	s.mu.Lock()
	node := s.node
	s.mu.Unlock()
	if chosen.AppsHidden && node != nil {
		node.CloseApps()
	}
	return s.Status(ctx)
}

// Renew asks for a new sign-in link before the current sign-in expires.
func (s *RemoteService) Renew(ctx context.Context) (types.RemoteAccess, error) {
	s.mu.Lock()
	node := s.node
	s.mu.Unlock()
	if node == nil {
		return types.RemoteAccess{}, errOff
	}
	if err := node.Renew(ctx); err != nil {
		return types.RemoteAccess{}, fmt.Errorf("ask for a new sign-in: %w", err)
	}
	return s.Status(ctx)
}

// Disconnect turns the access off and forgets the sign-in.
func (s *RemoteService) Disconnect(ctx context.Context) (types.RemoteAccess, error) {
	if err := s.work.Acquire(ctx, 1); err != nil {
		return types.RemoteAccess{}, err
	}
	chosen, err := s.choices(ctx)
	if err == nil {
		chosen.Enabled = false
		err = s.keep(ctx, chosen)
	}
	if err != nil {
		s.work.Release(1)
		return types.RemoteAccess{}, err
	}
	node := s.take()
	go func() {
		defer s.work.Release(1)
		s.forget(context.WithoutCancel(ctx), node)
	}()
	return s.Status(ctx)
}

// forget leaves the network for good, even when the network does not answer.
func (s *RemoteService) forget(ctx context.Context, node *tailnet.Node) {
	if node == nil {
		return
	}
	time.Sleep(answerDelay)
	logoutCtx, cancel := context.WithTimeout(ctx, logoutTimeout)
	defer cancel()
	logoutErr := node.Logout(logoutCtx)
	if err := closeNode(ctx, node); err != nil {
		slog.WarnContext(ctx, "Failed to close the private network", "error", err)
	}
	if logoutErr == nil {
		logoutErr = os.WriteFile(filepath.Join(stateDir, goodbyeFile), nil, 0o600)
	}
	if logoutErr == nil {
		return
	}
	slog.WarnContext(ctx, "The private network did not hear that this server leaves it", "error", logoutErr)
	if err := os.RemoveAll(stateDir); err != nil {
		slog.ErrorContext(ctx, "Failed to forget the sign-in to the private network", "error", err)
	}
}

// join starts the device, unless it already runs. The caller holds work.
func (s *RemoteService) join() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.node != nil {
		return nil
	}
	if err := os.Remove(filepath.Join(stateDir, goodbyeFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	node, err := tailnet.Start(s.life, tailnet.Options{
		Dir:      stateDir,
		Hostname: deviceName,
		Web:      privateServer(s.web),
		DialApp:  s.server.dial,
	})
	if err != nil {
		s.problem = err.Error()
		return err
	}
	s.node, s.problem = node, ""
	return nil
}

func (s *RemoteService) take() *tailnet.Node {
	s.mu.Lock()
	defer s.mu.Unlock()
	node := s.node
	s.node, s.problem = nil, ""
	return node
}

func (s *RemoteService) choices(ctx context.Context) (choices, error) {
	raw, found, err := s.kv.Get(ctx, storageKey)
	if err != nil || !found {
		return choices{}, err
	}
	var chosen choices
	if err = json.Unmarshal([]byte(raw), &chosen); err != nil {
		return choices{}, fmt.Errorf("read the choices for the access from anywhere: %w", err)
	}
	return chosen, nil
}

func (s *RemoteService) keep(ctx context.Context, chosen choices) error {
	raw, err := json.Marshal(chosen)
	if err != nil {
		return err
	}
	return s.kv.Set(ctx, storageKey, string(raw))
}
