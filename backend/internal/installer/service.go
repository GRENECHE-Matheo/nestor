// Package installer installs an app of the catalogue in one click: Nestor fills its settings by itself (free ports,
// its own addresses, strong secrets, folders under the project, the person's time zone and email), asks only what it
// cannot guess, then makes the project and starts it. The app is reachable from the home network, never opened to the
// Internet.
package installer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"go.uber.org/fx"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/gitrepo"
	"getarcane.dev/arcane/v3/internal/imageupdate"
	"getarcane.dev/arcane/v3/internal/installer/children/forge"
	"getarcane.dev/arcane/v3/internal/installer/children/origin"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/project"
	registryInternal "getarcane.dev/arcane/v3/internal/registry"
	"getarcane.dev/arcane/v3/internal/remote"
	"getarcane.dev/arcane/v3/internal/template"
	"getarcane.dev/arcane/v3/internal/upload"
	"getarcane.dev/types/v3"
)

type (
	InstallerService struct {
		docker     *dockerInternal.DockerClientService
		projects   *project.ProjectService
		templates  *template.TemplateService
		registries *registryInternal.ContainerRegistryService
		remote     *remote.RemoteService
		updates    *imageupdate.ImageUpdateService
		kv         *kv.KVService
		uploads    *upload.UploadService
		origins    *origin.Service
		jobs       map[string]*job
		// moving holds the jobs that change the version of an app, by project, and heads what the repositories last said.
		moving   map[string]string
		heads    map[string]head
		forgeJob string
		mu       sync.Mutex
		// creating is held while the project of an app from a repository gets its name.
		creating sync.Mutex
	}

	InstallerServiceParams struct {
		fx.In

		Ctx        context.Context
		Docker     *dockerInternal.DockerClientService
		Projects   *project.ProjectService
		Templates  *template.TemplateService
		Git        *gitrepo.GitRepositoryService
		Registries *registryInternal.ContainerRegistryService
		Remote     *remote.RemoteService
		Updates    *imageupdate.ImageUpdateService
		KV         *kv.KVService
		Uploads    *upload.UploadService
	}

	// job is an install running in the background, for the person who started it.
	job struct {
		// tail is the end of what is written meanwhile.
		tail  *tail
		actor string
		types.InstallJob
		// shown tells whether the person saw how it ended. The admin account is given then, once.
		shown bool
	}

	// inUse is what the server uses already: host ports, container names, compose projects.
	inUse struct {
		ports      map[int]bool
		containers map[string]bool
		projects   map[string]bool
	}
)

const (
	statePreparing = "preparing"
	stateBuilding  = "building"
	stateStarting  = "starting"
	stateChecking  = "checking"
	stateDone      = "done"
	stateFailed    = "failed"
	// keepJobs is how long a finished install is remembered: the person may have closed its window.
	keepJobs = 24 * time.Hour
	// deployTries bounds the starts of an app that finds its ports taken.
	deployTries = 4
	// nameTries bounds the names tried for its project, as actual, actual-2…
	nameTries = 20
)

var (
	projectChars = regexp.MustCompile(`[^a-z0-9-]+`)

	errMissingAnswers = errors.New("some settings are missing")
	errInstalled      = errors.New("this app is already on the server: open it, start it again, or ask for another copy")
)

func NewInstallerService(p InstallerServiceParams) *InstallerService {
	s := &InstallerService{
		docker:     p.Docker,
		projects:   p.Projects,
		templates:  p.Templates,
		registries: p.Registries,
		remote:     p.Remote,
		updates:    p.Updates,
		kv:         p.KV,
		uploads:    p.Uploads,
		jobs:       map[string]*job{},
		moving:     map[string]string{},
		heads:      map[string]head{},
	}
	s.origins = origin.NewService(origin.Dependencies{Git: p.Git, Published: s.published})
	p.Projects.Deleted.Subscribe(func(projectID string) { s.forget(p.Ctx, projectID) })
	p.Projects.MoveToLatest = s.MoveToLatest
	return s
}

