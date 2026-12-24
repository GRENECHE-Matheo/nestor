// Package sharing lets the computers and phones of the home open folders of the server like a disk of their own
// (« Partage de fichiers »). The folders are shared by a small project that Nestor writes and starts, and each person has
// a name and a password there.
package sharing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"golang.org/x/sync/semaphore"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type SharingService struct {
	docker   *dockerInternal.DockerClientService
	projects *project.ProjectService
	settings *settings.SettingsService
	// work is held while the project changes.
	work *semaphore.Weighted
	// problem is why the last change failed.
	problem error
	// mu protects working and problem.
	mu      sync.Mutex
	working bool
}

const (
	stateOff      = "off"
	stateStarting = "starting"
	stateOn       = "on"
	stateStopped  = "stopped"
	stateFailed   = "failed"
	// workTimeout leaves the time to download the server once.
	workTimeout  = 15 * time.Minute
	closeTimeout = 2 * time.Minute
)

var (
	errBusy    = common.Classify(common.ErrConflict, errors.New("the shares are being changed: try again in a moment"))
	errChanged = common.Classify(common.ErrConflict, errors.New("someone else changed the shares: look at them again"))
	errForeign = common.Classify(common.ErrConflict, fmt.Errorf("a project named %s already exists, and Nestor did not make it", composeProject))
	errNothing = common.Classify(common.ErrConflict, errors.New("nothing is shared yet"))
)

func NewSharingService(dockerService *dockerInternal.DockerClientService, projectService *project.ProjectService, settingsService *settings.SettingsService) *SharingService {
	return &SharingService{docker: dockerService, projects: projectService, settings: settingsService, work: semaphore.NewWeighted(1)}
}

// load reads the shares from their project, if it is there.
func (s *SharingService) load(ctx context.Context) (setup, *project.Project, error) {
	held, err := s.projects.GetProjectByComposeName(ctx, composeProject)
	if errors.Is(err, common.ErrNotFound) {
		return setup{}, nil, nil
	}
	if err != nil {
		return setup{}, nil, err
	}
	compose, env, err := projects.ReadProjectFiles(ctx, held.Path, "")
	if err != nil {
		return setup{}, nil, err
	}
	current, err := parse(compose, env)
	if err != nil {
		return setup{}, nil, err
	}
	if current == nil {
		return setup{}, nil, errForeign
	}
	return *current, held, nil
}

func (s *SharingService) Status(ctx context.Context) (types.FileSharing, error) {
	current, held, err := s.load(ctx)
	if err != nil {
		return types.FileSharing{}, err
	}
	status := types.FileSharing{
		State: stateOff, Revision: current.Revision, Port: port,
		Shares: make([]types.FileShare, 0, len(current.Shares)), People: make([]string, 0, len(current.People)),
	}
	for _, someone := range current.People {
		status.People = append(status.People, someone.Name)
	}
	for _, shared := range current.Shares {
		status.Shares = append(status.Shares, types.FileShare{Name: shared.Name, Folder: shared.Folder, Writers: shared.Writers, Readers: shared.Readers})
	}
	if held != nil {
		status.ProjectID = held.ID
	}
	s.mu.Lock()
	working, problem := s.working, s.problem
	s.mu.Unlock()
	if working {
		status.State = stateStarting
		return status, nil
	}
	server, err := s.server(ctx)
	if err != nil {
		return types.FileSharing{}, err
	}
	for _, published := range server.Ports {
		if published.PrivatePort == port && published.PublicPort != 0 {
			status.Port = int(published.PublicPort)
		}
	}
	if problem == nil && server.State != mobyContainer.StateRunning && server.ID != "" {
		problem, err = s.failure(ctx, server.ID)
		if err != nil {
			return types.FileSharing{}, err
		}
	}
	switch {
	case server.State == mobyContainer.StateRunning && server.Labels[revisionLabel] == current.Revision && len(current.Shares) > 0 && problem == nil:
		status.State = stateOn
	// Whatever failed also closes the shares: one that runs all the same could not be closed.
	case server.State == mobyContainer.StateRunning:
		status.State, status.Reason = stateFailed, types.FileSharingStillOpen
	case problem != nil:
		status.State, status.Reason = stateFailed, reason(problem)
	case len(current.Shares) > 0:
		status.State = stateStopped
	}
	if status.State == stateFailed && problem != nil {
		status.Problem = problem.Error()
	}
	return status, nil
}

// failure tells why the server is not running, when nobody stopped it: Docker could not start it again with the machine,
// such as when a disk was not there yet, or it keeps ending.
func (s *SharingService) failure(ctx context.Context, containerID string) (problem, err error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	seen, err := cli.ContainerInspect(ctx, containerID, mobyClient.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("look at the server of the shares: %w", err)
	}
	state := seen.Container.State
	switch {
	case state == nil:
		return nil, nil
	case state.Error != "":
		return errors.New(state.Error), nil
	case state.Restarting:
		return fmt.Errorf("the server of the shares keeps ending (code %d)", state.ExitCode), nil
	}
	return nil, nil
}

func (s *SharingService) server(ctx context.Context) (mobyContainer.Summary, error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return mobyContainer.Summary{}, err
	}
	list, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return mobyContainer.Summary{}, fmt.Errorf("list containers: %w", err)
	}
	for _, c := range list.Items {
		if docker.ComposeProjectLabel(c.Labels) == composeProject && docker.ComposeServiceLabel(c.Labels) == composeService {
			return c, nil
		}
	}
	return mobyContainer.Summary{}, nil
}

