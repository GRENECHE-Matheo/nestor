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

	"kit.getarcane.app/semver"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/wol"
	"getarcane.dev/types/v3"
)

// The Nestor desktop app installed on a PC links it to « Mes PC » with a one-time code, then keeps a key of its own.
// It checks in from the PC (an outgoing connection: nothing is opened on the PC or the home router) and receives only
// three orders, turn off, restart or sleep, never a command of its own.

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
		codes        map[string]time.Time // hash of the code → expiry
		seen         map[string]time.Time // computer → last check-in
		lastOrder    map[string]time.Time // computer → last delivered power order
		orders       map[string]pendingOrder
		wake         map[string]chan struct{}
		activePolls  map[string]int         // computer → open long-poll requests
		dropped      map[string]bool        // computer → last long-poll disconnected unexpectedly
		failuresByIP map[string][]time.Time // client key → recent failed link attempts
		failuresAll  []time.Time            // global circuit breaker
		mu           sync.Mutex
	}

	linkClientIPKey struct{}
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
	// maxFailedLinks bounds wrong codes per minute per caller; global cap prevents distributed floods without
	// allowing one IP to lock out legitimate users on the home network.
	maxFailedLinks       = 20
	maxGlobalFailedLinks = 100
	// pollWait is how long a check-in waits for an order before answering "nothing".
	pollWait = 25 * time.Second
	// connectedWindow is how recent a check-in must be for the app to count as connected.
	connectedWindow = 75 * time.Second
	// orderTTL keeps an order from reaching a PC much later than asked.
	orderTTL = 2 * time.Minute
	// restartSince is the first version of the app that knows the restart order.
	restartSince = "0.4.22"
)

var (
	errBadLinkCode  = common.Classify(common.ErrUnauthorized, errors.New("this code is wrong or expired: make a new one in « Mes PC »"))
	errTooManyCodes = common.Classify(common.ErrConflict, errors.New("too many wrong codes: wait a minute"))
	errBadAgentKey  = common.Classify(common.ErrUnauthorized, errors.New("this PC is no longer linked"))
	errNoAgent      = common.Classify(common.ErrConflict, errors.New("the Nestor app is not installed and linked on this PC"))
	errAgentOffline = common.Classify(common.ErrConflict, errors.New("the Nestor app of this PC is not connected: the PC is probably off"))
	errUnknownOrder = common.Classify(common.ErrValidation, errors.New("unknown order"))
	errAppTooOld    = common.Classify(common.ErrConflict, errors.New("the Nestor app of this PC is too old to restart it: it updates by itself, try again later"))
	validOrders     = []string{"shutdown", "restart", "sleep"}
)

func (a *agentState) init() {
	if a.codes == nil {
		a.codes = map[string]time.Time{}
		a.seen = map[string]time.Time{}
		a.lastOrder = map[string]time.Time{}
		a.orders = map[string]pendingOrder{}
		a.wake = map[string]chan struct{}{}
		a.activePolls = map[string]int{}
		a.dropped = map[string]bool{}
		a.failuresByIP = map[string][]time.Time{}
	}
}

// WithLinkClientIP attaches the caller IP to ctx so wrong link codes are throttled per source IP.
func WithLinkClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, linkClientIPKey{}, strings.TrimSpace(ip))
}

