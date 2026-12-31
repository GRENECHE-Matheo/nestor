package docker

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTakenPortReadsDockerErrors(t *testing.T) {
	for message, port := range map[string]int{
		"Bind for 0.0.0.0:8080 failed: port is already allocated": 8080,
		"listen tcp4 0.0.0.0:53: bind: address already in use":    53,
		"ports are not available: exposing port TCP 0.0.0.0:8113 -> 0.0.0.0:0: listen tcp 0.0.0.0:8113: bind: Only one usage of each socket address": 8113,
		"image not found": 0,
	} {
		require.Equal(t, port, TakenPort(errors.New(message)), message)
	}
}
