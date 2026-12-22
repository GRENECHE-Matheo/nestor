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

	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/installer/children/forge"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/internal/template"
	"getarcane.dev/types/v3"
)

type (
	InstallerService struct {
		docker    *dockerInternal.DockerClientService
		projects  *project.ProjectService
		templates *template.TemplateService
		jobs      map[string]*job
		forgeJob  string
		mu        sync.Mutex
	}

	// job is an install running in the background, for the person who started it.
	job struct {
		actor string
		types.InstallJob
		// shown tells whether the admin account was given already: it is given once.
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
	stateStarting  = "starting"
	stateDone      = "done"
	stateFailed    = "failed"
	// keepJobs is how long a finished install is remembered.
	keepJobs = time.Hour
	// deployTries bounds the starts of an app that finds its ports taken.
	deployTries = 4
	// nameTries bounds the names tried for its project, as actual, actual-2…
	nameTries = 20
)

var (
	// takenPortError finds the port Docker could not publish, in "Bind for 0.0.0.0:8080 failed: port is already
	// allocated", "listen tcp4 0.0.0.0:53: bind: address already in use", or on Windows "listen tcp 0.0.0.0:8113:
	// bind: Only one usage of each socket address…".
	takenPortError = regexp.MustCompile(`(?i):(\d{2,5})\b[^\n]{0,40}?(?:port is already allocated|address already in use|only one usage of each socket address)`)
	projectChars   = regexp.MustCompile(`[^a-z0-9-]+`)

	errMissingAnswers = errors.New("some settings are missing")
	errInstalled      = errors.New("this app is already on the server: open it, start it again, or ask for another copy")
)

func NewInstallerService(docker *dockerInternal.DockerClientService, projects *project.ProjectService, templates *template.TemplateService) *InstallerService {
	return &InstallerService{docker: docker, projects: projects, templates: templates, jobs: map[string]*job{}}
}

// Prepare says what installing an app does: the ports, the settings filled, the questions left.
func (s *InstallerService) Prepare(ctx context.Context, templateID string, person types.InstallContext) (types.InstallPlan, error) {
	tpl, compose, env, err := s.template(ctx, templateID)
	if err != nil {
		return types.InstallPlan{}, err
	}
	used, err := s.inUse(ctx)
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
	used, err := s.inUse(ctx)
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
	var missing []string
	for _, question := range app.questions {
		if question.Required && strings.TrimSpace(input.Answers[question.Key]) == "" {
			missing = append(missing, question.Key)
		}
	}
	if len(missing) > 0 {
		return types.InstallJob{}, common.Classify(common.ErrValidation, fmt.Errorf("%w: %s", errMissingAnswers, strings.Join(missing, ", ")))
	}

	installing := &job{actor: actor.ID, InstallJob: types.InstallJob{
		ID: uuid.New().String(), State: statePreparing, UpdatedAt: time.Now(), Ports: app.ports, URL: app.url,
	}}
	s.mu.Lock()
	s.forgetOldJobs()
	s.jobs[installing.ID] = installing
	snapshot := installing.InstallJob
	s.mu.Unlock()

	// Pulling an app's images can take minutes: the install goes on without the request.
	go s.run(context.WithoutCancel(ctx), actor, installing, f, app, base, used)
	return snapshot, nil
}

// Job tells how an install goes, to the person who started it; the admin account Nestor made is given once.
func (s *InstallerService) Job(_ context.Context, actor types.Actor, id string) (types.InstallJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	installing, ok := s.jobs[id]
	if !ok || installing.actor != actor.ID {
		return types.InstallJob{}, common.Classify(common.ErrNotFound, errors.New("install not found"))
	}
	snapshot := installing.InstallJob
	if installing.State == stateDone && !installing.shown {
		installing.shown = true
		installing.Credentials = nil
	} else {
		snapshot.Credentials = nil
	}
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
	for try := 1; ; try++ {
		err = s.projects.DeployProject(ctx, created.ID, actor, &types.ProjectDeployOptions{PullPolicy: "missing"})
		if err == nil {
			break
		}
		port := takenPort(err)
		if port == 0 || try >= deployTries || f.fixed[port] || !f.repick(port) {
			s.fail(ctx, installing, err)
			return
		}
		slog.InfoContext(ctx, "app port taken on the server, moving it", "project", created.Name, "port", port)
		app = f.output()
		if _, err = s.projects.UpdateProject(ctx, created.ID, nil, &app.compose, &app.env, nil, actor); err != nil {
			s.fail(ctx, installing, err)
			return
		}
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

// inUse reads the host ports, container names and compose projects the server uses.
func (s *InstallerService) inUse(ctx context.Context) (inUse, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return inUse{}, fmt.Errorf("list containers: %w", err)
	}
	used := inUse{ports: map[int]bool{}, containers: map[string]bool{}, projects: map[string]bool{}}
	saved, err := s.projects.ArchivedComposeProjects(ctx)
	if err != nil {
		return inUse{}, err
	}
	for name := range saved {
		used.projects[name] = true
	}
	for _, summary := range listed.Items {
		// Docker omits the published ports of stopped apps from the list. Reserve their bindings too.
		if summary.State == "exited" || summary.State == "created" {
			cli, clientErr := s.docker.GetClient(ctx)
			if clientErr != nil {
				return inUse{}, clientErr
			}
			inspected, inspectErr := cli.ContainerInspect(ctx, summary.ID, mobyClient.ContainerInspectOptions{})
			if inspectErr == nil && inspected.Container.HostConfig != nil {
				for _, bindings := range inspected.Container.HostConfig.PortBindings {
					for _, binding := range bindings {
						if port, parseErr := strconv.Atoi(binding.HostPort); parseErr == nil && port > 0 {
							used.ports[port] = true
						}
					}
				}
			}
		}
		for _, port := range summary.Ports {
			if port.PublicPort > 0 {
				used.ports[int(port.PublicPort)] = true
			}
		}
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

// forgetOldJobs drops the installs finished long ago; the caller holds the lock.
func (s *InstallerService) forgetOldJobs() {
	for id, installing := range s.jobs {
		finished := installing.State == stateDone || installing.State == stateFailed
		if finished && time.Since(installing.UpdatedAt) > keepJobs {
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
	if name == "nestor" || name == "nestor-packs" {
		name += "-app"
	}
	return cmp.Or(name, "app")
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

func takenPort(err error) int {
	match := takenPortError.FindStringSubmatch(err.Error())
	if match == nil {
		return 0
	}
	port, _ := strconv.Atoi(match[1])
	return port
}

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

// InstallForge reserves one project on the manager. A previous installation is never adopted or overwritten.
func (s *InstallerService) InstallForge(ctx context.Context, actor types.Actor, in types.ForgeSetup) (types.InstallJob, error) {
	used, err := s.inUse(ctx)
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
		ID: uuid.New().String(), ProjectName: forge.Project, State: statePreparing, UpdatedAt: time.Now(),
		URL: address, Ports: []types.InstallPort{{Host: port, Container: 3000, Service: "forgejo"}},
	}
	installing := &job{actor: actor.ID, InstallJob: started}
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
