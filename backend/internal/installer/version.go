package installer

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/installer/children/origin"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// head is the newest commit of a branch, as its repository last told it.
	head struct {
		at     time.Time
		commit string
		reason string
	}

	// repositoryApp is an app that came from a repository, as it is on the server.
	repositoryApp struct {
		project *project.Project
		compose string
		env     string
		mark    origin.Mark
	}

	// ranVersion is a version that an app ran, with the images that were built for it.
	ranVersion struct {
		types.OriginVersion
		Images []string `json:"images"`
	}

	moveRequest struct {
		projectID string
		name      string
		types.MoveOrigin
		// unattended moves have nobody to answer for them.
		unattended bool
	}

	startedMove struct {
		ended <-chan error
		job   types.InstallJob
	}

	// change is what moving an app to another commit does.
	change struct {
		repositoryApp
		after  *origin.Checkout
		before *origin.Checkout
		app    *filledApp
		undo   origin.Undo
		// questions are those that the version that runs did not ask.
		questions []types.InstallQuestion
		// former is the app as the repository described it at the commit that runs, and next as it does at the other.
		former      origin.App
		next        origin.App
		fileChanged bool
	}
)

const (
	versionsPrefix = "origin.versions."
	// keptVersions bounds the versions remembered, and readyVersions those whose images stay on the server besides the one that
	// runs.
	keptVersions  = 10
	readyVersions = 2
	headTime      = 10 * time.Minute
)

var (
	errNoOrigin  = common.Classify(common.ErrNotFound, errors.New("this app does not come from a repository"))
	errNoVersion = common.Classify(common.ErrValidation, errors.New("the repository has no such version"))
	errMoving    = common.Classify(common.ErrConflict, errors.New("this app is already changing version"))
	errOnTrial   = common.Classify(common.ErrConflict, errors.New("this app is a copy on trial: its version does not change"))
)

// Origin tells where an app comes from and which versions of it ran. It is nil for the apps that come from no repository.
func (s *InstallerService) Origin(ctx context.Context, projectID string, refresh bool) (*types.ProjectOrigin, error) {
	found, err := s.installed(ctx, projectID)
	if errors.Is(err, errNoOrigin) || errors.Is(err, errOnTrial) {
		return nil, nil //nolint:nilnil // No origin is an answer, not an error.
	}
	if err != nil {
		return nil, err
	}
	versions, err := s.versions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	latest := s.latest(ctx, found.mark, refresh)
	address, err := origin.ParseAddress(found.mark.Repository)
	if err != nil {
		return nil, err
	}
	told := &types.ProjectOrigin{ //exhaustruct:enforce
		CheckedAt: &latest.at,
		URL:       found.mark.Repository,
		Page:      address.Page,
		Branch:    found.mark.Branch,
		File:      found.mark.File,
		Latest:    latest.commit,
		Error:     latest.reason,
		Job:       "",
		Current:   types.GitCommit{Date: time.Time{}, Hash: found.mark.Commit, Title: "", Author: ""},
		Versions:  []types.OriginVersion{},
		Built:     len(origin.Images(found.compose, found.mark, found.mark.Commit)) > 0,
	}
	s.mu.Lock()
	told.Job = s.moving[projectID]
	s.mu.Unlock()
	running := found.mark.Commit
	if told.Job == "" {
		running = s.running(ctx, found, versions)
		told.Current.Hash = running
	}
	for _, version := range versions {
		if version.Hash == running {
			told.Current = version.GitCommit
			continue
		}
		version.Ready = len(s.built(ctx, version.Images)) == len(version.Images)
		told.Versions = append(told.Versions, version.OriginVersion)
	}
	return told, nil
}

// running returns the commit that an app runs. That is the one in its Compose file, unless Nestor stopped between writing it and
// starting the app.
func (s *InstallerService) running(ctx context.Context, app repositoryApp, versions []ranVersion) string {
	wanted := origin.Images(app.compose, app.mark, app.mark.Commit)
	if len(wanted) == 0 {
		return app.mark.Commit
	}
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{
			All: true, Filters: make(mobyClient.Filters).Add("label", "com.docker.compose.project="+composeName(app.project)),
		})
	})
	if err != nil {
		slog.WarnContext(ctx, "could not look at the version that an app runs", "project", app.project.Name, "error", err)
		return app.mark.Commit
	}
	runs := func(images []string) bool {
		return slices.ContainsFunc(listed.Items, func(container mobyContainer.Summary) bool { return slices.Contains(images, container.Image) })
	}
	if runs(wanted) {
		return app.mark.Commit
	}
	for _, version := range versions {
		if runs(version.Images) {
			return version.Hash
		}
	}
	return app.mark.Commit
}

