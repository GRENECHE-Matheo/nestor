package installer

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/docker/compose/v5/pkg/api"
	mobyStdCopy "github.com/moby/moby/api/pkg/stdcopy"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

const (
	// answerTime is how long an app has to show its first page, and answerPause the time between two tries.
	answerTime  = 2 * time.Minute
	answerPause = 2 * time.Second
	// lastLines is how much of its log an app that does not start shows.
	lastLines = 60
)

// deploy starts an app; a port the server turns out to use is moved, and the app started again.
func (s *InstallerService) deploy(ctx context.Context, actor types.Actor, created *project.Project, f *filler, app *filledApp) (*filledApp, error) {
	for try := 1; ; try++ {
		err := s.projects.DeployProject(ctx, created.ID, actor, &types.ProjectDeployOptions{PullPolicy: "missing"})
		if err == nil {
			return app, nil
		}
		port := dockerInternal.TakenPort(err)
		if port == 0 || try >= deployTries || f.fixed[port] || !f.repick(port) {
			return app, err
		}
		slog.InfoContext(ctx, "app port taken on the server, moving it", "project", created.Name, "port", port)
		app = f.output()
		if _, err = s.projects.UpdateProject(ctx, created.ID, nil, &app.compose, &app.env, nil, actor); err != nil {
			return app, err
		}
	}
}

// steady waits for an app that was just started to keep running. One that keeps stopping leaves its last words in the job.
func (s *InstallerService) steady(ctx context.Context, installing *job, app *project.Project) error {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return err
	}
	unsteady, err := dockerInternal.WaitSteady(ctx, cli, composeName(app))
	if err != nil || unsteady == "" {
		return err
	}
	words, wordsErr := lastWords(ctx, cli, composeName(app), unsteady)
	if wordsErr != nil {
		slog.WarnContext(ctx, "could not read the log of an app that does not start", "project", app.Name, "service", unsteady, "error", wordsErr)
	}
	s.update(installing, func() { installing.tail = &tail{} })
	_, _ = installing.tail.Write(words)
	return fmt.Errorf("%s keeps stopping right after it starts", unsteady)
}

// answers waits for the page of an app. Its address is of use only once something answers there.
func (s *InstallerService) answers(ctx context.Context, address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		return false
	}
	for deadline := time.Now().Add(answerTime); time.Now().Before(deadline); {
		if s.remote.Answers(ctx, port) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(answerPause):
		}
	}
	return false
}

func composeName(app *project.Project) string {
	return cmp.Or(kit.FromPtr(app.ComposeProjectName), projects.NormalizeProjectName(app.Name))
}

// lastWords returns the end of the log of a service.
func lastWords(ctx context.Context, cli *mobyClient.Client, composeName, service string) ([]byte, error) {
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
		All: true, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+composeName, api.ServiceLabel+"="+service),
	})
	if err != nil || len(listed.Items) == 0 {
		return nil, err
	}
	id := listed.Items[0].ID
	inspected, err := cli.ContainerInspect(ctx, id, mobyClient.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	logs, err := cli.ContainerLogs(ctx, id, mobyClient.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Tail: strconv.Itoa(lastLines)})
	if err != nil {
		return nil, err
	}
	defer func() { _ = logs.Close() }()
	var words bytes.Buffer
	limited := io.LimitReader(logs, 1<<20)
	if kit.FromPtr(inspected.Container.Config).Tty {
		_, err = io.Copy(&words, limited)
	} else {
		_, err = mobyStdCopy.StdCopy(&words, &words, limited)
	}
	if words.Len() > 0 {
		words.WriteByte('\n')
	}
	return words.Bytes(), err
}