// Prepare says what installing an app does: the ports, the settings filled, the questions left.
func (s *InstallerService) Prepare(ctx context.Context, templateID string, person types.InstallContext) (types.InstallPlan, error) {
	tpl, compose, env, err := s.template(ctx, templateID)
	if err != nil {
		return types.InstallPlan{}, err
	}
	used, err := s.inUse(ctx, "")
	if err != nil {
		return types.InstallPlan{}, err
	}
	base := projectBase(tpl)
	f := newFillerFor(base, person, nil, used)
	app, err := f.fill(compose, env)
	if err != nil {
		return types.InstallPlan{}, common.Classify(common.ErrValidation, err)
	}
	installed, err := s.copies(ctx, base, used)
	if err != nil {
		return types.InstallPlan{}, err
	}
	icon := ""
	if tpl.Metadata != nil && tpl.Metadata.IconURL != nil {
		icon = *tpl.Metadata.IconURL
	}
	return types.InstallPlan{
		Base:      base,
		Account:   f.account(),
		Settings:  f.settings(),
		Name:      tpl.Name,
		IconURL:   icon,
		Project:   freeName(base, used),
		URL:       app.url,
		Questions: orEmpty(app.questions),
		Ports:     orEmpty(app.ports),
		Filled:    orEmpty(app.filled),
		Installed: installed,
	}, nil
}

// Install starts installing an app; its job tells how it goes.
func (s *InstallerService) Install(ctx context.Context, actor types.Actor, templateID string, input types.InstallInput) (types.InstallJob, error) {
	tpl, compose, env, err := s.template(ctx, templateID)
	if err != nil {
		return types.InstallJob{}, err
	}
	used, err := s.inUse(ctx, "")
	if err != nil {
		return types.InstallJob{}, err
	}
	base := projectBase(tpl)
	// A second copy of an app is a choice, never the result of clicking « Install » twice.
	if !input.AnotherCopy {
		installed, copiesErr := s.copies(ctx, base, used)
		if copiesErr != nil {
			return types.InstallJob{}, copiesErr
		}
		if len(installed) > 0 {
			return types.InstallJob{}, common.Classify(common.ErrConflict, errInstalled)
		}
	}
	f := newFillerFor(base, input.InstallContext, input.Answers, used)
	f.requested = input.Ports
	app, err := f.fill(compose, env)
	if err != nil {
		return types.InstallJob{}, common.Classify(common.ErrValidation, err)
	}
	err = unanswered(app.questions, input.Answers)
	if err != nil {
		return types.InstallJob{}, err
	}
	installing, snapshot := s.begin(actor, types.InstallJob{Name: tpl.Name, State: statePreparing, Ports: app.ports, URL: app.url})

	// Pulling an app's images can take minutes: the install goes on without the request.
	go s.run(context.WithoutCancel(ctx), actor, installing, f, app, base, used)
	return snapshot, nil
}

