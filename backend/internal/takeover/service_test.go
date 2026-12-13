package takeover

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
)

// A compose stack copied a config into its container's own layer: taking the app over must keep it, or the new container
// starts without it. What the app wrote for itself and what is mounted stay out.
func TestTakeOverKeepsWhatTheStackCopiedIn(t *testing.T) {
	const copiedText = "listen ${PORT}\n"
	entries := map[string]struct {
		content string
		mode    fs.FileMode
	}{
		"/app":            {mode: fs.ModeDir | 0o755},
		"/app/site.conf":  {mode: 0o444, content: copiedText},
		"/run/web.pid":    {mode: 0o644, content: "1\n"},
		"/etc/extra.conf": {mode: 0o444, content: "mounted from the server\n"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/containers/web-1/changes"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.MarshalWrite(w, []mobyContainer.FilesystemChange{
				{Path: "/app", Kind: mobyContainer.ChangeAdd},
				{Path: "/app/site.conf", Kind: mobyContainer.ChangeAdd},
				{Path: "/run/web.pid", Kind: mobyContainer.ChangeAdd},
				{Path: "/etc/extra.conf", Kind: mobyContainer.ChangeModify},
			})
		case strings.HasSuffix(r.URL.Path, "/containers/web-1/archive"):
			name := r.URL.Query().Get("path")
			entry, ok := entries[name]
			if !ok {
				http.NotFound(w, r)
				return
			}
			stat, _ := json.Marshal(mobyContainer.PathStat{Name: name, Size: int64(len(entry.content)), Mode: entry.mode})
			w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
			if r.Method == http.MethodHead {
				return
			}
			var archive bytes.Buffer
			writer := tar.NewWriter(&archive)
			_ = writer.WriteHeader(&tar.Header{Name: name, Mode: int64(entry.mode.Perm()), Size: int64(len(entry.content))})
			_, _ = writer.Write([]byte(entry.content))
			_ = writer.Close()
			_, _ = w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	cli, err := mobyClient.New(mobyClient.WithHost(server.URL), mobyClient.WithAPIVersion("1.41"), mobyClient.WithHTTPClient(server.Client()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	service := &TakeoverService{docker: (&dockerInternal.DockerClientService{}).WithClient(cli)}

	web := mobyContainer.InspectResponse{
		ID:     "web-1",
		Name:   "/shop-web-1",
		Config: &mobyContainer.Config{Image: "nginx:1", Labels: map[string]string{projectLabel: "shop", composeLabelPrefix + "service": "web"}},
		Mounts: []mobyContainer.MountPoint{{Type: mobyMount.TypeBind, Source: "/srv/shop/extra.conf", Destination: "/etc/extra.conf"}},
	}
	copied, err := service.stackFiles(t.Context(), web)
	require.NoError(t, err)
	file, notes := buildCompose("shop-nestor", []mobyContainer.InspectResponse{web}, map[string]imageDefaults{}, nil, map[string][]stackFile{web.ID: copied})

	require.Len(t, file.Files, 1, "only the read-only file the stack copied in, outside the container's storage")
	assert.Equal(t, stackFile{Target: "/app/site.conf", Path: "fichiers-de-la-pile/web/app/site.conf", Content: []byte(copiedText), Mode: 0o444}, file.Files[0])
	assert.Equal(t, map[string]composeConfigFile{"web-app-site.conf": {File: "./fichiers-de-la-pile/web/app/site.conf"}}, file.Configs)
	assert.Equal(t, []composeConfigRef{{Source: "web-app-site.conf", Target: "/app/site.conf"}}, file.Services["web"].Configs)
	assert.Contains(t, strings.Join(notes, "\n"), "/app/site.conf came from its stack")
}
