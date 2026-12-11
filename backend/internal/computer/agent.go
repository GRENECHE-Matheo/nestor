package computer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/types/v3"
)

// The Nestor desktop app installed on a PC links it to « Mes PC » with a one-time code, then keeps a key of its own.
// It checks in from the PC (an outgoing connection: nothing is opened on the PC or the home router) and receives only
// two orders, turn off or sleep, never a command of its own.

type (
	agentLink struct {
		LinkedAt time.Time `json:"linkedAt"`
		KeyHash  string    `json:"keyHash"`
		OS       string    `json:"os,omitempty"`
		Version  string    `json:"version,omitempty"`
	}

	pendingOrder struct {
		at    time.Time
		order string
	}

	// agentState is what lives in memory only: codes, check-ins and orders not delivered yet.
	agentState struct {
		codes    map[string]time.Time // hash of the code → expiry
		seen     map[string]time.Time // computer → last check-in
		orders   map[string]pendingOrder
		wake     map[string]chan struct{}
		failures []time.Time
		mu       sync.Mutex
	}
)

const (
	// agentsKey holds the linked apps, as JSON, in the key-value store: the hash of their key, never the key.
	agentsKey = "computers.agents"
	// linkCodeTTL is how long a one-time code works.
	linkCodeTTL  = 10 * time.Minute
	maxLinkCodes = 5
	// linkCodeAlphabet leaves out letters and digits easy to mix up.
	linkCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	linkCodeLength   = 8
	// maxFailedLinks bounds wrong codes per minute, for every PC together.
	maxFailedLinks = 20
	// pollWait is how long a check-in waits for an order before answering "nothing".
	pollWait = 25 * time.Second
	// connectedWindow is how recent a check-in must be for the app to count as connected.
	connectedWindow = 75 * time.Second
	// orderTTL keeps an order from reaching a PC much later than asked.
	orderTTL = 2 * time.Minute
)

var (
	errBadLinkCode  = common.Classify(common.ErrUnauthorized, errors.New("this code is wrong or expired: make a new one in « Mes PC »"))
	errTooManyCodes = common.Classify(common.ErrConflict, errors.New("too many wrong codes: wait a minute"))
	errBadAgentKey  = common.Classify(common.ErrUnauthorized, errors.New("this PC is no longer linked"))
	errNoAgent      = common.Classify(common.ErrConflict, errors.New("the Nestor app is not installed and linked on this PC"))
	errAgentOffline = common.Classify(common.ErrConflict, errors.New("the Nestor app of this PC is not connected: the PC is probably off"))
	errUnknownOrder = common.Classify(common.ErrValidation, errors.New("unknown order"))
	validOrders     = []string{"shutdown", "sleep"}
)

