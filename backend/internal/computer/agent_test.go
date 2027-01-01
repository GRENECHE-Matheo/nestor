package computer

import (
	"testing"
	"time"

	"github.com/libtnb/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/pkg/linkcode"
	"getarcane.dev/types/v3"
)

func agentTestService(t *testing.T) *ComputerService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&kv.KVEntry{}))
	return NewComputerService(kv.NewKVService(&database.DB{DB: db}), nil)
}

func linkInput(code string) types.ComputerAgentLinkInput {
	return types.ComputerAgentLinkInput{Code: code, Name: "PC-SALON", MAC: "00:1a:2b:3c:4d:50", Address: "192.168.1.50", OS: "windows", Version: "0.4.0"}
}

func TestLinkAgentWithOneTimeCode(t *testing.T) {
	s := agentTestService(t)
	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	require.Len(t, code.Code, linkcode.Length)

	link, err := s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)
	require.NotEmpty(t, link.Key)

	computers, err := s.load(t.Context())
	require.NoError(t, err)
	require.Len(t, computers, 1)
	require.Equal(t, "00:1A:2B:3C:4D:50", computers[0].MAC)
	require.Equal(t, link.ComputerID, computers[0].ID)

	// The code works once.
	_, err = s.LinkAgent(t.Context(), linkInput(code.Code))
	require.ErrorIs(t, err, errBadLinkCode)

	// The key is not stored, only its hash.
	agents, err := s.loadAgents(t.Context())
	require.NoError(t, err)
	require.NotContains(t, agents[link.ComputerID].KeyHash, link.Key)
}

func TestLinkAgentReusesThePCWithTheSameMAC(t *testing.T) {
	s := agentTestService(t)
	added, err := s.Create(t.Context(), types.ComputerInput{Name: "Mon PC", MAC: "00-1A-2B-3C-4D-50"})
	require.NoError(t, err)
	code, err := s.CreateLinkCode()
	require.NoError(t, err)

	link, err := s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)
	require.Equal(t, added.ID, link.ComputerID)

	computers, err := s.load(t.Context())
	require.NoError(t, err)
	require.Len(t, computers, 1)
	require.Equal(t, "Mon PC", computers[0].Name, "the name chosen by hand stays")
	require.Equal(t, "192.168.1.50", computers[0].Address)
}

func TestWrongCodesAreLimited(t *testing.T) {
	s := agentTestService(t)
	for range linkcode.MaxFailures {
		_, err := s.LinkAgent(t.Context(), linkInput("WRONGCODE"))
		require.ErrorIs(t, err, errBadLinkCode)
	}
	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	_, err = s.LinkAgent(t.Context(), linkInput(code.Code))
	require.ErrorIs(t, err, errTooManyCodes)
}

func TestOrderReachesThePollingApp(t *testing.T) {
	s := agentTestService(t)
	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	link, err := s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)

	_, err = s.Poll(t.Context(), "not-the-key", types.ComputerAgentReport{})
	require.ErrorIs(t, err, errBadAgentKey)

	got := make(chan types.ComputerOrder, 1)
	go func() {
		order, pollErr := s.Poll(t.Context(), link.Key, types.ComputerAgentReport{Address: "192.168.1.51", Version: "0.4.1"})
		if pollErr == nil {
			got <- order
		}
	}()
	require.Eventually(t, func() bool {
		s.agents.mu.Lock()
		defer s.agents.mu.Unlock()
		_, waiting := s.agents.wake[link.ComputerID]
		return waiting
	}, 2*time.Second, 10*time.Millisecond)

	require.ErrorIs(t, s.Order(t.Context(), link.ComputerID, "reboot"), errUnknownOrder)
	require.NoError(t, s.Order(t.Context(), link.ComputerID, "shutdown"))
	select {
	case order := <-got:
		require.Equal(t, "shutdown", order.Order)
	case <-time.After(2 * time.Second):
		t.Fatal("the order did not reach the app")
	}

	computers, err := s.load(t.Context())
	require.NoError(t, err)
	require.Equal(t, "192.168.1.51", computers[0].Address, "the app keeps the address up to date")
	states, err := s.agentStates(t.Context())
	require.NoError(t, err)
	require.Contains(t, states, link.ComputerID)
	require.True(t, states[link.ComputerID].Connected)
	require.Equal(t, "0.4.1", states[link.ComputerID].Version)
}

func TestOrderNeedsAConnectedApp(t *testing.T) {
	s := agentTestService(t)
	added, err := s.Create(t.Context(), types.ComputerInput{Name: "Sans appli", MAC: "00:1A:2B:3C:4D:51"})
	require.NoError(t, err)
	require.ErrorIs(t, s.Order(t.Context(), added.ID, "shutdown"), errNoAgent)
	require.ErrorIs(t, s.Order(t.Context(), "missing", "shutdown"), errNotFound)

	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	link, err := s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)
	s.agents.mu.Lock()
	s.agents.seen[link.ComputerID] = time.Now().Add(-2 * connectedWindow)
	s.agents.mu.Unlock()
	require.ErrorIs(t, s.Order(t.Context(), link.ComputerID, "sleep"), errAgentOffline)
}

func TestUnlinkRevokesTheKey(t *testing.T) {
	s := agentTestService(t)
	code, err := s.CreateLinkCode()
	require.NoError(t, err)
	link, err := s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)

	require.NoError(t, s.Unlink(t.Context(), link.ComputerID))
	_, err = s.Poll(t.Context(), link.Key, types.ComputerAgentReport{})
	require.ErrorIs(t, err, errBadAgentKey)

	// Removing a PC unlinks its app too.
	code, err = s.CreateLinkCode()
	require.NoError(t, err)
	link, err = s.LinkAgent(t.Context(), linkInput(code.Code))
	require.NoError(t, err)
	require.NoError(t, s.Delete(t.Context(), link.ComputerID))
	agents, err := s.loadAgents(t.Context())
	require.NoError(t, err)
	require.Empty(t, agents)
}

func TestLocalAddress(t *testing.T) {
	require.Equal(t, "192.168.1.50", localAddress(" 192.168.1.50 "))
	require.Empty(t, localAddress("8.8.8.8"))
	require.Empty(t, localAddress("nas.local"))
	require.Empty(t, localAddress(""))
}
