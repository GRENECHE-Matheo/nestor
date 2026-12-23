package mcserver

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsImage(t *testing.T) {
	require.True(t, IsImage("itzg/minecraft-server"))
	require.True(t, IsImage("itzg/minecraft-server:java21"))
	require.True(t, IsImage("docker.io/itzg/minecraft-server:latest"))
	require.True(t, IsImage("ghcr.io/itzg/minecraft-server@sha256:abc"))
	require.False(t, IsImage("itzg/minecraft-bedrock-server"))
	require.False(t, IsImage("evil/itzg/minecraft-server-copy"))
	require.False(t, IsImage("nginx:latest"))
}
