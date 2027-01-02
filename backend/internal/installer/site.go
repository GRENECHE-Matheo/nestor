package installer

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	mobyClient "github.com/moby/moby/client"
	"golang.org/x/text/unicode/norm"

	kit "kit.getarcane.app"
	"kit.getarcane.app/acfs"
	"kit.getarcane.app/fs"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/installer/children/site"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// siteChange is a change of version of a site, from what its file says to what it will say.
type siteChange struct {
	app *project.Project
	// unpacked is the folder beside the project where a new version waits.
	unpacked string
	from, to site.Mark
}

const (
	// siteProject starts the names of the projects of websites, which may bear the name of an app of the catalogue.
	siteProject = "site-"
	maxSiteBase = 40
	// siteVersion names the folder of a version after the moment it came.
	siteVersion = "20060102-150405"
)

var (
	errNoSite     = common.Classify(common.ErrNotFound, errors.New("this app is not a website dropped on Nestor"))
	errFirstSite  = common.Classify(common.ErrConflict, errors.New("this site has no version to go back to"))
	errSiteNaming = common.Classify(common.ErrValidation, errors.New("a site needs a name"))
)

// PlanSite finds the website in an archive, which stays there to be installed. What prevents it is part of the answer.
func (s *InstallerService) PlanSite(ctx context.Context, uploadID string) (types.SitePlan, error) {
	archive, session, done, err := s.uploads.Look(ctx, types.UploadKindSiteArchive, uploadID)
	if err != nil {
		return types.SitePlan{}, err
	}
	defer done()
	found, err := site.Open(archive, session.Size)
	if why, refused := errors.AsType[*types.FieldError](err); refused {
		return types.SitePlan{Obstacle: types.SiteObstacle(why.Field)}, nil
	}
	if err != nil {
		return types.SitePlan{}, err
	}
	return found.SitePlan, nil
}

// InstallSite starts showing a website on the home network.
func (s *InstallerService) InstallSite(ctx context.Context, actor types.Actor, input types.SiteInput) (types.InstallJob, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || !utf8.ValidString(input.Name) || strings.ContainsFunc(input.Name, unicode.IsControl) {
		return types.InstallJob{}, errSiteNaming
	}
	if _, err := s.uploads.GetSession(ctx, types.UploadKindSiteArchive, input.UploadID); err != nil {
		return types.InstallJob{}, err
	}
	installing, snapshot := s.begin(actor, types.InstallJob{Name: input.Name, State: statePreparing, Site: true})
	go func() {
		background := context.WithoutCancel(ctx)
		if err := s.showSite(background, actor, installing, input); err != nil {
			s.fail(background, installing, err)
		}
	}()
	return snapshot, nil
}

func (s *InstallerService) showSite(ctx context.Context, actor types.Actor, installing *job, input types.SiteInput) error {
	found, done, err := s.openSite(ctx, input.UploadID)
	if err != nil {
		return err
	}
	defer done()
	version := time.Now().UTC().Format(siteVersion)
	compose, err := site.Compose(site.Mark{Name: input.Name, Current: version, Before: ""})
	if err != nil {
		return err
	}
	used, err := s.inUse(ctx, "")
	if err != nil {
		return err
	}
	f := newFillerFor(siteProject, input.InstallContext, nil, used)
	filled, err := f.fill(compose, "")
	if err != nil {
		return common.Classify(common.ErrValidation, err)
	}
	created, err := s.createNamed(ctx, actor, siteBase(input.Name), used,
		func(string) (*filledApp, error) { return filled, nil },
		func(ctx context.Context, dir string) error { return putSite(ctx, found, dir, version) },
	)
	if err != nil {
		return err
	}
	s.update(installing, func() {
		installing.State, installing.ProjectID, installing.ProjectName = stateStarting, created.ID, created.Name
	})
	filled, err = s.deploy(ctx, actor, created, f, filled)
	if err == nil {
		err = s.steady(ctx, installing, created)
	}
	if err != nil {
		// A site that nobody saw would only be in the way of the next try.
		removeErr := s.projects.DestroyProject(ctx, created.ID, types.ProjectDestroyOptions{RemoveFiles: true, RemoveVolumes: true}, actor)
		s.update(installing, func() { installing.ProjectID, installing.ProjectName = "", "" })
		return errors.Join(err, removeErr)
	}
	s.show(ctx, installing, filled)
	s.update(installing, func() { installing.State = stateDone })
	return nil
}

// openSite takes an uploaded website. It is gone once the returned function is called.
func (s *InstallerService) openSite(ctx context.Context, uploadID string) (*site.Site, func(), error) {
	archive, session, done, err := s.uploads.Consume(ctx, types.UploadKindSiteArchive, uploadID)
	if err != nil {
		return nil, nil, err
	}
	found, err := site.Open(archive, session.Size)
	if err != nil {
		done()
		return nil, nil, common.Classify(common.ErrValidation, err)
	}
	return found, done, nil
}

