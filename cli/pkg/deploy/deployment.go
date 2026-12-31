package deploy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"getarcane.dev/cli/v3/internal/client"
	"getarcane.dev/cli/v3/internal/cmdutil"
	"getarcane.dev/cli/v3/internal/output"
	clitypes "getarcane.dev/cli/v3/internal/types"
	"getarcane.dev/types/v3"
)

type (
	deployment struct {
		cmd      *cobra.Command
		client   *client.Client
		address  string
		warnings []string
		options  options
		// told is whether the outcome was printed already.
		told bool
	}

	// installedApp is an app of the server that came from a repository.
	installedApp struct {
		origin types.ProjectOrigin
		types.Project
	}
)

const (
	exitMissing  = 3
	exitRefused  = 4
	exitFailed   = 5
	exitUnderway = 6
)

var (
	commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

	errNoApp = errors.New("no app has this name")

	riskText = map[types.RepositoryRisk]string{
		types.RepositoryRiskDocker:     "it controls the containers of the server, and with them all of it",
		types.RepositoryRiskPrivileged: "it is not kept apart from the server",
		types.RepositoryRiskNetwork:    "it uses the network of the server directly",
		types.RepositoryRiskFolders:    "it uses folders of the server that are not its own",
	}
)

func (d *deployment) start(ctx context.Context) error {
	if d.options.commit != "" && !commitHash.MatchString(d.options.commit) {
		return errors.New("--commit needs the full hash of the version: 40 characters, as « nestor deploy versions » shows it")
	}
	answers, err := readSettings(d.options.settings)
	if err != nil {
		return err
	}
	ports, err := readPorts(d.options.ports)
	if err != nil {
		return err
	}
	if d.options.app != "" {
		project, findErr := findApp(ctx, d.client, d.options.app)
		if findErr != nil {
			return findErr
		}
		app, originErr := d.withOrigin(ctx, project)
		if originErr != nil {
			return originErr
		}
		if app.origin.URL == "" {
			return cmdutil.WithExitCode(exitRefused, fmt.Errorf("%s did not come from a repository", project.Name))
		}
		return d.update(ctx, app, answers)
	}

	request := types.RepositoryRequest{InstallContext: d.person(), Address: d.address, Branch: d.options.branch, File: d.options.file}
	planned, err := d.client.PostJSON[types.RepositoryPlan](ctx, clitypes.InstallRepositoryPlan(), request)
	if err != nil {
		return fmt.Errorf("failed to read the repository: %w", err)
	}
	plan := planned.Data
	if plan.Obstacle != "" {
		return cmdutil.WithExitCode(exitRefused, d.obstacle(plan))
	}
	if !d.options.another {
		app, found, findErr := d.sameRepository(ctx, plan)
		if findErr != nil {
			return findErr
		}
		if found {
			return d.update(ctx, app, answers)
		}
	}
	if d.options.commit != "" {
		return errors.New("--commit is for an app that is installed already; a new one starts with the newest version of its branch")
	}
	return d.install(ctx, request, plan, answers, ports)
}

func (d *deployment) install(
	ctx context.Context, request types.RepositoryRequest, plan types.RepositoryPlan, answers map[string]string, ports map[string]int,
) error {
	ports, err := chosenPorts(plan.Ports, ports)
	if err != nil {
		return err
	}
	group, err := d.findGroup(ctx, "")
	if err != nil {
		return err
	}
	err = missing(plan.Questions, answers)
	if err != nil {
		return err
	}
	err = d.agree(plan.Name, plan.Repository.Risks)
	if err != nil {
		return err
	}
	for key := range answers {
		if !slices.Contains(plan.Filled, key) && !slices.ContainsFunc(plan.Questions, func(question types.InstallQuestion) bool { return question.Key == key }) &&
			!slices.ContainsFunc(plan.Settings, func(setting types.InstallSetting) bool { return setting.Key == key }) {
			d.warn("%s is not among the settings that the app lists: check its name", key)
		}
	}
	request.File = plan.Repository.File
	request.Branch = plan.Repository.Branch
	return d.follow(ctx, outcome{Action: actionInstall, App: plan.Name, Commit: plan.Repository.Commit.Hash}, group, clitypes.InstallRepositories(), types.RepositoryInstall{
		RepositoryRequest: request, Commit: plan.Repository.Commit.Hash, Ports: ports, Answers: answers, AnotherCopy: d.options.another,
	})
}