func linkClientIP(ctx context.Context) string {
	if ip, ok := ctx.Value(linkClientIPKey{}).(string); ok && ip != "" {
		return ip
	}
	return "default"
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

// useLinkCode checks a code and spends it; wrong codes are counted per client IP (plus a higher global cap).
func (s *ComputerService) useLinkCode(ctx context.Context, code string) error {
	now := time.Now()
	clientKey := linkClientIP(ctx)
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	prune := func(at time.Time) bool { return now.Sub(at) > time.Minute }
	s.agents.failuresAll = slices.DeleteFunc(s.agents.failuresAll, prune)
	for k, list := range s.agents.failuresByIP {
		filtered := slices.DeleteFunc(list, prune)
		if len(filtered) == 0 {
			delete(s.agents.failuresByIP, k)
		} else {
			s.agents.failuresByIP[k] = filtered
		}
	}
	if len(s.agents.failuresByIP[clientKey]) >= maxFailedLinks || len(s.agents.failuresAll) >= maxGlobalFailedLinks {
		return errTooManyCodes
	}
	hash := hashSecret(strings.ToUpper(strings.TrimSpace(code)))
	expiry, found := s.agents.codes[hash]
	if !found || now.After(expiry) {
		s.agents.failuresByIP[clientKey] = append(s.agents.failuresByIP[clientKey], now)
		s.agents.failuresAll = append(s.agents.failuresAll, now)
		return errBadLinkCode
	}
	delete(s.agents.codes, hash)
	return nil
}

// LinkAgent links the Nestor app of a PC with a one-time code: the PC joins « Mes PC » (or the PC with the same MAC
// address is used) and the app gets its key, given this once.
func (s *ComputerService) LinkAgent(ctx context.Context, input types.ComputerAgentLinkInput) (types.ComputerAgentLink, error) {
	if err := s.useLinkCode(ctx, input.Code); err != nil {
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
	s.notifyChange()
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
	wasOffline := s.enterPoll(id)
	dropped := false
	defer func() {
		if s.leavePoll(id, dropped) {
			s.clearAllProbeCache()
			s.notifyChange()
		}
	}()
	if updateErr := s.recordReport(ctx, id, agent, report); updateErr != nil {
		return types.ComputerOrder{}, updateErr
	}
	if wasOffline {
		s.clearAllProbeCache()
		s.notifyChange()
	}

	timer := time.NewTimer(pollWait)
	defer timer.Stop()
	for {
		order, wake := s.takeOrder(id)
		if order != "" {
			s.clearAllProbeCache()
			s.notifyChange()
			return types.ComputerOrder{Order: order}, nil
		}
		select {
		case <-wake:
		case <-timer.C:
			return types.ComputerOrder{}, nil
		case <-ctx.Done():
			dropped = true
			return types.ComputerOrder{}, nil
		}
	}
}

// recordReport keeps the PC's address, physical MAC (self-healing previously linked virtual adapters) and app version
// up to date, writing only what changed.
func (s *ComputerService) recordReport(ctx context.Context, id string, agent agentLink, report types.ComputerAgentReport) error {
	address := localAddress(report.Address)
	var reportedMAC string
	if rawMAC := strings.TrimSpace(report.MAC); rawMAC != "" {
		if parsed, parseErr := wol.ParseMAC(rawMAC); parseErr == nil && !wol.IsVirtualMAC(parsed) && parsed[0]&1 == 0 {
			reportedMAC = wol.Format(parsed)
		}
	}
	if address != "" || reportedMAC != "" {
		s.writes.Lock()
		computers, err := s.load(ctx)
		if err == nil {
			if index := slices.IndexFunc(computers, func(c types.Computer) bool { return c.ID == id }); index >= 0 {
				changed := false
				if address != "" && computers[index].Address != address {
					computers[index].Address = address
					changed = true
				}
				if reportedMAC != "" && !strings.EqualFold(computers[index].MAC, reportedMAC) && !sameMAC(computers, reportedMAC, id) {
					// Trust the linked PC's own physical Ethernet MAC so stale Wi-Fi or unknown virtual MACs heal automatically.
					computers[index].MAC = reportedMAC
					changed = true
				}
				if changed {
					err = s.save(ctx, computers)
				}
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
	delete(s.agents.lastOrder, id)
	delete(s.agents.dropped, id)
}

func (s *ComputerService) enterPoll(id string) bool {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	prevSeen := s.agents.seen[id]
	wasOffline := prevSeen.IsZero() || time.Since(prevSeen) > connectedWindow || s.agents.dropped[id] || !s.agents.lastOrder[id].IsZero()
	s.agents.seen[id] = time.Now()
	delete(s.agents.lastOrder, id)
	delete(s.agents.dropped, id)
	s.agents.activePolls[id]++
	return wasOffline
}

func (s *ComputerService) leavePoll(id string, dropped bool) bool {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	if s.agents.activePolls[id] > 0 {
		s.agents.activePolls[id]--
	}
	if dropped && s.agents.activePolls[id] == 0 {
		// The long-poll TCP connection broke unexpectedly (shutdown, sleep, quit or network loss): probe right away.
		s.agents.dropped[id] = true
		return true
	}
	return false
}

// takeOrder returns the order waiting for a PC, if fresh, and a channel closed when a new one arrives.
func (s *ComputerService) takeOrder(id string) (string, <-chan struct{}) {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	s.agents.init()
	if pending, ok := s.agents.orders[id]; ok {
		delete(s.agents.orders, id)
		if time.Since(pending.at) < orderTTL {
			s.agents.lastOrder[id] = time.Now()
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

// Order asks the app of a PC to turn it off, restart it or put it to sleep.
func (s *ComputerService) Order(ctx context.Context, id, order string) error {
	if !slices.Contains(validOrders, order) {
		return errUnknownOrder
	}
	agents, err := s.loadAgents(ctx)
	if err != nil {
		return err
	}
	agent, linked := agents[id]
	if !linked {
		computers, loadErr := s.load(ctx)
		if loadErr != nil {
			return loadErr
		}
		if !slices.ContainsFunc(computers, func(c types.Computer) bool { return c.ID == id }) {
			return errNotFound
		}
		return errNoAgent
	}
	if order == "restart" && !canRestart(agent.Version) {
		return errAppTooOld
	}
	s.agents.mu.Lock()
	s.agents.init()
	if time.Since(s.agents.seen[id]) > connectedWindow {
		s.agents.mu.Unlock()
		return errAgentOffline
	}
	s.agents.orders[id] = pendingOrder{order: order, at: time.Now()}
	if wake, ok := s.agents.wake[id]; ok {
		close(wake)
		delete(s.agents.wake, id)
	}
	s.agents.mu.Unlock()
	s.clearAllProbeCache()
	s.notifyChange()
	return nil
}

// Unlink forgets the app of a PC: its key stops working.
func (s *ComputerService) Unlink(ctx context.Context, id string) error {
	s.writes.Lock()
	err := s.unlinkLocked(ctx, id)
	s.writes.Unlock()
	if err == nil {
		s.notifyChange()
	}
	return err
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
	delete(s.agents.lastOrder, id)
	delete(s.agents.orders, id)
	delete(s.agents.dropped, id)
	s.agents.mu.Unlock()
	return s.saveAgents(ctx, agents)
}

func (s *ComputerService) needsProbe(id string) bool {
	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()
	if s.agents.dropped[id] {
		return true
	}
	at, ok := s.agents.lastOrder[id]
	return ok && time.Since(at) < connectedWindow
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
		state := &types.ComputerAgent{OS: agent.OS, Version: agent.Version, Restart: canRestart(agent.Version)}
		if seen, ok := s.agents.seen[id]; ok {
			at := seen.UTC()
			state.SeenAt = &at
			state.Connected = time.Since(seen) <= connectedWindow
		}
		states[id] = state
	}
	return states, nil
}

// canRestart tells whether an app of this version knows the restart order: older ones ignore it.
func canRestart(version string) bool {
	return semver.Compare(version, restartSince) >= 0
}
