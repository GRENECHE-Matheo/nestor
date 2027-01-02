package installer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/fs"
	updatertypes "kit.getarcane.app/updater/types"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/installer/children/origin"
	"getarcane.dev/arcane/v3/internal/project"
	registryInternal "getarcane.dev/arcane/v3/internal/registry"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// PrepareRepository says what installing an app from its repository does. What prevents it is part of the answer.
func (s *InstallerService) PrepareRepository(ctx context.Context, request types.RepositoryRequest) (types.RepositoryPlan, error) {
	plan := types.RepositoryPlan{
		InstallPlan: types.InstallPlan{
			Settings: []types.InstallSetting{}, Questions: []types.InstallQuestion{}, Ports: []types.InstallPort{}, Filled: []string{}, Installed: []string{},
		},
		Repository: types.RepositorySource{Files: []string{}, Built: []string{}, Risks: []types.RepositoryRisk{}},
	}
	// A repository that cannot be read may need an access, which is saved for its address.
	if address, addressErr := origin.ParseAddress(request.Address); addressErr == nil {
		plan.Repository.URL, plan.Repository.Page = address.URL, address.Page
	}
	checkout, err := s.origins.Open(ctx, request, "")
	if err != nil {
		return refused(plan, err)
	}
	defer checkout.Close(context.WithoutCancel(ctx))
	plan.Repository = types.RepositorySource{ //exhaustruct:enforce
		Commit:  checkout.Commit,
		URL:     checkout.Address.URL,
		Page:    checkout.Address.Page,
		Branch:  checkout.Branch,
		File:    request.File,
		Files:   checkout.Files,
		Built:   []string{},
		Risks:   []types.RepositoryRisk{},
		Private: checkout.Private,
	}
	app, err := checkout.App(ctx, request.File, nil)
	if err != nil {
		return refused(plan, err)
	}
	plan.Repository.File, plan.Repository.Built, plan.Repository.Risks = app.File, orEmpty(app.Built), orEmpty(app.Risks)

	used, err := s.inUse(ctx, "")
	if err != nil {
		return types.RepositoryPlan{}, err
	}
	base := notNestor(app.Name)
	f := newFillerFor(base, request.InstallContext, nil, used)
	f.careful = true
	filled, err := f.fill(app.Compose, app.Env)
	if err != nil {
		return types.RepositoryPlan{}, common.Classify(common.ErrValidation, err)
	}
	installed, err := s.installedFrom(ctx, checkout.Address, app.File, base, used)
	if err != nil {
		return types.RepositoryPlan{}, err
	}
	plan.InstallPlan = types.InstallPlan{ //exhaustruct:enforce
		Account:   f.account(),
		Base:      base,
		Settings:  f.settings(),
		IconURL:   "",
		Name:      checkout.Address.Name,
		Project:   freeName(base, used),
		URL:       filled.url,
		Questions: slices.Concat([]types.InstallQuestion{}, app.Questions, filled.questions),
		Ports:     orEmpty(filled.ports),
		Filled:    orEmpty(filled.filled),
		Installed: installed,
	}
	return plan, nil
}

// refused tells what prevents an install as part of its plan. Anything else is an error of Nestor.
func refused(plan types.RepositoryPlan, err error) (types.RepositoryPlan, error) {
	var obstacle *types.FieldError
	if !errors.As(err, &obstacle) {
		return types.RepositoryPlan{}, err
	}
	plan.Obstacle, plan.Reason = types.RepositoryObstacle(obstacle.Field), obstacle.Err.Error()
	return plan, nil
}

// InstallRepository starts installing an app from its repository, at the commit that the person was shown.
func (s *InstallerService) InstallRepository(ctx context.Context, actor types.Actor, input types.RepositoryInstall) (types.InstallJob, error) {
	address, err := origin.ParseAddress(input.Address)
	if err != nil {
		return types.InstallJob{}, common.Classify(common.ErrValidation, err)
	}
	if input.File == "" {
		return types.InstallJob{}, common.Classify(common.ErrValidation, errors.New("the file that tells how the app runs is missing"))
	}
	base := notNestor(origin.Name(address, input.File))
	used, err := s.inUse(ctx, "")
	if err != nil {
		return types.InstallJob{}, err
	}
	err = s.mayInstall(ctx, address, input, base, used)
	if err != nil {
		return types.InstallJob{}, err
	}
	installing, snapshot := s.begin(actor, types.InstallJob{Name: address.Name, State: statePreparing})
	go func() {
		background := context.WithoutCancel(ctx)
		if installErr := s.installFrom(background, actor, installing, input, base); installErr != nil {
			s.fail(background, installing, installErr)
		}
	}()
	return snapshot, nil
}