func (d *deployment) update(ctx context.Context, app installedApp, answers map[string]string) error {
	if d.options.file != "" && d.options.file != app.origin.File {
		return cmdutil.WithExitCode(exitMissing, fmt.Errorf("%s was installed with %s, not with %s: use --new for another copy", app.Name, app.origin.File, d.options.file))
	}
	group, err := d.findGroup(ctx, app.ID)
	if err != nil {
		return err
	}
	if app.origin.Job != "" {
		return fmt.Errorf("%s is changing version already", app.Name)
	}
	commit := d.options.commit
	if commit == "" {
		if app.origin.Error != "" {
			return cmdutil.WithExitCode(exitRefused, fmt.Errorf("the repository of %s cannot be read: %s", app.Name, app.origin.Error))
		}
		commit = app.origin.Latest
	}
	previewed, err := d.client.PostJSON[types.OriginChange](ctx, clitypes.InstallOriginVersion(app.ID, commit), types.InstallPrepareInput{InstallContext: d.person()})
	if status, ok := errors.AsType[*client.StatusError](err); ok && (status.StatusCode == http.StatusBadRequest || status.StatusCode == http.StatusUnprocessableEntity) {
		return cmdutil.WithExitCode(exitRefused, fmt.Errorf("%s cannot run this version: %w", app.Name, err))
	}
	if err != nil {
		return fmt.Errorf("failed to read the version: %w", err)
	}
	if missingErr := missing(previewed.Data.Questions, answers); missingErr != nil {
		return missingErr
	}
	if agreeErr := d.agree(app.Name, previewed.Data.Risks); agreeErr != nil {
		return agreeErr
	}
	for key := range answers {
		if !slices.ContainsFunc(previewed.Data.Questions, func(question types.InstallQuestion) bool { return question.Key == key }) {
			d.warn("%s was installed already, and keeps the settings it has: --set %s is only for one that it lacks", app.Name, key)
		}
	}
	if len(d.options.ports) > 0 {
		d.warn("%s was installed already, and keeps its ports: they are changed in Nestor", app.Name)
	}
	result := outcome{Action: actionUpdate, App: app.Name, ProjectID: app.ID, Commit: commit, From: app.origin.Current.Hash}
	return d.follow(ctx, result, group, clitypes.InstallOrigin(app.ID), types.MoveOrigin{InstallContext: d.person(), Commit: commit, Answers: answers, IfNeeded: true})
}

// person tells the server how it is reached: the address of the app is made with it.
func (d *deployment) person() types.InstallContext {
	return types.InstallContext{Host: d.client.Hostname()}
}

// sameRepository finds the installed app that came from the same repository, so that deploying again updates it.
func (d *deployment) sameRepository(ctx context.Context, plan types.RepositoryPlan) (installedApp, bool, error) {
	var found []installedApp
	for _, name := range plan.Installed {
		project, err := findApp(ctx, d.client, name)
		if errors.Is(err, errNoApp) {
			// Its containers run without Nestor.
			continue
		}
		if err != nil {
			return installedApp{}, false, err
		}
		app, err := d.withOrigin(ctx, project)
		if err != nil {
			return installedApp{}, false, err
		}
		if sameAddress(app.origin.URL, plan.Repository.URL) && app.origin.Branch == plan.Repository.Branch {
			found = append(found, app)
		}
	}
	switch {
	case len(found) == 1:
		return found[0], true, nil
	case len(found) > 1:
		names := make([]string, 0, len(found))
		for _, app := range found {
			names = append(names, app.Name)
		}
		return installedApp{}, false, cmdutil.WithExitCode(exitMissing,
			fmt.Errorf("several apps come from this repository: choose with --app (%s), or --new for another one", strings.Join(names, ", ")))
	case len(plan.Installed) > 0:
		return installedApp{}, false, cmdutil.WithExitCode(exitMissing,
			fmt.Errorf("%s is on the server already, and does not follow this branch of this repository: use --new for another copy", strings.Join(plan.Installed, ", ")))
	default:
		return installedApp{}, false, nil
	}
}

