package projects

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

func TestWaitReady_AcceptsOnlyHelpersThatFinishedWell(t *testing.T) {
	const (
		running   = `{"State":{"Status":"running"},"Config":{},"HostConfig":{}}`
		starting  = `{"State":{"Status":"running","Health":{"Status":"starting"}},"Config":{"Healthcheck":{"Test":["CMD","true"]}},"HostConfig":{}}`
		unhealthy = `{"State":{"Status":"running","Health":{"Status":"unhealthy"}},"Config":{"Healthcheck":{"Test":["CMD","true"]}},"HostConfig":{}}`
		finished  = `{"State":{"Status":"exited"},"Config":{},"HostConfig":{"RestartPolicy":{"Name":"no"}}}`
		failed    = `{"State":{"Status":"exited","ExitCode":3},"Config":{},"HostConfig":{"RestartPolicy":{"Name":"no"}}}`
		stopped   = `{"State":{"Status":"exited"},"Config":{},"HostConfig":{"RestartPolicy":{"Name":"unless-stopped"}}}`
		server    = `{"State":{"Status":"exited"},"Config":{},"HostConfig":{"PortBindings":{"80/tcp":[{"HostPort":"8080"}]}}}`
	)
	tests := []struct {
		name       string
		containers map[string]string
		wantErr    string
	}{
		{name: "helper finished", containers: map[string]string{"web": running, "setup": finished}},
		{name: "helper failed", containers: map[string]string{"web": running, "setup": failed}, wantErr: "setup exited (3)"},
		{name: "other service still checked", containers: map[string]string{"web": unhealthy, "setup": finished}, wantErr: "web is unhealthy"},
		{name: "timeout still applies", containers: map[string]string{"web": starting, "setup": finished}, wantErr: "application not healthy after"},
		{name: "service that should restart", containers: map[string]string{"web": running, "setup": stopped}, wantErr: "setup exited (0)"},
		{name: "service with a port", containers: map[string]string{"db": running, "web": server}, wantErr: "web exited (0)"},
		{name: "nothing runs", containers: map[string]string{"setup": finished}, wantErr: "nothing else runs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := &composeTypes.Project{Name: "demo", Services: composeTypes.Services{}}
			var listed []mobyContainer.Summary
			for name := range tt.containers {
				project.Services[name] = composeTypes.ServiceConfig{Name: name}
				listed = append(listed, mobyContainer.Summary{
					ID: name, Names: []string{"/" + name}, Labels: map[string]string{api.ProjectLabel: "demo", api.ServiceLabel: name},
				})
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/containers/json") {
					_ = json.MarshalWrite(w, listed)
					return
				}
				parts := strings.Split(r.URL.Path, "/")
				_, _ = io.WriteString(w, tt.containers[parts[len(parts)-2]])
			}))
			t.Cleanup(server.Close)
			cli, err := mobyClient.New(mobyClient.WithHost(server.URL), mobyClient.WithAPIVersion("1.41"), mobyClient.WithHTTPClient(server.Client()))
			require.NoError(t, err)
			t.Cleanup(func() { _ = cli.Close() })

			err = waitReady(t.Context(), cli, project, 1200*time.Millisecond, io.Discard)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