// installed reads an app that came from a repository.
func (s *InstallerService) installed(ctx context.Context, projectID string) (repositoryApp, error) {
	app, err := s.projects.GetProjectFromDatabaseByID(ctx, projectID)
	if err != nil {
		return repositoryApp{}, err
	}
	compose, env, err := projects.ReadProjectFiles(ctx, app.Path, "")
	if err != nil {
		return repositoryApp{}, fmt.Errorf("read the files of the app: %w", err)
	}
	mark, marked := origin.ReadMark(compose)
	if !marked || kit.FromPtr(app.GitOpsManagedBy) != "" {
		return repositoryApp{}, errNoOrigin
	}
	onTrial, err := s.projects.OnTrial(ctx, projectID)
	if err != nil {
		return repositoryApp{}, err
	}
	if onTrial {
		return repositoryApp{}, errOnTrial
	}
	return repositoryApp{project: app, compose: compose, env: env, mark: mark}, nil
}

// latest returns the newest commit of the branch that an app follows. The repository is not asked at each look.
func (s *InstallerService) latest(ctx context.Context, mark origin.Mark, refresh bool) head {
	key := mark.Repository + "#" + mark.Branch
	s.mu.Lock()
	known, found := s.heads[key]
	s.mu.Unlock()
	if found && !refresh && time.Since(known.at) < headTime {
		return known
	}
	commit, err := s.origins.Head(ctx, mark.Repository, mark.Branch)
	told := head{at: time.Now(), commit: commit}
	if err != nil {
		told.reason = err.Error()
	}
	if ctx.Err() == nil {
		s.mu.Lock()
		s.heads[key] = told
		s.mu.Unlock()
	}
	return told
}

// PreviewMove says what moving an app to another commit does, or to the newest one when none is given.
func (s *InstallerService) PreviewMove(ctx context.Context, projectID, commit string, person types.InstallContext) (types.OriginChange, error) {
	planned, err := s.plan(ctx, projectID, types.MoveOrigin{InstallContext: person, Commit: commit})
	if err != nil {
		return types.OriginChange{}, err
	}
	defer planned.close(context.WithoutCancel(ctx))
	return types.OriginChange{ //exhaustruct:enforce
		Commit:      planned.after.Commit,
		FileChanged: planned.fileChanged,
		Questions:   orEmpty(planned.questions),
		Risks:       orEmpty(planned.newRisks()),
		Compare:     origin.ComparePage(planned.after.Address.Page, planned.mark.Commit, planned.after.Commit.Hash),
	}, nil
}

// MoveOrigin starts moving an app to another commit of its repository.
func (s *InstallerService) MoveOrigin(ctx context.Context, actor types.Actor, projectID string, input types.MoveOrigin) (types.InstallJob, error) {
	found, err := s.installed(ctx, projectID)
	if err != nil {
		return types.InstallJob{}, err
	}
	started, err := s.startMove(ctx, actor, moveRequest{MoveOrigin: input, projectID: projectID, name: found.project.Name})
	return started.job, err
}

// MoveToLatest moves an app to the newest commit of its branch, and returns once it runs it.
func (s *InstallerService) MoveToLatest(ctx context.Context, projectID string, actor types.Actor) (types.OriginMove, error) {
	found, err := s.installed(ctx, projectID)
	if errors.Is(err, errNoOrigin) || errors.Is(err, errOnTrial) {
		return types.OriginMove{}, nil
	}
	if err != nil {
		return types.OriginMove{}, err
	}
	latest := s.latest(ctx, found.mark, true)
	if latest.reason != "" {
		return types.OriginMove{}, errors.New(latest.reason)
	}
	move := types.OriginMove{From: found.mark.Commit, To: latest.commit}
	if move.From == move.To {
		return move, nil
	}
	started, err := s.startMove(ctx, actor, moveRequest{MoveOrigin: types.MoveOrigin{Commit: latest.commit}, projectID: projectID, name: found.project.Name, unattended: true})
	if err != nil {
		return move, err
	}
	return move, <-started.ended
}