// begin notes a job that goes on without the request that started it.
func (s *InstallerService) begin(actor types.Actor, started types.InstallJob) (*job, types.InstallJob) {
	started.ID, started.UpdatedAt = uuid.New().String(), time.Now()
	begun := &job{actor: actor.ID, InstallJob: started, tail: &tail{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetOldJobs()
	// How the last change of an app ended no longer matters once another begins.
	maps.DeleteFunc(s.jobs, func(_ string, former *job) bool {
		return former.ended() && started.ProjectID != "" && former.ProjectID == started.ProjectID
	})
	s.jobs[started.ID] = begun
	return begun, started
}

// Jobs lists the installs of a person that go on, and those that ended while nobody looked.
func (s *InstallerService) Jobs(_ context.Context, actor types.Actor) []types.InstallJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetOldJobs()
	found := []types.InstallJob{}
	for _, installing := range s.jobs {
		if installing.actor == actor.ID && !installing.shown {
			listed := installing.InstallJob
			listed.Credentials = nil
			found = append(found, listed)
		}
	}
	slices.SortFunc(found, func(a, b types.InstallJob) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return found
}

// Job tells how an install goes, to the person who started it; the admin account Nestor made is given once, when they look.
func (s *InstallerService) Job(_ context.Context, actor types.Actor, id string, looking bool) (types.InstallJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	installing, ok := s.jobs[id]
	if !ok || installing.actor != actor.ID {
		return types.InstallJob{}, common.Classify(common.ErrNotFound, errors.New("install not found"))
	}
	snapshot := installing.InstallJob
	if looking && installing.ended() {
		installing.shown, installing.Credentials = true, nil
	} else {
		snapshot.Credentials = nil
	}
	snapshot.Log = installing.tail.String()
	return snapshot, nil
}

// run makes the project and starts it; a port the server turns out to use is moved, and the app started again.
func (s *InstallerService) run(ctx context.Context, actor types.Actor, installing *job, f *filler, app *filledApp, base string, used inUse) {
	created, err := s.create(ctx, actor, base, app, used)
	if err != nil {
		s.fail(ctx, installing, err)
		return
	}
	s.update(installing, func() {
		installing.State, installing.ProjectID, installing.ProjectName = stateStarting, created.ID, created.Name
	})
	if app, err = s.deploy(ctx, actor, created, f, app); err != nil {
		s.fail(ctx, installing, err)
		return
	}
	s.update(installing, func() {
		installing.State, installing.URL, installing.Ports, installing.Credentials = stateDone, app.url, app.ports, app.credentials
	})
}

// create makes the app's project under a free name: actual, else actual-2, and so on.
func (s *InstallerService) create(ctx context.Context, actor types.Actor, base string, app *filledApp, used inUse) (*project.Project, error) {
	for n := 1; n <= nameTries; n++ {
		name := base
		if n > 1 {
			name = base + "-" + strconv.Itoa(n)
		}
		if used.projects[name] {
			continue
		}
		created, err := s.projects.CreateProject(ctx, project.CreateProjectOptions{Name: name, ComposeContent: app.compose, EnvContent: &app.env, Actor: actor})
		if errors.Is(err, common.ErrProjectWorkspaceConflict) || errors.Is(err, common.ErrConflict) {
			continue
		}
		return created, err
	}
	return nil, fmt.Errorf("no free name for the project %s", base)
}

func (s *InstallerService) template(ctx context.Context, id string) (*template.ComposeTemplate, string, string, error) {
	tpl, err := s.templates.GetTemplate(ctx, id)
	if err != nil {
		return nil, "", "", err
	}
	compose, env, err := s.templates.FetchTemplateContent(ctx, tpl)
	if err != nil {
		return nil, "", "", fmt.Errorf("get the app from the catalogue: %w", err)
	}
	if !tpl.IsCustom && projectBase(tpl) == "adguard-home" {
		compose, env = adGuardStorage(compose, env)
	}
	return tpl, compose, env, nil
}

// inUse reads the host ports, container names and compose projects the server uses, but for those of one compose project.
func (s *InstallerService) inUse(ctx context.Context, except string) (inUse, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return inUse{}, fmt.Errorf("list containers: %w", err)
	}
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return inUse{}, err
	}
	if except != "" {
		listed.Items = slices.DeleteFunc(listed.Items, func(summary mobyContainer.Summary) bool {
			return summary.Labels["com.docker.compose.project"] == except
		})
	}
	used := inUse{ports: dockerInternal.PublishedPorts(ctx, cli, listed.Items), containers: map[string]bool{}, projects: map[string]bool{}}
	saved, err := s.projects.ArchivedComposeProjects(ctx)
	if err != nil {
		return inUse{}, err
	}
	for name := range saved {
		used.projects[name] = true
	}
	for _, summary := range listed.Items {
		for _, name := range summary.Names {
			used.containers[strings.TrimPrefix(name, "/")] = true
		}
		if name := summary.Labels["com.docker.compose.project"]; name != "" {
			used.projects[name] = true
		}
	}
	return used, nil
}

func (s *InstallerService) update(installing *job, change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
	installing.UpdatedAt = time.Now()
}

func (s *InstallerService) fail(ctx context.Context, installing *job, err error) {
	slog.WarnContext(ctx, "app install failed", "project", installing.ProjectName, "error", err)
	s.update(installing, func() { installing.State, installing.Error = stateFailed, err.Error() })
}

func (j *job) ended() bool {
	return j.State == stateDone || j.State == stateFailed
}

// forgetOldJobs drops the installs finished long ago; the caller holds the lock.
func (s *InstallerService) forgetOldJobs() {
	for id, installing := range s.jobs {
		if installing.ended() && time.Since(installing.UpdatedAt) > keepJobs {
			delete(s.jobs, id)
		}
	}
}

func newFillerFor(base string, person types.InstallContext, answers map[string]string, used inUse) *filler {
	taken := make(map[int]bool, len(used.ports))
	for port := range used.ports {
		taken[port] = true
	}
	containers := make(map[string]bool, len(used.containers))
	for name := range used.containers {
		containers[name] = true
	}
	return &filler{appID: base, context: person, answers: answers, taken: taken, containers: containers, random: newSecret}
}

// projectBase names an app's project after the template: remote:community:actual gives actual.
func projectBase(tpl *template.ComposeTemplate) string {
	id := tpl.ID
	if tpl.IsCustom {
		id = tpl.Name
	} else if i := strings.LastIndexByte(id, ':'); i >= 0 {
		id = id[i+1:]
	}
	name := strings.Trim(projectChars.ReplaceAllString(strings.ToLower(id), "-"), "-")
	if name == "" {
		name = strings.Trim(projectChars.ReplaceAllString(strings.ToLower(tpl.Name), "-"), "-")
	}
	return notNestor(cmp.Or(name, "app"))
}

// notNestor leaves the names of Nestor's own projects to Nestor.
func notNestor(name string) string {
	if name == "nestor" || name == "nestor-packs" {
		return name + "-app"
	}
	return name
}