func (a *agentState) init() {
	if a.codes == nil {
		a.codes = map[string]time.Time{}
		a.seen = map[string]time.Time{}
		a.orders = map[string]pendingOrder{}
		a.wake = map[string]chan struct{}{}
	}
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (s *ComputerService) loadAgents(ctx context.Context) (map[string]agentLink, error) {
	raw, found, err := s.kv.Get(ctx, agentsKey)
	if err != nil {
		return nil, fmt.Errorf("read linked apps: %w", err)
	}
	agents := map[string]agentLink{}
	if !found || strings.TrimSpace(raw) == "" {
		return agents, nil
	}
	if decodeErr := json.Unmarshal([]byte(raw), &agents); decodeErr != nil {
		return nil, fmt.Errorf("read linked apps: %w", decodeErr)
	}
	return agents, nil
}

func (s *ComputerService) saveAgents(ctx context.Context, agents map[string]agentLink) error {
	raw, err := json.Marshal(agents)
	if err != nil {
		return fmt.Errorf("save linked apps: %w", err)
	}
	if setErr := s.kv.Set(ctx, agentsKey, string(raw)); setErr != nil {
		return fmt.Errorf("save linked apps: %w", setErr)
	}
	return nil
}

// CreateLinkCode makes a one-time code that links the Nestor app of a PC.
func (s *ComputerService) CreateLinkCode() (types.ComputerLinkCode, error) {
	code := make([]byte, linkCodeLength)
	random := make([]byte, linkCodeLength)
	if _, err := rand.Read(random); err != nil {
		return types.ComputerLinkCode{}, fmt.Errorf("make a code: %w", err)
	}
	for i, b := range random {
		code[i] = linkCodeAlphabet[int(b)%len(linkCodeAlphabet)]
	}
	now := time.Now()
	expiresAt := now.Add(linkCodeTTL)

	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	for hash, expiry := range s.agents.codes {
		if now.After(expiry) {
			delete(s.agents.codes, hash)
		}
	}
	for len(s.agents.codes) >= maxLinkCodes {
		oldest, oldestExpiry := "", time.Time{}
		for hash, expiry := range s.agents.codes {
			if oldest == "" || expiry.Before(oldestExpiry) {
				oldest, oldestExpiry = hash, expiry
			}
		}
		delete(s.agents.codes, oldest)
	}
	s.agents.codes[hashSecret(string(code))] = expiresAt
	return types.ComputerLinkCode{Code: string(code), ExpiresAt: expiresAt}, nil
}

// useLinkCode checks a code and spends it; wrong codes are counted, to stop guessing.
func (s *ComputerService) useLinkCode(code string) error {
	now := time.Now()
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	s.agents.failures = slices.DeleteFunc(s.agents.failures, func(at time.Time) bool { return now.Sub(at) > time.Minute })
	if len(s.agents.failures) >= maxFailedLinks {
		return errTooManyCodes
	}
	hash := hashSecret(strings.ToUpper(strings.TrimSpace(code)))
	expiry, found := s.agents.codes[hash]
	if !found || now.After(expiry) {
		s.agents.failures = append(s.agents.failures, now)
		return errBadLinkCode
	}
	delete(s.agents.codes, hash)
	return nil
}

// LinkAgent links the Nestor app of a PC with a one-time code: the PC joins « Mes PC » (or the PC with the same MAC
// address is used) and the app gets its key, given this once.
func (s *ComputerService) LinkAgent(ctx context.Context, input types.ComputerAgentLinkInput) (types.ComputerAgentLink, error) {
	if err := s.useLinkCode(input.Code); err != nil {
		return types.ComputerAgentLink{}, err
	}
	computer, err := normalize(types.ComputerInput{Name: input.Name, MAC: input.MAC, Address: localAddress(input.Address)})
	if err != nil {
		return types.ComputerAgentLink{}, err
	}
	secret := make([]byte, 32)
	if _, randErr := rand.Read(secret); randErr != nil {
		return types.ComputerAgentLink{}, fmt.Errorf("make a key: %w", randErr)
	}
	key := base64.RawURLEncoding.EncodeToString(secret)

	s.writes.Lock()
	defer s.writes.Unlock()
	computers, err := s.load(ctx)
	if err != nil {
		return types.ComputerAgentLink{}, err
	}
	index := slices.IndexFunc(computers, func(c types.Computer) bool { return strings.EqualFold(c.MAC, computer.MAC) })
	switch {
	case index < 0:
		if len(computers) >= maxComputers {
			return types.ComputerAgentLink{}, common.Classify(common.ErrValidation, fmt.Errorf("at most %d computers", maxComputers))
		}
		computer.ID = strings.ToLower(rand.Text())
		computers = append(computers, computer)
	case computer.Address != "":
		// The PC was added by hand: it keeps its name, and learns its current address.
		computers[index].Address = computer.Address
		computer = computers[index]
	default:
		computer = computers[index]
	}
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return types.ComputerAgentLink{}, err
	}
	agents[computer.ID] = agentLink{KeyHash: hashSecret(key), LinkedAt: time.Now().UTC(), OS: input.OS, Version: input.Version}
	if saveErr := s.save(ctx, computers); saveErr != nil {
		return types.ComputerAgentLink{}, saveErr
	}
	if saveErr := s.saveAgents(ctx, agents); saveErr != nil {
		return types.ComputerAgentLink{}, saveErr
	}
	s.markSeen(computer.ID)
	return types.ComputerAgentLink{ComputerID: computer.ID, Key: key}, nil
}

// agentFor finds the PC whose app holds this key.
func (s *ComputerService) agentFor(ctx context.Context, key string) (string, agentLink, error) {
	if strings.TrimSpace(key) == "" {
		return "", agentLink{}, errBadAgentKey
	}
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return "", agentLink{}, err
	}
	hash := hashSecret(key)
	for id, agent := range agents {
		if subtle.ConstantTimeCompare([]byte(agent.KeyHash), []byte(hash)) == 1 {
			return id, agent, nil
		}
	}
	return "", agentLink{}, errBadAgentKey
}

