package computer

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/libtnb/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/types/v3"
)

func TestPollDropTriggersDirectProbeAndImmediateOffline(t *testing.T) {
	savedPorts := probePorts
	probePorts = []string{"445"}
	defer func() { probePorts = savedPorts }()

	s := agentTestService(t)
	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	link, err := s.LinkAgent(t.Context(), types.ComputerAgentLinkInput{
		Code:    code.Code,
		Name:    "PC-TEST",
		MAC:     "00:1a:2b:3c:4d:60",
		Address: "192.168.254.254",
		OS:      "windows",
		Version: "0.4.24",
	})
	require.NoError(t, err)
	// Override with RFC 5737 documentation address so TCP probing deterministically never gets a reply.
	computers, err := s.load(t.Context())
	require.NoError(t, err)
	computers[0].Address = "192.0.2.10"
	require.NoError(t, s.save(t.Context(), computers))

	pollCtx, cancelPoll := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.Poll(pollCtx, link.Key, types.ComputerAgentReport{Version: "0.4.24"})
	}()

	require.Eventually(t, func() bool {
		s.agents.mu.Lock()
		defer s.agents.mu.Unlock()
		return s.agents.activePolls[link.ComputerID] == 1
	}, 2*time.Second, 10*time.Millisecond)

	// While the long-poll connection is open, Nestor trusts it immediately without TCP probing.
	states, err := s.List(t.Context())
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.NotNil(t, states[0].Online)
	require.True(t, *states[0].Online)

	// Unexpected disconnect (Windows shutdown/sleep/quit) triggers direct probe instead of waiting 75s.
	cancelPoll()
	<-done

	start := time.Now()
	states, err = s.List(t.Context())
	require.NoError(t, err)
	elapsed := time.Since(start)
	require.NotNil(t, states[0].Online)
	require.False(t, *states[0].Online)
	require.Less(t, elapsed, 700*time.Millisecond, "offline probe should stay fast")
}

func TestLeavePollNormalTimeoutDoesNotMarkDropped(t *testing.T) {
	s := agentTestService(t)
	id := "pc-timeout"
	s.enterPoll(id)
	changed := s.leavePoll(id, false)
	require.False(t, changed)
	require.False(t, s.needsProbe(id))
}

func TestSubscribeStreamsUpdatesAndIgnoresSeenAtJitter(t *testing.T) {
	// Keep one SQLite connection so the watcher goroutine shares the in-memory database cleanly.
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&kv.KVEntry{}))
	s := NewComputerService(kv.NewKVService(&database.DB{DB: db}), nil)

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no local TCP:", err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	savedPorts := probePorts
	probePorts = []string{port}
	defer func() { probePorts = savedPorts }()

	updates, unsubscribe := s.Subscribe(t.Context())
	defer unsubscribe()

	select {
	case initial := <-updates:
		require.Empty(t, initial)
	case <-time.After(2 * time.Second):
		t.Fatal("expected initial snapshot")
	}

	created, err := s.Create(t.Context(), types.ComputerInput{Name: "PC Live", MAC: "00:1A:2B:3C:4D:70", Address: "192.168.254.1"})
	require.NoError(t, err)
	require.NoError(t, s.save(t.Context(), []types.Computer{{ID: created.ID, Name: created.Name, MAC: created.MAC, Address: "127.0.0.1"}}))
	s.clearAllProbeCache()
	s.notifyChange()

	require.Eventually(t, func() bool {
		select {
		case snap := <-updates:
			if len(snap) == 1 && snap[0].Name == "PC Live" && snap[0].Online != nil && *snap[0].Online {
				return true
			}
		default:
		}
		return false
	}, 3*time.Second, 20*time.Millisecond, "expected live snapshot showing PC Live online")

	now := time.Now()
	a := []types.ComputerState{{
		Computer: types.Computer{ID: "1", Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "192.168.1.10"},
		Agent:    &types.ComputerAgent{Connected: true, SeenAt: &now, OS: "windows", Version: "0.4.25", Restart: true},
	}}
	later := now.Add(25 * time.Second)
	b := []types.ComputerState{{
		Computer: types.Computer{ID: "1", Name: "PC", MAC: "AA:BB:CC:DD:EE:FF", Address: "192.168.1.10"},
		Agent:    &types.ComputerAgent{Connected: true, SeenAt: &later, OS: "windows", Version: "0.4.25", Restart: true},
	}}
	require.Equal(t, stateSignature(a), stateSignature(b))

	unsubscribe()
	s.watchMu.Lock()
	require.Nil(t, s.watchCancel)
	require.Empty(t, s.subscribers)
	s.watchMu.Unlock()
}
