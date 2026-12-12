package projects

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/docker/cli/cli/command"
	clitypes "github.com/docker/cli/cli/config/types"
	"github.com/docker/cli/cli/flags"
	mobyRegistry "github.com/moby/moby/api/types/registry"
	mobyClient "github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

func composePingHost(t *testing.T) string {
	t.Helper()
	var pings, unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_ping" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			unexpected.Add(1)
			http.Error(w, "unexpected Docker fixture request", http.StatusNotFound)
			return
		}
		pings.Add(1)
		w.Header().Set("API-Version", "1.41")
		w.Header().Set("OSType", "linux")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(func() {
		server.Close()
		require.Positive(t, pings.Load(), "Docker initialization must use the local fixture")
		require.Zero(t, unexpected.Load())
	})
	return "tcp://" + server.Listener.Addr().String()
}

func TestWrapDockerCLIWithInspectCompatibility(t *testing.T) {
	host := composePingHost(t)
	t.Setenv("DOCKER_HOST", host)
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_CONFIG", t.TempDir())

	apiClient, err := mobyClient.New(mobyClient.WithHost(host))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = apiClient.Close()
	})

	baseCLI, err := command.NewDockerCli(command.WithAPIClient(apiClient))
	require.NoError(t, err)
	require.NoError(t, baseCLI.Initialize(flags.NewClientOptions()))

	wrapped := wrapDockerCLIWithInspectCompatibility(baseCLI)
	require.NotNil(t, wrapped)
	require.NotSame(t, baseCLI, wrapped)
	require.NotEqual(t, reflect.TypeFor[*mobyClient.Client](), reflect.TypeOf(wrapped.Client()))
}

func TestPlainComposeClientCachedPerDockerHost(t *testing.T) {
	firstHost := composePingHost(t)
	secondHost := composePingHost(t)
	t.Setenv("DOCKER_HOST", firstHost)
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Cleanup(func() {
		if cached := plainComposeClientCache.Swap(nil); cached != nil {
			require.NoError(t, cached.client.Close())
		}
	})

	first, err := plainComposeClient(firstHost)
	require.NoError(t, err)

	again, err := plainComposeClient(firstHost)
	require.NoError(t, err)
	require.Same(t, first, again)

	other, err := plainComposeClient(secondHost)
	require.NoError(t, err)
	require.NotSame(t, first, other)

	// No configured host: the environment-resolved client is shared too.
	defaultHost, err := plainComposeClient("")
	require.NoError(t, err)
	defaultAgain, err := plainComposeClient("")
	require.NoError(t, err)
	require.Same(t, defaultHost, defaultAgain)
}

func TestBuildComposeAuthConfigs(t *testing.T) {
	authConfigs := buildComposeAuthConfigs(map[string]mobyRegistry.AuthConfig{
		"docker.io": {
			Username:      "docker-user",
			Password:      "docker-token",
			ServerAddress: "https://index.docker.io/v1/",
		},
		"registry.gitlab.com": {
			Username:      "gitlab-user",
			Password:      "gitlab-token",
			ServerAddress: "registry.gitlab.com",
		},
	})

	require.Equal(t, map[string]clitypes.AuthConfig{
		"https://index.docker.io/v1/": {
			Username:      "docker-user",
			Password:      "docker-token",
			ServerAddress: "https://index.docker.io/v1/",
		},
		"registry.gitlab.com": {
			Username:      "gitlab-user",
			Password:      "gitlab-token",
			ServerAddress: "registry.gitlab.com",
		},
	}, authConfigs)
}
