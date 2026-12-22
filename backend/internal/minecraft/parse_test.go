package minecraft

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParsePlayers(t *testing.T) {
	online, maxPlayers, names, ok := parsePlayers("There are 2 of a max of 20 players online: Alex, Steve\n")
	require.True(t, ok)
	require.Equal(t, 2, online)
	require.Equal(t, 20, maxPlayers)
	require.Equal(t, []string{"Alex", "Steve"}, names)

	online, maxPlayers, names, ok = parsePlayers("There are 0 of a max of 10 players online: ")
	require.True(t, ok)
	require.Zero(t, online)
	require.Equal(t, 10, maxPlayers)
	require.Empty(t, names)

	_, _, names, ok = parsePlayers("§6There are §c1§6 of a max §c8§6 players online:§r Alex")
	require.True(t, ok)
	require.Equal(t, []string{"Alex"}, names)

	_, _, _, ok = parsePlayers("Failed to connect to RCON")
	require.False(t, ok)
}

func TestParseWhitelist(t *testing.T) {
	require.Equal(t, []string{"Alex", "Steve"}, parseWhitelist("There are 2 whitelisted player(s): Alex, Steve"))
	require.Equal(t, []string{"Alex"}, parseWhitelist("There is 1 whitelisted player: Alex"))
	require.Empty(t, parseWhitelist("There are no whitelisted players"))
}

func TestParseOperators(t *testing.T) {
	require.Equal(t, []string{"Alex"}, parseOperators(`[{"uuid":"x","name":"Alex","level":4,"bypassesPlayerLimit":false}]`))
	require.Empty(t, parseOperators(""))
	require.Empty(t, parseOperators("not json"))
}

func TestValidPlayerName(t *testing.T) {
	require.True(t, validPlayerName("Steve_01"))
	require.False(t, validPlayerName("a"))
	require.False(t, validPlayerName("Steve; stop"))
	require.False(t, validPlayerName("a_name_far_too_long"))
}

func TestCommandError(t *testing.T) {
	require.NoError(t, commandError("Added Alex to the whitelist\n"))
	require.NoError(t, commandError("Player is already whitelisted"))
	require.NoError(t, commandError("Nothing changed. The player already is an operator"))
	require.ErrorIs(t, commandError("That player does not exist\n"), errUnknownPlayer)
	require.Error(t, commandError("Unknown or incomplete command, see below for error"))
}