// startMove changes the version of an app in the background.
func (s *InstallerService) startMove(ctx context.Context, actor types.Actor, request moveRequest) (startedMove, error) {
	started := types.InstallJob{Name: request.name, State: statePreparing, ProjectID: request.projectID, Moving: true}
	// What asked for an unattended move tells how it ended.
	return s.startChange(ctx, actor, started, request.unattended, func(ctx context.Context, moving *job) error { return s.move(ctx, actor, moving, request) })
}

// startChange changes an app in the background, one change at a time.
func (s *InstallerService) startChange(
	ctx context.Context, actor types.Actor, started types.InstallJob, shown bool, do func(ctx context.Context, moving *job) error,
) (startedMove, error) {
	s.mu.Lock()
	if _, busy := s.moving[started.ProjectID]; busy {
		s.mu.Unlock()
		return startedMove{}, errMoving
	}
	s.moving[started.ProjectID] = ""
	s.mu.Unlock()
	moving, snapshot := s.begin(actor, started)
	s.mu.Lock()
	moving.shown = shown
	s.moving[started.ProjectID] = snapshot.ID
	s.mu.Unlock()
	ended := make(chan error, 1)
	go func() {
		background := context.WithoutCancel(ctx)
		err := do(background, moving)
		s.mu.Lock()
		delete(s.moving, started.ProjectID)
		s.mu.Unlock()
		if err != nil {
			s.fail(background, moving, err)
		} else {
			s.update(moving, func() { moving.State = stateDone })
		}
		ended <- err
	}()
	return startedMove{ended: ended, job: snapshot}, nil
}

// plan reads both versions of an app, and makes the files that it will have.
func (s *InstallerService) plan(ctx context.Context, projectID string, input types.MoveOrigin) (*change, error) {
	found, err := s.installed(ctx, projectID)
	if err != nil {
		return nil, err
	}
	planned := &change{repositoryApp: found}
	request := types.RepositoryRequest{Address: found.mark.Repository, Branch: found.mark.Branch, File: found.mark.File}
	if planned.after, err = s.origins.Open(ctx, request, input.Commit); err != nil {
		return nil, unusable(err)
	}
	if planned.next, err = planned.after.App(ctx, found.mark.File, input.Answers); err != nil {
		planned.close(ctx)
		return nil, unusable(err)
	}
	planned.before = planned.after
	if planned.after.Commit.Hash != found.mark.Commit {
		// A rewritten branch may have lost the version that runs. The app then only changes commit.
		if planned.before, err = s.origins.Open(ctx, request, found.mark.Commit); err != nil {
			if !origin.Gone(err) {
				planned.close(ctx)
				return nil, err
			}
			slog.WarnContext(ctx, "the version that an app runs is no longer in its repository", "project", found.project.Name, "error", err)
			planned.before = nil
		}
	}
	if planned.before != nil {
		if planned.former, err = planned.before.App(ctx, found.mark.File, nil); err != nil {
			planned.close(ctx)
			return nil, err
		}
	}
	if err = s.settle(ctx, planned, input); err != nil {
		planned.close(ctx)
		return nil, err
	}
	return planned, nil
}

// unusable tells apart a version that the repository does not give, or that cannot run here, from a failure of Nestor.
func unusable(err error) error {
	if origin.Gone(err) {
		return errNoVersion
	}
	if _, obstacle := errors.AsType[*types.FieldError](err); obstacle {
		return common.Classify(common.ErrValidation, err)
	}
	return err
}