// copies lists the projects of an app already on the server, saved, stopped or running: base, base-2 and so on.
func (s *InstallerService) copies(ctx context.Context, base string, used inUse) ([]string, error) {
	projects, err := s.projects.ListAllProjects(ctx)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, item := range projects {
		if isCopy(item.Name, base) {
			found[item.Name] = true
		}
	}
	for name := range used.projects {
		if isCopy(name, base) {
			found[name] = true
		}
	}
	return slices.Sorted(maps.Keys(found)), nil
}

// isCopy tells whether a project is an install of the app named base: base itself, or base-2, base-3…
func isCopy(name, base string) bool {
	if name == base {
		return true
	}
	number, found := strings.CutPrefix(name, base+"-")
	if !found || number == "" {
		return false
	}
	_, err := strconv.Atoi(number)
	return err == nil
}

// freeName is the name the project will likely get, for the plan.
func freeName(base string, used inUse) string {
	for n := 1; n <= nameTries; n++ {
		name := base
		if n > 1 {
			name = base + "-" + strconv.Itoa(n)
		}
		if !used.projects[name] {
			return name
		}
	}
	return base
}

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// InstallForge reserves one project on the manager. A previous installation is never adopted or overwritten.
func (s *InstallerService) InstallForge(ctx context.Context, actor types.Actor, in types.ForgeSetup) (types.InstallJob, error) {
	used, err := s.inUse(ctx, "")
	if err != nil {
		return types.InstallJob{}, err
	}
	if used.projects[forge.Project] || (in.HTTPS && (used.ports[80] || used.ports[443])) {
		return types.InstallJob{}, common.Classify(common.ErrConflict, errors.New("nestor-git already exists or web ports are in use"))
	}
	port := newFillerFor(forge.Project, types.InstallContext{}, nil, used).freePort(3030)
	compose, address, err := forge.Compose(in, port)
	if err != nil {
		return types.InstallJob{}, err
	}
	started := types.InstallJob{
		ID: uuid.New().String(), Name: "Forgejo", ProjectName: forge.Project, State: statePreparing, UpdatedAt: time.Now(),
		URL: address, Ports: []types.InstallPort{{Host: port, Container: 3000, Service: "forgejo"}},
	}
	installing := &job{actor: actor.ID, InstallJob: started, tail: &tail{}}
	s.mu.Lock()
	s.forgetOldJobs()
	if prev := s.jobs[s.forgeJob]; prev != nil && (prev.State == statePreparing || prev.State == stateStarting) {
		s.mu.Unlock()
		return types.InstallJob{}, common.Classify(common.ErrConflict, errors.New("installation in progress"))
	}
	s.jobs[started.ID] = installing
	s.forgeJob = started.ID
	s.mu.Unlock()
	go s.deployForge(context.WithoutCancel(ctx), actor, installing, compose)
	return started, nil
}

func (s *InstallerService) deployForge(ctx context.Context, actor types.Actor, installing *job, compose string) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	created, err := s.projects.CreateProject(ctx, project.CreateProjectOptions{Name: forge.Project, ComposeContent: compose, Actor: actor})
	if err != nil {
		s.fail(ctx, installing, err)
		return
	}
	s.update(installing, func() { installing.State, installing.ProjectID = stateStarting, created.ID })
	if err = s.projects.DeployProject(ctx, created.ID, actor, &types.ProjectDeployOptions{PullPolicy: "missing"}); err != nil {
		s.fail(ctx, installing, err)
		return
	}
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		s.fail(ctx, installing, err)
		return
	}
	creds, err := forge.Bootstrap(ctx, cli, installing.URL)
	if err != nil {
		s.fail(ctx, installing, err)
		return
	}
	s.update(installing, func() { installing.State, installing.Credentials = stateDone, creds })
}

func (s *InstallerService) ForgeStatus(ctx context.Context, actor types.Actor, page int) (types.ForgeStatus, error) {
	s.mu.Lock()
	current := s.jobs[s.forgeJob]
	if current != nil && current.actor == actor.ID && (current.State == statePreparing || current.State == stateStarting || (current.Credentials != nil && !current.shown)) {
		id := current.ID
		s.mu.Unlock()
		return types.ForgeStatus{Job: id}, nil
	}
	s.mu.Unlock()
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return types.ForgeStatus{}, err
	}
	return forge.List(ctx, cli, page)
}

func (s *InstallerService) CreateHostedRepo(ctx context.Context, in types.ForgeCreate) (types.ForgeRepo, error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return types.ForgeRepo{}, err
	}
	return forge.Create(ctx, cli, in)
}