// putSite writes a version of a site in a folder, when the server has room for it.
func putSite(ctx context.Context, found *site.Site, dir, version string) error {
	budget, _, err := projects.FreeSpaceBudget(ctx, dir)
	if err != nil {
		return fmt.Errorf("check the free space for the site: %w", err)
	}
	if found.Size > budget {
		return common.Classify(common.ErrInsufficientStorage, errors.New("no space left on the server for this site"))
	}
	target, folder := acfs.Root{Path: dir}, "/"+site.Versions+"/"+version
	if err = target.MkdirAll(ctx, folder, fs.DirPerm); err != nil {
		return fmt.Errorf("make the folder of the site: %w", err)
	}
	return found.Write(ctx, target, folder)
}

// siteBase names the project of a site after it: « Été à la mer » gives site-ete-a-la-mer.
func siteBase(name string) string {
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKD.String(name))
	words := strings.Trim(projectChars.ReplaceAllString(plain, "-"), "-")
	return siteProject + cmp.Or(strings.Trim(words[:min(len(words), maxSiteBase)], "-"), "web")
}

// ReplaceSite starts showing another version of a site. The one shown until then stays on the server.
func (s *InstallerService) ReplaceSite(ctx context.Context, actor types.Actor, projectID string, input types.SiteChange) (types.InstallJob, error) {
	if _, err := s.uploads.GetSession(ctx, types.UploadKindSiteArchive, input.UploadID); err != nil {
		return types.InstallJob{}, err
	}
	return s.changeSite(ctx, actor, projectID, input)
}

// TakeSiteBack starts showing the version of a site that came before.
func (s *InstallerService) TakeSiteBack(ctx context.Context, actor types.Actor, projectID string, person types.InstallContext) (types.InstallJob, error) {
	return s.changeSite(ctx, actor, projectID, types.SiteChange{InstallContext: person})
}

func (s *InstallerService) changeSite(ctx context.Context, actor types.Actor, projectID string, input types.SiteChange) (types.InstallJob, error) {
	app, mark, err := s.siteOf(ctx, projectID)
	if err != nil {
		return types.InstallJob{}, err
	}
	if input.UploadID == "" && mark.Before == "" {
		return types.InstallJob{}, errFirstSite
	}
	job, err := s.startChange(ctx, actor, types.InstallJob{
		Name: mark.Name, State: statePreparing, ProjectID: projectID, ProjectName: app.Name, Site: true, Moving: true,
	}, false, func(ctx context.Context, moving *job) error {
		changeErr := s.turnSite(ctx, actor, moving, app, mark, input)
		s.dropOldSites(ctx, projectID)
		return changeErr
	})
	return job.job, err
}

// siteOf reads the project of a site and its versions.
func (s *InstallerService) siteOf(ctx context.Context, projectID string) (*project.Project, site.Mark, error) {
	app, err := s.projects.GetProjectFromDatabaseByID(ctx, projectID)
	if err != nil {
		return nil, site.Mark{}, err
	}
	compose, _, err := projects.ReadProjectFiles(ctx, app.Path, "")
	if err != nil {
		return nil, site.Mark{}, fmt.Errorf("read the files of the site: %w", err)
	}
	mark, marked := site.ReadMark(compose)
	if !marked || kit.FromPtr(app.GitOpsManagedBy) != "" {
		return nil, site.Mark{}, errNoSite
	}
	onTrial, err := s.projects.OnTrial(ctx, projectID)
	if err != nil {
		return nil, site.Mark{}, err
	}
	if onTrial {
		return nil, site.Mark{}, errOnTrial
	}
	return app, mark, nil
}

// turnSite shows the version that was uploaded, or else the one that came before. The site goes back to the version it had when
// the other one does not start.
func (s *InstallerService) turnSite(ctx context.Context, actor types.Actor, moving *job, app *project.Project, written site.Mark, input types.SiteChange) error {
	shown, err := s.shownSite(ctx, app, written)
	if err != nil {
		return err
	}
	change := siteChange{app: app, from: written, to: site.Mark{Name: written.Name, Current: written.Before, Before: shown.Current}}
	if input.UploadID != "" {
		change.to.Current = time.Now().UTC().Format(siteVersion)
		done, unpackErr := s.unpackSite(ctx, &change, input.UploadID)
		if unpackErr != nil {
			return unpackErr
		}
		defer done()
	}
	if change.to.Before == change.to.Current {
		change.to.Before = ""
	}
	s.update(moving, func() { moving.State = stateStarting })
	filled, err := s.pointSite(ctx, actor, change, input.InstallContext)
	if err != nil {
		return err
	}
	err = s.start(ctx, actor, moving, app)
	if err == nil {
		s.show(ctx, moving, filled)
		return nil
	}
	slog.WarnContext(ctx, "the new version of a site does not start, going back", "project", app.Name, "error", err)
	words := moving.tail
	// The file goes back first, and needs nothing from Docker.
	backErr := s.projects.RewriteProject(ctx, app.ID, actor, func(compose, env string) (string, string, error) {
		back, moveErr := site.Move(compose, shown)
		return back, env, moveErr
	})
	if backErr == nil {
		backErr = s.start(ctx, actor, moving, app)
	}
	s.update(moving, func() { moving.tail, moving.Restored = words, backErr == nil })
	return errors.Join(err, backErr)
}