func (d *deployment) withOrigin(ctx context.Context, project types.Project) (installedApp, error) {
	origin, err := d.client.GetJSON[types.ProjectOrigin](ctx, clitypes.InstallOrigin(project.ID)+"?refresh=true")
	if err != nil {
		return installedApp{}, fmt.Errorf("failed to read where %s comes from: %w", project.Name, err)
	}
	return installedApp{Project: project, origin: origin.Data}, nil
}

// findGroup finds the group to put an app in, and makes sure before anything starts that it can go there.
func (d *deployment) findGroup(ctx context.Context, projectID string) (*types.HostingGroup, error) {
	if d.options.group == "" {
		return nil, nil
	}
	listed, err := d.client.GetJSON[[]types.HostingGroup](ctx, clitypes.ProjectHostingGroups(server))
	if err != nil {
		return nil, fmt.Errorf("failed to read the groups: %w", err)
	}
	index := slices.IndexFunc(listed.Data, func(group types.HostingGroup) bool {
		return group.ID == d.options.group || strings.EqualFold(group.Name, d.options.group)
	})
	if index < 0 {
		names := make([]string, 0, len(listed.Data))
		for _, group := range listed.Data {
			names = append(names, group.Name)
		}
		return nil, cmdutil.WithExitCode(exitMissing, fmt.Errorf("no group is called %q (%s)", d.options.group, cmp.Or(strings.Join(names, ", "), "there is none yet")))
	}
	group := listed.Data[index]
	if group.CPUNano == 0 {
		return nil, cmdutil.WithExitCode(exitMissing, fmt.Errorf("the group %s has no share of the server yet: give it one in Nestor first", group.Name))
	}
	current := slices.IndexFunc(listed.Data, func(group types.HostingGroup) bool {
		return slices.ContainsFunc(group.Apps, func(app types.HostingGroupApp) bool { return app.ProjectID == projectID })
	})
	if projectID != "" && current >= 0 && current != index {
		return nil, cmdutil.WithExitCode(exitMissing, fmt.Errorf("the app is in the group %s already: move it in Nestor, or leave --group out", listed.Data[current].Name))
	}
	return &group, nil
}

// agree asks before an app gets more than its own data and ports.
func (d *deployment) agree(name string, risks []types.RepositoryRisk) error {
	if len(risks) == 0 {
		return nil
	}
	reasons := make([]string, 0, len(risks))
	for _, risk := range risks {
		reasons = append(reasons, cmp.Or(riskText[risk], string(risk)))
	}
	confirmed, err := cmdutil.ConfirmOrCancel(d.cmd, cmdutil.ConfirmOptions{Label: fmt.Sprintf("%s asks for more than usual: %s. Go on?", name, strings.Join(reasons, "; "))})
	if err != nil {
		return cmdutil.WithExitCode(exitMissing, err)
	}
	if !confirmed {
		return cmdutil.WithExitCode(exitMissing, errors.New("nothing was changed"))
	}
	return nil
}

func findApp(ctx context.Context, c *client.Client, name string) (types.Project, error) {
	listed, err := c.DoJSON[types.Paginated[types.Project]](ctx, http.MethodGet, clitypes.Projects(server)+"?limit=-1&search="+url.QueryEscape(name), nil)
	if err != nil {
		return types.Project{}, fmt.Errorf("failed to list the apps: %w", err)
	}
	index := slices.IndexFunc(listed.Data, func(project types.Project) bool { return project.ID == name || strings.EqualFold(project.Name, name) })
	if index < 0 {
		return types.Project{}, fmt.Errorf("%w: %s", errNoApp, name)
	}
	return listed.Data[index], nil
}