// settle makes the Compose file and the settings of the other version: those that the app has, with what the repository changed.
func (s *InstallerService) settle(ctx context.Context, planned *change, input types.MoveOrigin) error {
	commit := planned.after.Commit.Hash
	compose, env := origin.Move(planned.compose, planned.mark, commit), planned.env
	planned.fileChanged = true
	if planned.before != nil {
		name := cmp.Or(origin.ImagesOf(planned.compose), planned.next.Name)
		former := origin.Rename(planned.former.Compose, planned.former.Name, name)
		next := origin.Rename(planned.next.Compose, planned.next.Name, name)
		planned.fileChanged = origin.Move(former, planned.mark, commit) != next
		merged, err := origin.Merge(planned.compose, former, next)
		if err != nil {
			return err
		}
		compose, env = merged, origin.MergeSettings(env, planned.former.Env, planned.next.Env, planned.next.Compose)
	}
	used, err := s.inUse(ctx, composeName(planned.project))
	if err != nil {
		return err
	}
	f := newFillerFor(planned.next.Name, input.InstallContext, input.Answers, used)
	f.careful, f.settled = true, settings(planned.compose, planned.env)
	if planned.app, err = f.fill(compose, env); err != nil {
		return common.Classify(common.ErrValidation, err)
	}
	if planned.before != nil {
		for _, question := range planned.next.Questions {
			if !slices.ContainsFunc(planned.former.Questions, func(known types.InstallQuestion) bool { return known.Key == question.Key }) {
				planned.questions = append(planned.questions, question)
			}
		}
	}
	planned.questions = append(planned.questions, planned.app.questions...)
	return nil
}

// settings names the settings of an installed app, which stay as its owner left them.
func settings(compose, env string) map[string]bool {
	settled := origin.Settings(compose)
	for _, line := range parseEnv(env) {
		if line.key != "" {
			settled[line.key] = true
		}
	}
	return settled
}

// newRisks are what the other version asks for beyond the app's own data and ports, and the one that runs does not.
func (c *change) newRisks() []types.RepositoryRisk {
	return slices.DeleteFunc(slices.Clone(c.next.Risks), func(risk types.RepositoryRisk) bool { return slices.Contains(c.former.Risks, risk) })
}

func (c *change) close(ctx context.Context) {
	if c.before != nil && c.before != c.after {
		c.before.Close(ctx)
	}
	c.after.Close(ctx)
}

// move brings an app to another commit. Its new images are built while it runs, and it goes back to the version it had when the
// new one does not start.
func (s *InstallerService) move(ctx context.Context, actor types.Actor, moving *job, request moveRequest) error {
	planned, err := s.plan(ctx, request.projectID, request.MoveOrigin)
	if err != nil {
		return err
	}
	defer planned.close(ctx)
	if images := planned.images(); request.IfNeeded && planned.after.Commit.Hash == planned.mark.Commit && len(planned.questions) == 0 &&
		len(s.built(ctx, images)) == len(images) {
		return s.complete(ctx, actor, moving, planned)
	}
	if request.unattended && len(planned.newRisks()) > 0 {
		return common.Classify(common.ErrConflict, errors.New("the new version asks for more access to the server: look at it on the page of the app first"))
	}
	err = unanswered(planned.questions, request.Answers)
	if err != nil {
		return err
	}
	ran := s.built(ctx, origin.Images(planned.compose, planned.mark, planned.mark.Commit))
	err = s.swap(ctx, actor, moving, planned, request.MoveOrigin, ran)
	if err != nil {
		if planned.after.Commit.Hash != planned.mark.Commit {
			// The version that did not make it leaves nothing behind.
			s.dropImages(ctx, planned.images())
		}
		return err
	}
	if err = s.updates.DeleteRecordsForProject(ctx, request.projectID, slices.Collect(maps.Values(ran))); err != nil {
		slog.WarnContext(ctx, "could not forget the updates of the version that an app ran", "project", planned.project.Name, "error", err)
	}
	err = s.remember(ctx, request.projectID, planned.after.Commit, planned.images())
	if err != nil {
		return err
	}
	s.dropOldImages(ctx, request.projectID)
	s.show(ctx, moving, planned.app)
	return nil
}

// complete starts what does not run of an app that has the files of the version asked for, as when Nestor stopped before starting
// it. Compose leaves alone what runs already.
func (s *InstallerService) complete(ctx context.Context, actor types.Actor, moving *job, planned *change) error {
	s.update(moving, func() { moving.State, moving.ProjectName = stateStarting, planned.project.Name })
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return err
	}
	before, err := dockerInternal.Running(ctx, cli, composeName(planned.project))
	if err != nil {
		return err
	}
	err = s.start(ctx, actor, moving, planned.project)
	if err != nil {
		return err
	}
	after, err := dockerInternal.Running(ctx, cli, composeName(planned.project))
	if err != nil {
		return err
	}
	if slices.ContainsFunc(after, func(container string) bool { return !slices.Contains(before, container) }) {
		err = s.remember(ctx, planned.project.ID, planned.after.Commit, planned.images())
		if err != nil {
			return err
		}
	} else {
		s.update(moving, func() { moving.Unchanged = true })
	}
	s.show(ctx, moving, planned.app)
	return nil
}