func (s *InstallerService) installFrom(ctx context.Context, actor types.Actor, installing *job, input types.RepositoryInstall, base string) error {
	checkout, err := s.origins.Open(ctx, input.RepositoryRequest, input.Commit)
	if err != nil {
		return err
	}
	defer checkout.Close(ctx)
	app, err := checkout.App(ctx, input.File, input.Answers)
	if err != nil {
		return err
	}
	created, f, filled, err := s.createFrom(ctx, actor, checkout, app, input, base)
	if err != nil {
		return err
	}
	// Its images are known before they are built: they leave with the app, even if it never starts.
	mark, _ := origin.ReadMark(filled.compose)
	err = s.remember(ctx, created.ID, checkout.Commit, origin.Images(filled.compose, mark, checkout.Commit.Hash))
	if err != nil {
		return err
	}
	s.update(installing, func() {
		installing.ProjectID, installing.ProjectName, installing.State = created.ID, created.Name, stateStarting
		if len(app.Built) > 0 {
			installing.State = stateBuilding
		}
	})
	if len(app.Built) > 0 {
		err = buildUnstuck(ctx, installing.tail, func(ctx context.Context) error {
			return s.projects.BuildProjectServices(ctx, created.ID, types.ProjectBuildOptions{}, installing.tail, &actor)
		})
		if err != nil {
			// Nothing of this app ever ran: what is left of it would only be in the way of the next try.
			removeErr := s.projects.DestroyProject(ctx, created.ID, types.ProjectDestroyOptions{RemoveFiles: true, RemoveVolumes: true}, actor)
			s.update(installing, func() { installing.ProjectID, installing.ProjectName = "", "" })
			return errors.Join(fmt.Errorf("build the app: %w", err), removeErr)
		}
		s.update(installing, func() { installing.State = stateStarting })
	}
	if filled, err = s.deploy(ctx, actor, created, f, filled); err != nil {
		return err
	}
	err = s.steady(ctx, installing, created)
	if err != nil {
		return err
	}
	s.show(ctx, installing, filled)
	s.update(installing, func() { installing.State, installing.Credentials = stateDone, filled.credentials })
	return nil
}

// show gives the address of an app that was just started, once its page answers.
func (s *InstallerService) show(ctx context.Context, installing *job, app *filledApp) {
	silent := false
	if app.url != "" {
		s.update(installing, func() { installing.State = stateChecking })
		silent = !s.answers(ctx, app.url)
	}
	s.update(installing, func() {
		installing.Ports, installing.Silent = app.ports, silent
		if !silent {
			installing.URL = app.url
		}
	})
}

// installedFrom names the apps on the server that are installs of the app of a repository, whatever their owner calls them now.
func (s *InstallerService) installedFrom(ctx context.Context, address origin.Address, file, base string, used inUse) ([]string, error) {
	found, err := s.copies(ctx, base, used)
	if err != nil {
		return nil, err
	}
	listed, err := s.projects.ListAllProjects(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range listed {
		if slices.Contains(found, item.Name) {
			continue
		}
		app, readErr := s.installed(ctx, item.ID)
		if readErr != nil {
			// It came from elsewhere, is a copy on trial, or lost its files: none is the app to update.
			continue
		}
		if strings.EqualFold(app.mark.Repository, address.URL) && app.mark.File == file {
			found = append(found, item.Name)
		}
	}
	return found, nil
}

// mayInstall refuses to install an app that is on the server already, unless another copy of it is asked for.
func (s *InstallerService) mayInstall(ctx context.Context, address origin.Address, input types.RepositoryInstall, base string, used inUse) error {
	if input.AnotherCopy {
		return nil
	}
	found, err := s.installedFrom(ctx, address, input.File, base, used)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return common.Classify(common.ErrConflict, errInstalled)
	}
	return nil
}