// shownSite returns the versions of a site as they are. Its file names one that nobody saw when Nestor stopped between writing
// it and starting the site.
func (s *InstallerService) shownSite(ctx context.Context, app *project.Project, written site.Mark) (site.Mark, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{
			All: true, Filters: make(mobyClient.Filters).Add("label", "com.docker.compose.project="+composeName(app)),
		})
	})
	if err != nil {
		return site.Mark{}, fmt.Errorf("look at the version that the site shows: %w", err)
	}
	for _, container := range listed.Items {
		version := container.Labels[types.SiteLabel]
		if version == "" || version == written.Current {
			continue
		}
		if kept, statErr := (acfs.Root{Path: app.Path}).Exists(ctx, "/"+site.Versions+"/"+version); statErr == nil && kept {
			written.Current = version
			if written.Before == version {
				written.Before = ""
			}
			break
		}
	}
	return written, nil
}

// unpackSite writes the uploaded version beside the project, which keeps its own files until the change. What is left of it goes
// with the returned function.
func (s *InstallerService) unpackSite(ctx context.Context, change *siteChange, uploadID string) (func(), error) {
	found, done, err := s.openSite(ctx, uploadID)
	if err != nil {
		return nil, err
	}
	defer done()
	beside := acfs.Root{Path: filepath.Dir(change.app.Path)}
	change.unpacked, err = beside.MkdirTemp(ctx, "/", projects.RestoreScratchPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("make a folder for the new version: %w", err)
	}
	remove := func() {
		if removeErr := beside.RemoveAll(ctx, change.unpacked); removeErr != nil {
			slog.WarnContext(ctx, "could not remove what was unpacked of a site", "project", change.app.Name, "error", removeErr)
		}
	}
	if err = putSite(ctx, found, filepath.Join(beside.Path, filepath.FromSlash(strings.TrimPrefix(change.unpacked, "/"))), change.to.Current); err != nil {
		remove()
		return nil, err
	}
	return remove, nil
}

// pointSite makes the project of a site show another version, and keeps what its owner changed there.
func (s *InstallerService) pointSite(ctx context.Context, actor types.Actor, change siteChange, person types.InstallContext) (*filledApp, error) {
	used, err := s.inUse(ctx, composeName(change.app))
	if err != nil {
		return nil, err
	}
	var filled *filledApp
	err = s.projects.RewriteProject(ctx, change.app.ID, actor, func(compose, env string) (string, string, error) {
		if mark, _ := site.ReadMark(compose); mark != change.from {
			return "", "", errMoving
		}
		moved, moveErr := site.Move(compose, change.to)
		if moveErr != nil {
			return "", "", common.Classify(common.ErrConflict, moveErr)
		}
		f := newFillerFor(siteProject, person, nil, used)
		f.careful, f.settled = true, settings(moved, env)
		if filled, moveErr = f.fill(moved, env); moveErr != nil {
			return "", "", common.Classify(common.ErrValidation, moveErr)
		}
		return filled.compose, filled.env, change.bring(ctx)
	})
	return filled, err
}

// bring puts the unpacked version among those of the project, while nobody else changes it.
func (c *siteChange) bring(ctx context.Context) error {
	if c.unpacked == "" {
		return nil
	}
	place := "/" + site.Versions + "/" + c.to.Current
	err := acfs.Root{Path: filepath.Dir(c.app.Path)}.Rename(ctx, c.unpacked+place, "/"+filepath.Base(c.app.Path)+place)
	if err != nil {
		return fmt.Errorf("bring the new version of the site: %w", err)
	}
	return nil
}

// dropOldSites removes the versions of a site that it neither shows nor can go back to.
func (s *InstallerService) dropOldSites(ctx context.Context, projectID string) {
	unlock, err := s.projects.LockProject(ctx, "clean site", projectID)
	if err != nil {
		slog.WarnContext(ctx, "could not remove the old versions of a site", "projectId", projectID, "error", err)
		return
	}
	defer unlock()
	app, mark, err := s.siteOf(ctx, projectID)
	if err != nil {
		slog.WarnContext(ctx, "could not look for the old versions of a site", "projectId", projectID, "error", err)
		return
	}
	root := acfs.Root{Path: app.Path}
	entries, err := root.List(ctx, "/"+site.Versions)
	if err != nil {
		slog.WarnContext(ctx, "could not list the versions of a site", "project", app.Name, "error", err)
		return
	}
	for _, entry := range entries {
		if _, foreign := time.Parse(siteVersion, entry.Name); foreign != nil || entry.Name == mark.Current || entry.Name == mark.Before {
			continue
		}
		if err = root.RemoveAll(ctx, "/"+site.Versions+"/"+entry.Name); err != nil {
			slog.WarnContext(ctx, "could not remove an old version of a site", "project", app.Name, "version", entry.Name, "error", err)
		}
	}
}