// swap builds the other version of an app, backs the app up and starts it with that version.
func (s *InstallerService) swap(ctx context.Context, actor types.Actor, moving *job, planned *change, input types.MoveOrigin, ran map[string]string) error {
	if s.toBuild(ctx, planned) {
		s.update(moving, func() { moving.State, moving.ProjectName = stateBuilding, planned.project.Name })
		only, err := origin.BuildOnly(planned.app.compose)
		if err != nil {
			return err
		}
		err = buildUnstuck(ctx, moving.tail, func(ctx context.Context) error {
			return s.projects.BuildVersion(ctx, planned.project.ID, only, planned.app.env, moving.tail, actor)
		})
		if err != nil {
			return fmt.Errorf("build the new version: %w", err)
		}
	}
	s.update(moving, func() { moving.State, moving.ProjectName = stateStarting, planned.project.Name })
	err := s.projects.BeforeUpdate(ctx, types.ProjectUpdateStart{User: actor, ProjectID: planned.project.ID, Certain: true, Downloads: true})
	if err != nil {
		return err
	}
	err = s.rewrite(ctx, actor, planned, input)
	if err != nil {
		return errors.Join(err, planned.undo(ctx))
	}
	err = s.start(ctx, actor, moving, planned.project)
	if err != nil {
		return s.restore(ctx, actor, moving, planned, ran, err)
	}
	return nil
}

// rewrite gives an app the files of its other version, with what its owner changed while that version was being built.
func (s *InstallerService) rewrite(ctx context.Context, actor types.Actor, planned *change, input types.MoveOrigin) error {
	planned.undo = func(context.Context) error { return nil }
	return s.projects.RewriteProject(ctx, planned.project.ID, actor, func(compose, env string) (string, string, error) {
		if compose != planned.compose || env != planned.env {
			if mark, _ := origin.ReadMark(compose); mark != planned.mark {
				return "", "", errMoving
			}
			planned.compose, planned.env, planned.questions = compose, env, nil
			err := s.settle(ctx, planned, input)
			if err != nil {
				return "", "", err
			}
			err = unanswered(planned.questions, input.Answers)
			if err != nil {
				return "", "", err
			}
		}
		undo, err := planned.after.Replace(ctx, planned.next, planned.before, planned.former, planned.project.Path)
		planned.undo = undo
		return planned.app.compose, planned.app.env, err
	})
}

// toBuild tells whether a version has images to build. Those of a version that ran lately are still there, and start the same app
// again; asking for the version that runs is asking to build it anew.
func (s *InstallerService) toBuild(ctx context.Context, planned *change) bool {
	images := planned.images()
	return len(images) > 0 && (planned.after.Commit.Hash == planned.mark.Commit || len(s.built(ctx, images)) < len(images))
}

// images names the images of the version that an app moves to.
func (c *change) images() []string {
	next := c.mark
	next.Commit = c.after.Commit.Hash
	return origin.Images(c.app.compose, next, next.Commit)
}

// built returns the images that are on the server among those given, by name.
func (s *InstallerService) built(ctx context.Context, images []string) map[string]string {
	found := map[string]string{}
	for _, image := range images {
		if inspected, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ImageInspectResult, error) {
			return cli.ImageInspect(ctx, image)
		}); err == nil {
			found[image] = inspected.ID
		}
	}
	return found
}

// start runs an app with the files that it has now, and waits for it to keep running.
func (s *InstallerService) start(ctx context.Context, actor types.Actor, moving *job, app *project.Project) error {
	if err := s.projects.DeployBackedUpProject(ctx, app.ID, actor, &types.ProjectDeployOptions{PullPolicy: "missing", RemoveOrphans: true}); err != nil {
		return err
	}
	return s.steady(ctx, moving, app)
}