// Save replaces what is shared and with whom, then applies it in the background.
func (s *SharingService) Save(ctx context.Context, actor types.Actor, in types.FileSharingInput) (types.FileSharing, error) {
	if !s.work.TryAcquire(1) {
		return types.FileSharing{}, errBusy
	}
	handed := false
	defer func() {
		if !handed {
			s.work.Release(1)
		}
	}()
	current, held, err := s.load(ctx)
	if err != nil {
		return types.FileSharing{}, err
	}
	if in.Revision != current.Revision {
		return types.FileSharing{}, errChanged
	}
	before, err := s.Status(ctx)
	if err != nil {
		return types.FileSharing{}, err
	}
	made, err := foldersMade(held)
	if err != nil {
		return types.FileSharing{}, err
	}
	next, err := current.with(in, made)
	if err != nil {
		return types.FileSharing{}, err
	}
	if folderErr := s.settle(ctx, current, next); folderErr != nil {
		return types.FileSharing{}, folderErr
	}
	held, err = s.write(ctx, actor, held, next)
	if err != nil {
		return types.FileSharing{}, err
	}
	// A change made during a break does not end it. The server that waits there knows the shares as they were.
	if before.State == stateStopped {
		next.Shares = nil
	}
	handed = true
	s.background(ctx, func(ctx context.Context) error { return s.apply(ctx, actor, held.ID, next) })
	return s.Status(ctx)
}

// apply opens what is shared now. When that fails, everything closes: an access that was taken away must not stay open.
func (s *SharingService) apply(ctx context.Context, actor types.Actor, projectID string, wanted setup) error {
	var failure error
	if len(wanted.Shares) > 0 {
		failure = s.projects.DeployProject(ctx, projectID, actor, &types.ProjectDeployOptions{PullPolicy: "missing", RemoveOrphans: true})
		if failure == nil {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()
	return errors.Join(failure, s.projects.DownProject(ctx, projectID, actor))
}

// settle looks at the folders that were not shared yet, and fills in their group. One that is gone does not keep the
// others from changing.
func (s *SharingService) settle(ctx context.Context, current, next setup) error {
	groups := map[string]int{}
	for _, before := range current.Shares {
		groups[before.Folder] = before.Group
	}
	var limits *guard
	for index, wanted := range next.Shares {
		if strings.HasPrefix(wanted.Folder, ownFolders) {
			next.Shares[index].Group = max(os.Getgid(), 0)
			continue
		}
		if group, known := groups[wanted.Folder]; known {
			next.Shares[index].Group = group
			continue
		}
		if limits == nil {
			found, err := s.guard(ctx)
			if err != nil {
				return err
			}
			limits = &found
		}
		if limits.refusal(wanted.Folder) != "" {
			return errRefused
		}
		_, group, err := s.read(ctx, wanted.Folder)
		if err != nil {
			return err
		}
		next.Shares[index].Group, groups[wanted.Folder] = group, group
	}
	return nil
}

func (s *SharingService) write(ctx context.Context, actor types.Actor, held *project.Project, next setup) (*project.Project, error) {
	compose, env, err := next.render()
	if err != nil {
		return nil, err
	}
	if held == nil {
		return s.projects.CreateProject(ctx, project.CreateProjectOptions{
			Name: composeProject, ComposeContent: compose, EnvContent: &env, Actor: actor, ExactName: true,
		})
	}
	return s.projects.UpdateProject(ctx, held.ID, nil, &compose, &env, nil, actor)
}

// Start applies what is written again, after a break or a failure.
func (s *SharingService) Start(ctx context.Context, actor types.Actor) (types.FileSharing, error) {
	return s.change(ctx, func(ctx context.Context, current setup, projectID string) error {
		return s.apply(ctx, actor, projectID, current)
	})
}

// Stop closes the shares and forgets nothing.
func (s *SharingService) Stop(ctx context.Context, actor types.Actor) (types.FileSharing, error) {
	return s.change(ctx, func(ctx context.Context, _ setup, projectID string) error {
		return s.apply(ctx, actor, projectID, setup{})
	})
}

func (s *SharingService) change(ctx context.Context, do func(ctx context.Context, current setup, projectID string) error) (types.FileSharing, error) {
	if !s.work.TryAcquire(1) {
		return types.FileSharing{}, errBusy
	}
	current, held, err := s.load(ctx)
	if err == nil && held == nil {
		err = errNothing
	}
	if err != nil {
		s.work.Release(1)
		return types.FileSharing{}, err
	}
	s.background(ctx, func(ctx context.Context) error { return do(ctx, current, held.ID) })
	return s.Status(ctx)
}

// background does the work of the request that took hold of it, and lets go of it once done.
func (s *SharingService) background(ctx context.Context, do func(context.Context) error) {
	s.mu.Lock()
	s.working, s.problem = true, nil
	s.mu.Unlock()
	go func() {
		defer s.work.Release(1)
		workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), workTimeout)
		defer cancel()
		err := do(workCtx)
		if err != nil {
			slog.WarnContext(workCtx, "Failed to change the file sharing", "error", err)
		}
		s.mu.Lock()
		s.working, s.problem = false, err
		s.mu.Unlock()
	}()
}

// reason finds the failures the interface explains in plain words.
func reason(err error) types.FileSharingReason {
	text := strings.ToLower(err.Error())
	for _, taken := range []string{"port is already allocated", "address already in use", "only one usage of each socket address", "ports are not available"} {
		if strings.Contains(text, taken) {
			return types.FileSharingPortTaken
		}
	}
	if folderGone(err) {
		return types.FileSharingFolderGone
	}
	return ""
}