// sameAddress tells whether two addresses lead to the same repository.
func sameAddress(address, other string) bool {
	bare := func(address string) string { return strings.TrimSuffix(strings.TrimRight(address, "/"), ".git") }
	return strings.EqualFold(bare(address), bare(other))
}

// warn tells what the person should know although the deployment goes on.
func (d *deployment) warn(format string, args ...any) {
	d.warnings = append(d.warnings, fmt.Sprintf(format, args...))
	output.Warning(format, args...)
}

func missing(questions []types.InstallQuestion, answers map[string]string) error {
	var lines []string
	for _, question := range questions {
		if question.Required && question.Default == "" && strings.TrimSpace(answers[question.Key]) == "" {
			lines = append(lines, "--set "+question.Key+"=<"+question.Kind+">")
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return cmdutil.WithExitCode(exitMissing, fmt.Errorf("the app needs %s", strings.Join(lines, " ")))
}

func (d *deployment) obstacle(plan types.RepositoryPlan) error {
	switch plan.Obstacle {
	case types.RepositoryObstacleAccess:
		return fmt.Errorf("this repository cannot be read. Check its address; if it is private, save an access to it with « nestor repos create » or in Nestor: %s", plan.Reason)
	case types.RepositoryObstacleNothing:
		if d.options.file != "" {
			return fmt.Errorf("%s is not a Compose file or a Dockerfile of this repository (it has %s)", d.options.file, cmp.Or(strings.Join(plan.Repository.Files, ", "), "none"))
		}
		return errors.New("this repository has neither a Compose file nor a Dockerfile: Nestor cannot tell how its app runs")
	default:
		return fmt.Errorf("this repository cannot be installed: %s", plan.Reason)
	}
}

// readSettings reads KEY=VALUE, or KEY alone for the value of the environment: a secret then stays out of the history of the shell.
func readSettings(given []string) (map[string]string, error) {
	answers := map[string]string{}
	for _, setting := range given {
		key, value, found := strings.Cut(setting, "=")
		if key == "" {
			return nil, fmt.Errorf("--set %q has no name: write KEY=VALUE", setting)
		}
		if !found {
			if value, found = os.LookupEnv(key); !found {
				return nil, fmt.Errorf("--set %s has no value, and the environment has none either", key)
			}
		}
		answers[key] = value
	}
	return answers, nil
}

// chosenPorts names the ports as the server does, by service. One that the app does not have is refused rather than forgotten.
func chosenPorts(known []types.InstallPort, asked map[string]int) (map[string]int, error) {
	chosen := map[string]int{}
	names := make([]string, 0, len(known))
	for _, port := range known {
		names = append(names, port.Service+":"+strconv.Itoa(port.Container))
	}
	for key, host := range asked {
		matching := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name != key && !strings.HasSuffix(name, ":"+key) })
		if len(matching) == 0 {
			return nil, fmt.Errorf("the app has no port %s (it has %s)", key, cmp.Or(strings.Join(names, ", "), "none"))
		}
		// Those that --port names with their service are not the ones meant by the number alone.
		matching = slices.DeleteFunc(matching, func(name string) bool { return name != key && asked[name] != 0 })
		if len(matching) > 1 {
			return nil, fmt.Errorf("several services have the port %s: name the one you mean (%s)", key, strings.Join(matching, ", "))
		}
		for _, name := range matching {
			chosen[name] = host
		}
	}
	return chosen, nil
}

// readPorts reads [SERVICE:]PORT_OF_THE_APP=PORT.
func readPorts(given []string) (map[string]int, error) {
	ports := map[string]int{}
	for _, port := range given {
		inside, outside, found := strings.Cut(port, "=")
		host, err := strconv.ParseUint(outside, 10, 16)
		if !found || err != nil || host == 0 {
			return nil, fmt.Errorf("--port %q is not understood: write [SERVICE:]PORT_OF_THE_APP=PORT, such as web:80=8080", port)
		}
		ports[inside] = int(host)
	}
	return ports, nil
}