// Poll is the app's check-in: it reports the PC's address, then waits a little for an order.
func (s *ComputerService) Poll(ctx context.Context, key string, report types.ComputerAgentReport) (types.ComputerOrder, error) {
	id, agent, err := s.agentFor(ctx, key)
	if err != nil {
		return types.ComputerOrder{}, err
	}
	s.markSeen(id)
	if updateErr := s.recordReport(ctx, id, agent, report); updateErr != nil {
		return types.ComputerOrder{}, updateErr
	}

	timer := time.NewTimer(pollWait)
	defer timer.Stop()
	for {
		order, wake := s.takeOrder(id)
		if order != "" {
			return types.ComputerOrder{Order: order}, nil
		}
		select {
		case <-wake:
		case <-timer.C:
			return types.ComputerOrder{}, nil
		case <-ctx.Done():
			return types.ComputerOrder{}, nil
		}
	}
}

// recordReport keeps the PC's address and the app's version up to date, writing only what changed.
func (s *ComputerService) recordReport(ctx context.Context, id string, agent agentLink, report types.ComputerAgentReport) error {
	if address := localAddress(report.Address); address != "" {
		s.writes.Lock()
		computers, err := s.load(ctx)
		if err == nil {
			if index := slices.IndexFunc(computers, func(c types.Computer) bool { return c.ID == id }); index >= 0 && computers[index].Address != address {
				computers[index].Address = address
				err = s.save(ctx, computers)
			}
		}
		s.writes.Unlock()
		if err != nil {
			return err
		}
	}
	if report.Version != "" && (report.Version != agent.Version || report.OS != agent.OS) {
		s.writes.Lock()
		defer s.writes.Unlock()
		agents, err := s.loadAgents(ctx)
		if err != nil {
			return err
		}
		if current, ok := agents[id]; ok {
			current.Version, current.OS = report.Version, cmpOr(report.OS, current.OS)
			agents[id] = current
			return s.saveAgents(ctx, agents)
		}
	}
	return nil
}

// localAddress keeps an address only if it is a private IPv4 address: the one the app reports is on the home network.
func localAddress(address string) string {
	ip := net.ParseIP(strings.TrimSpace(address))
	if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
		return ""
	}
	return ip.String()
}

func cmpOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func (s *ComputerService) markSeen(id string) {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	s.agents.seen[id] = time.Now()
}

// takeOrder returns the order waiting for a PC, if fresh, and a channel closed when a new one arrives.
func (s *ComputerService) takeOrder(id string) (string, <-chan struct{}) {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	if pending, ok := s.agents.orders[id]; ok {
		delete(s.agents.orders, id)
		if time.Since(pending.at) < orderTTL {
			return pending.order, nil
		}
	}
	wake, ok := s.agents.wake[id]
	if !ok {
		wake = make(chan struct{})
		s.agents.wake[id] = wake
	}
	return "", wake
}

// Order asks the app of a PC to turn it off or put it to sleep.
func (s *ComputerService) Order(ctx context.Context, id, order string) error {
	if !slices.Contains(validOrders, order) {
		return errUnknownOrder
	}
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return err
	}
	if _, linked := agents[id]; !linked {
		computers, loadErr := s.load(ctx)
		if loadErr != nil {
			return loadErr
		}
		if !slices.ContainsFunc(computers, func(c types.Computer) bool { return c.ID == id }) {
			return errNotFound
		}
		return errNoAgent
	}
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	if time.Since(s.agents.seen[id]) > connectedWindow {
		return errAgentOffline
	}
	s.agents.orders[id] = pendingOrder{order: order, at: time.Now()}
	if wake, ok := s.agents.wake[id]; ok {
		close(wake)
		delete(s.agents.wake, id)
	}
	return nil
}

// Unlink forgets the app of a PC: its key stops working.
func (s *ComputerService) Unlink(ctx context.Context, id string) error {
	s.writes.Lock()
	defer s.writes.Unlock()
	return s.unlinkLocked(ctx, id)
}

func (s *ComputerService) unlinkLocked(ctx context.Context, id string) error {
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return err
	}
	if _, linked := agents[id]; !linked {
		return nil
	}
	delete(agents, id)
	s.agents.mu.Lock()
	s.agents.init()
	delete(s.agents.seen, id)
	delete(s.agents.orders, id)
	s.agents.mu.Unlock()
	return s.saveAgents(ctx, agents)
}

// agentStates tells, for each linked PC, about its app.
func (s *ComputerService) agentStates(ctx context.Context) (map[string]*types.ComputerAgent, error) {
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return nil, err
	}
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	states := make(map[string]*types.ComputerAgent, len(agents))
	for id, agent := range agents {
		state := &types.ComputerAgent{OS: agent.OS, Version: agent.Version}
		if seen, ok := s.agents.seen[id]; ok {
			at := seen.UTC()
			state.SeenAt = &at
			state.Connected = time.Since(seen) <= connectedWindow
		}
		states[id] = state
	}
	return states, nil
}