// restore puts an app back as it was before a version that does not start. The reason stays that of the new version.
func (s *InstallerService) restore(ctx context.Context, actor types.Actor, moving *job, planned *change, ran map[string]string, cause error) error {
	words := moving.tail
	slog.WarnContext(ctx, "the new version of an app does not start, going back", "project", planned.project.Name, "commit", planned.after.Commit.Hash, "error", cause)
	for name, id := range ran {
		// Building the same commit again gave its name to another image.
		if _, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ImageTagResult, error) {
			return cli.ImageTag(ctx, mobyClient.ImageTagOptions{Source: id, Target: name})
		}); err != nil {
			slog.WarnContext(ctx, "could not name the image that an app ran", "image", name, "error", err)
		}
	}
	var undoErr error
	err := s.projects.RewriteProject(ctx, planned.project.ID, actor, func(compose, env string) (string, string, error) {
		undoErr = planned.undo(ctx)
		compose, env = planned.back(compose, env)
		return compose, env, nil
	})
	if err == nil {
		err = s.start(ctx, actor, moving, planned.project)
	}
	err = errors.Join(undoErr, err)
	s.update(moving, func() { moving.tail, moving.Restored = words, err == nil })
	if err != nil {
		return errors.Join(cause, fmt.Errorf("go back to the version that ran: %w", err))
	}
	return cause
}

// back returns the files of an app as they were before a change of version. What its owner changed since stays.
func (c *change) back(compose, env string) (string, string) {
	if env == c.app.env {
		env = c.env
	} else {
		env = origin.MergeSettings(env, c.app.env, c.env, c.compose)
	}
	if compose == c.app.compose {
		return c.compose, env
	}
	merged, err := origin.Merge(compose, c.app.compose, c.compose)
	if err != nil {
		return c.compose, env
	}
	return merged, env
}

// versions returns the versions that an app ran, newest first. The first is the one that runs.
func (s *InstallerService) versions(ctx context.Context, projectID string) ([]ranVersion, error) {
	written, found, err := s.kv.Get(ctx, versionsPrefix+projectID)
	if err != nil || !found {
		return nil, err
	}
	var versions []ranVersion
	if err = json.Unmarshal([]byte(written), &versions); err != nil {
		return nil, fmt.Errorf("read the versions that the app ran: %w", err)
	}
	return versions, nil
}

func (s *InstallerService) remember(ctx context.Context, projectID string, commit types.GitCommit, images []string) error {
	versions, err := s.versions(ctx, projectID)
	if err != nil {
		return err
	}
	versions = slices.DeleteFunc(versions, func(version ranVersion) bool { return version.Hash == commit.Hash })
	versions = slices.Insert(versions, 0, ranVersion{OriginVersion: types.OriginVersion{InstalledAt: time.Now().UTC(), GitCommit: commit}, Images: images})
	written, err := json.Marshal(versions[:min(len(versions), keptVersions)])
	if err != nil {
		return fmt.Errorf("write the versions that the app ran: %w", err)
	}
	return s.kv.Set(ctx, versionsPrefix+projectID, string(written))
}

// forget drops what was kept of an app that is gone, images included: nothing else was built to use them.
func (s *InstallerService) forget(ctx context.Context, projectID string) {
	versions, err := s.versions(ctx, projectID)
	if err != nil {
		slog.WarnContext(ctx, "could not look for the images of a deleted app", "projectId", projectID, "error", err)
	}
	for _, version := range versions {
		s.dropImages(ctx, version.Images)
	}
	if err = s.kv.Delete(ctx, versionsPrefix+projectID); err != nil {
		slog.WarnContext(ctx, "could not forget the versions of a deleted app", "projectId", projectID, "error", err)
	}
}

// dropOldImages leaves the server the images of the last versions of an app: an older one is built again if someone wants it.
func (s *InstallerService) dropOldImages(ctx context.Context, projectID string) {
	versions, err := s.versions(ctx, projectID)
	if err != nil {
		slog.WarnContext(ctx, "could not look for the old images of an app", "projectId", projectID, "error", err)
		return
	}
	for _, version := range versions[min(len(versions), readyVersions+1):] {
		s.dropImages(ctx, version.Images)
	}
}

// dropImages removes images that no version needs any more. One that a container still uses stays.
func (s *InstallerService) dropImages(ctx context.Context, images []string) {
	for _, image := range images {
		if _, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ImageRemoveResult, error) {
			return cli.ImageRemove(ctx, image, mobyClient.ImageRemoveOptions{PruneChildren: true})
		}); err != nil && !errdefs.IsNotFound(err) && !errdefs.IsConflict(err) {
			slog.WarnContext(ctx, "could not remove an old image of an app", "image", image, "error", err)
		}
	}
}