// createFrom makes the project of an app from its repository, under a free name that its images take too.
func (s *InstallerService) createFrom(
	ctx context.Context, actor types.Actor, checkout *origin.Checkout, app origin.App, input types.RepositoryInstall, base string,
) (*project.Project, *filler, *filledApp, error) {
	// Two installs asked for together must not make two apps: the second one finds what the first one made.
	s.creating.Lock()
	defer s.creating.Unlock()
	used, err := s.inUse(ctx, "")
	if err != nil {
		return nil, nil, nil, err
	}
	err = s.mayInstall(ctx, checkout.Address, input, base, used)
	if err != nil {
		return nil, nil, nil, err
	}
	var f *filler
	var filled *filledApp
	created, err := s.createNamed(ctx, actor, base, used, func(name string) (*filledApp, error) {
		f = newFillerFor(base, input.InstallContext, input.Answers, used)
		f.careful, f.requested = true, input.Ports
		var fillErr error
		if filled, fillErr = f.fill(origin.Rename(app.Compose, app.Name, name), app.Env); fillErr != nil {
			return nil, common.Classify(common.ErrValidation, fillErr)
		}
		return filled, unanswered(slices.Concat(app.Questions, filled.questions), input.Answers)
	}, func(ctx context.Context, dir string) error { return checkout.Write(ctx, app, dir) })
	return created, f, filled, err
}

// createNamed makes the project of an app that brings its own files, under the first free name: base, else base-2 and so on.
func (s *InstallerService) createNamed(
	ctx context.Context, actor types.Actor, base string, used inUse,
	fill func(name string) (*filledApp, error), write func(ctx context.Context, dir string) error,
) (*project.Project, error) {
	for n := 1; n <= nameTries; n++ {
		name := base
		if n > 1 {
			name = base + "-" + strconv.Itoa(n)
		}
		if used.projects[name] {
			continue
		}
		filled, err := fill(name)
		if err != nil {
			return nil, err
		}
		created, err := s.projects.CreateProject(ctx, project.CreateProjectOptions{
			Name:      name,
			ExactName: true,
			Actor:     actor,
			Restore: func(ctx context.Context, dir string) error {
				if writeErr := write(ctx, dir); writeErr != nil {
					return writeErr
				}
				target := acfs.Root{Path: dir}
				if writeErr := target.Write(ctx, "/"+projects.DefaultComposeFileName, []byte(filled.compose), acfs.WriteOptions{Mode: fs.FilePerm}); writeErr != nil {
					return writeErr
				}
				return target.Write(ctx, "/"+projects.EffectiveEnvFileName, []byte(filled.env), acfs.WriteOptions{Mode: fs.FilePerm})
			},
		})
		if errors.Is(err, projects.ErrProjectDirExists) || errors.Is(err, common.ErrProjectWorkspaceConflict) || errors.Is(err, common.ErrConflict) {
			continue
		}
		return created, err
	}
	return nil, fmt.Errorf("no free name for the project %s", base)
}

// unanswered refuses to go on without the answers that an app needs.
func unanswered(questions []types.InstallQuestion, answers map[string]string) error {
	var missing []string
	for _, question := range questions {
		answer := strings.TrimSpace(answers[question.Key])
		if question.Required && answer == "" || question.Kind == "terms" && answer != "true" {
			missing = append(missing, question.Key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return common.Classify(common.ErrValidation, fmt.Errorf("%w: %s", errMissingAnswers, strings.Join(missing, ", ")))
}

// published tells whether an image can be downloaded for this server. In doubt, the app is built from its code.
func (s *InstallerService) published(ctx context.Context, image string) bool {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return false
	}
	platform, err := registryInternal.ImagePlatform(ctx, cli, updatertypes.TagCandidate{CurrentRef: image})
	if err != nil {
		return false
	}
	found, err := s.registries.HasImagePlatform(ctx, image, platform, nil)
	return err == nil && found
}
