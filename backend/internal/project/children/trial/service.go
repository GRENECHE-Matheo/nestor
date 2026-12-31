package trial

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
	"go.yaml.in/yaml/v4"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/refs"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

type (
	// Marks remember the copies being made. One that Nestor was stopped in the middle of would run without an end.
	Marks interface {
		Set(ctx context.Context, key, value string) error
		Delete(ctx context.Context, key string) error
		ListByPrefix(ctx context.Context, prefix string) ([]kv.KVEntry, error)
	}

	Backups interface {
		BackUpNow(ctx context.Context, projectID string, user types.Actor) (string, error)
		BackupSize(ctx context.Context, projectID, backupID string) (int64, error)
		RestoreTo(ctx context.Context, opts types.ProjectBackupRestore) error
	}

	// Room is what the server has left for a copy.
	Room interface {
		RoomForCopy(ctx context.Context, projectID string) error
		GroupCopy(ctx context.Context, copied types.HostingCopy, user types.Actor) (types.HostingGroup, error)
		Copies(ctx context.Context) (map[string]string, error)
	}

	// Copy is a project to create from the backup of another one. Adapt changes its files before it exists.
	Copy struct {
		Adapt     func(ctx context.Context, dir string, manifest types.ProjectManifest) error
		User      types.Actor
		ProjectID string
		BackupID  string
		Name      string
	}

	Dependencies struct {
		Docker        *dockerInternal.DockerClientService
		Backups       Backups
		Room          Room
		Marks         Marks
		Projects      func(ctx context.Context) ([]types.ProjectReference, error)
		Folder        func(ctx context.Context, projectID string) (string, error)
		Project       func(ctx context.Context, projectID string) (types.Project, error)
		RunsArcane    func(ctx context.Context, projectID string) (bool, error)
		SoleDirectory func(ctx context.Context, project types.Project) error
		// Load reads the Compose files of a folder for a project of the given name.
		Load              func(ctx context.Context, dir, name string) (*composeTypes.Project, error)
		ProjectsDirectory func(ctx context.Context) (string, error)
		// HostPath returns where a folder of Nestor is on the server.
		HostPath     func(ctx context.Context, dir string) string
		NameTaken    func(ctx context.Context, name string) (bool, error)
		Server       func(ctx context.Context) (types.ServerUse, error)
		LatestDigest func(ctx context.Context, ref string) (string, error)
		PullImage    func(ctx context.Context, ref string, user types.Actor) error
		LockProject  func(ctx context.Context, op, projectID string) (func(), error)
		Copy         func(ctx context.Context, copied Copy) (string, error)
		Deploy       func(ctx context.Context, projectID string, user types.Actor) error
		Remove       func(ctx context.Context, projectID string, user types.Actor) error
	}

	// Service runs a copy of an app beside it, to try something on without touching the original.
	Service struct {
		deps Dependencies
		// The last copy asked of each app since Nestor started, by project ID.
		copies map[string]types.ProjectTrial
		// run tells the copies this process makes from those of one that was stopped.
		run string
		mu  sync.Mutex
	}
)

const (
	// spareDisk is what a copy leaves free on the server's disk.
	spareDisk = 1 << 30
	// deployTries bounds the starts of a copy that finds its ports taken.
	deployTries = 5
	nameTries   = 50
	// steadyTime is how long the apps of a copy run before it counts as started, and recoveredTime the same for those that
	// had to start again, as many do while their database is not ready. settleTime bounds the wait.
	steadyTime    = 5 * time.Second
	recoveredTime = 20 * time.Second
	settleTime    = 90 * time.Second
	digestMark    = "@sha256:"
	markPrefix    = "trial.copying."
)

// errCopyLeft says that a copy that failed is still on the server.
var errCopyLeft = errors.New("could not remove the copy")

func NewService(deps Dependencies) *Service {
	return &Service{deps: deps, copies: map[string]types.ProjectTrial{}, run: uuid.New().String()}
}

// Check tells whether a copy of an app can run beside it, and how the last one asked for goes.
func (s *Service) Check(ctx context.Context, projectID string) (types.ProjectTrialCheck, error) {
	s.mu.Lock()
	last, asked := s.copies[projectID]
	s.mu.Unlock()
	check := types.ProjectTrialCheck{Obstacle: "", Reason: "", Copy: nil}
	if asked {
		check.Copy = &last
	}
	if asked && last.State == types.TrialRunning {
		return check, nil
	}
	err := s.check(ctx, projectID)
	if obstacle, ok := errors.AsType[*types.FieldError](err); ok {
		check.Obstacle, check.Reason = types.TrialObstacle(obstacle.Field), obstacle.Error()
		return check, nil
	}
	return check, err
}

func (s *Service) check(ctx context.Context, projectID string) error {
	project, err := s.deps.Project(ctx, projectID)
	if err != nil {
		return err
	}
	if project.IsArchived || project.ComposeName == "" {
		return common.Classify(common.ErrValidation, fmt.Errorf("project %s cannot be started, so it cannot be copied", project.Name))
	}
	arcane, err := s.deps.RunsArcane(ctx, projectID)
	if err != nil {
		return err
	}
	if arcane {
		return blocked(types.TrialObstacleUnique, "Nestor itself cannot run twice")
	}
	if soleErr := s.deps.SoleDirectory(ctx, project); errors.Is(soleErr, common.ErrValidation) {
		return blocked(types.TrialObstacleFiles, soleErr.Error())
	}
	directory, err := s.deps.ProjectsDirectory(ctx)
	if err != nil {
		return err
	}
	if _, err = singleFile(ctx, directory, project.Path); err != nil {
		return err
	}
	loaded, err := s.deps.Load(ctx, project.Path, project.ComposeName)
	if err != nil {
		return err
	}
	if copyErr := checkCopyable(loaded); copyErr != nil {
		return copyErr
	}
	return s.deps.Room.RoomForCopy(ctx, projectID)
}

// Start makes a copy of an app with its data, with ports, networks and volumes of its own, in a temporary space. It answers at
// once with the work to do, which can take minutes, and Check tells how it goes. Whatever happens, the original is left as it
// is, and a copy that does not start is removed.
func (s *Service) Start(
	ctx context.Context, projectID string, request types.StartProjectTrial, user types.Actor,
) (types.ProjectTrial, func(ctx context.Context) error, error) {
	if err := s.check(ctx, projectID); err != nil {
		return types.ProjectTrial{}, nil, err
	}
	name, err := s.freeName(ctx, request.Name)
	if err != nil {
		return types.ProjectTrial{}, nil, err
	}
	started := types.ProjectTrial{State: types.TrialRunning, Name: name, ReadOnly: []string{}, Empty: []string{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copies[projectID].State == types.TrialRunning {
		return types.ProjectTrial{}, nil, common.Classify(common.ErrConflict, errors.New("a copy of this app is being made already"))
	}
	s.copies[projectID] = started
	return started, func(ctx context.Context) error {
		made, makeErr := s.make(ctx, projectID, name, request, user)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.copies[projectID] = made
		return makeErr
	}, nil
}

// make makes the copy, and says how it ended.
func (s *Service) make(ctx context.Context, projectID, name string, request types.StartProjectTrial, user types.Actor) (types.ProjectTrial, error) {
	made := types.ProjectTrial{ //exhaustruct:enforce
		State: types.TrialFailed, ProjectID: "", Name: name, GroupID: "", Obstacle: "", Reason: "", ReadOnly: []string{}, Empty: []string{}, Left: false,
	}
	adapted, copyID, groupID, err := s.build(ctx, projectID, name, request, user)
	if err != nil {
		if obstacle, ok := errors.AsType[*types.FieldError](err); ok {
			made.Obstacle = types.TrialObstacle(obstacle.Field)
		}
		made.Reason, made.Left = err.Error(), errors.Is(err, errCopyLeft)
		return made, err
	}
	made.State, made.ProjectID, made.GroupID, made.ReadOnly, made.Empty = types.TrialDone, copyID, groupID, adapted.readOnly, adapted.empty
	return made, nil
}

func (s *Service) build(
	ctx context.Context, projectID, name string, request types.StartProjectTrial, user types.Actor,
) (made *adaptation, copyID, groupID string, err error) {
	backupID := request.BackupID
	if backupID == "" {
		if backupID, err = s.deps.Backups.BackUpNow(ctx, projectID, user); err != nil {
			return nil, "", "", fmt.Errorf("back up the app to copy: %w", err)
		}
	}
	if diskErr := s.checkDisk(ctx, projectID, backupID); diskErr != nil {
		return nil, "", "", diskErr
	}
	// The person may have left, or Nestor may be stopping: a copy that is not finished goes all the same.
	settled := context.WithoutCancel(ctx)
	if err = s.deps.Marks.Set(ctx, markPrefix+name, s.run); err != nil {
		return nil, "", "", fmt.Errorf("record the copy being made: %w", err)
	}
	defer func() {
		// One that is still there is removed later, as if this process had been stopped.
		markErr := s.deps.Marks.Set(settled, markPrefix+name, "")
		if !errors.Is(err, errCopyLeft) {
			markErr = s.deps.Marks.Delete(settled, markPrefix+name)
		}
		if markErr != nil {
			slog.WarnContext(settled, "could not record how a copy ended", "name", name, "error", markErr)
		}
	}()
	copyID, err = s.deps.Copy(ctx, Copy{
		User: user, ProjectID: projectID, BackupID: backupID, Name: name,
		Adapt: func(ctx context.Context, dir string, manifest types.ProjectManifest) error {
			var adaptErr error
			made, adaptErr = s.adapt(ctx, dir, name, backupID, manifest, request.Newest)
			return adaptErr
		},
	})
	if err != nil {
		return nil, "", "", err
	}
	group, err := s.launch(ctx, copyID, projectID, request, made, user)
	if err != nil {
		if removeErr := s.deps.Remove(settled, copyID, user); removeErr != nil {
			err = fmt.Errorf("%w; %w %s: %w", err, errCopyLeft, name, removeErr)
		}
		return nil, "", "", err
	}
	return made, copyID, group.ID, nil
}

// RemoveInterrupted removes the copies that a Nestor stopped since then was making. The person never got them, and they have
// no end.
func (s *Service) RemoveInterrupted(ctx context.Context) error {
	marks, err := s.deps.Marks.ListByPrefix(ctx, markPrefix)
	if err != nil {
		return fmt.Errorf("read which copies were being made: %w", err)
	}
	marks = slices.DeleteFunc(marks, func(mark kv.KVEntry) bool { return mark.Value == s.run })
	if len(marks) == 0 {
		return nil
	}
	references, err := s.deps.Projects(ctx)
	if err != nil {
		return err
	}
	grouped, err := s.deps.Room.Copies(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, mark := range marks {
		name := strings.TrimPrefix(mark.Key, markPrefix)
		index := slices.IndexFunc(references, func(reference types.ProjectReference) bool { return reference.Name == name })
		if index >= 0 && grouped[references[index].ID] == "" {
			copied, copyErr := s.isCopy(ctx, references[index].ID)
			if copyErr == nil && copied {
				copyErr = s.deps.Remove(ctx, references[index].ID, types.SystemUser)
			}
			if copyErr != nil {
				failures = append(failures, fmt.Errorf("remove the unfinished copy %s: %w", name, copyErr))
				continue
			}
		}
		failures = append(failures, s.deps.Marks.Delete(ctx, mark.Key))
	}
	return errors.Join(failures...)
}

// Left returns the copies that still hold to their version, but for those being made.
func (s *Service) Left(ctx context.Context) ([]string, error) {
	marks, err := s.deps.Marks.ListByPrefix(ctx, markPrefix)
	if err != nil {
		return nil, fmt.Errorf("read which copies are being made: %w", err)
	}
	references, err := s.deps.Projects(ctx)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, reference := range references {
		if reference.IsArchived || slices.ContainsFunc(marks, func(mark kv.KVEntry) bool { return mark.Key == markPrefix+reference.Name }) {
			continue
		}
		copied, copyErr := s.isCopy(ctx, reference.ID)
		if copyErr != nil {
			slog.WarnContext(ctx, "could not tell whether an app is a copy", "projectId", reference.ID, "error", copyErr)
		}
		if copied {
			left = append(left, reference.ID)
		}
	}
	return left, nil
}

// isCopy tells whether an app is a copy that nobody decided to keep yet.
func (s *Service) isCopy(ctx context.Context, projectID string) (bool, error) {
	folder, err := s.deps.Folder(ctx, projectID)
	if err != nil {
		return false, err
	}
	content, err := (acfs.Root{Path: folder}).ReadFile(ctx, "/"+overrideName)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return bytes.Contains(content, []byte(types.TrialCopyLabel+":")), nil
}

// launch starts the copy and puts it in a temporary space of its own.
func (s *Service) launch(
	ctx context.Context, copyID, projectID string, request types.StartProjectTrial, made *adaptation, user types.Actor,
) (types.HostingGroup, error) {
	for try := 1; ; try++ {
		err := s.deps.Deploy(ctx, copyID, user)
		if err == nil {
			break
		}
		port := dockerInternal.TakenPort(err)
		if port == 0 || try >= deployTries {
			return types.HostingGroup{}, fmt.Errorf("start the copy: %w", err)
		}
		// Something else than a container listens to it.
		made.taken[port] = true
		created, err := s.deps.Project(ctx, copyID)
		if err != nil {
			return types.HostingGroup{}, err
		}
		if writeErr := made.writeOverride(ctx, created.Path); writeErr != nil {
			return types.HostingGroup{}, writeErr
		}
	}
	if err := s.settle(ctx, copyID); err != nil {
		return types.HostingGroup{}, err
	}
	return s.deps.Room.GroupCopy(ctx, types.HostingCopy{
		GroupName: request.GroupName, ProjectID: copyID, CopyOf: projectID, Days: request.Days,
	}, user)
}

// settle waits for a copy that was just started to keep running, or tells that it keeps stopping.
func (s *Service) settle(ctx context.Context, copyID string) error {
	project, err := s.deps.Project(ctx, copyID)
	if err != nil {
		return err
	}
	cli, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(settleTime); ; {
		unsteady, readErr := unsteadyService(ctx, cli, project.ComposeName)
		if readErr != nil || unsteady == "" {
			return readErr
		}
		if time.Now().After(deadline) {
			return blocked(types.TrialObstacleCrash, "service "+unsteady+" of the copy keeps stopping right after it starts")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// unsteadyService returns a service of a Compose project that has not run for long enough yet, if there is one.
func unsteadyService(ctx context.Context, cli *mobyClient.Client, composeName string) (string, error) {
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
		All: true, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+composeName),
	})
	if err != nil {
		return "", fmt.Errorf("list the containers of the copy: %w", err)
	}
	for _, container := range listed.Items {
		if container.State == mobyContainer.StateCreated {
			continue
		}
		inspected, inspectErr := cli.ContainerInspect(ctx, container.ID, mobyClient.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) {
			continue
		}
		if inspectErr != nil {
			return "", fmt.Errorf("inspect a container of the copy: %w", inspectErr)
		}
		state := inspected.Container.State
		if !state.Running && !state.Restarting {
			// What only had a task to do is over once it is done.
			if state.ExitCode != 0 {
				return docker.ComposeServiceLabel(container.Labels), nil
			}
			continue
		}
		started, parseErr := time.Parse(time.RFC3339Nano, state.StartedAt)
		if parseErr != nil {
			return "", fmt.Errorf("read when a container of the copy started: %w", parseErr)
		}
		wanted := steadyTime
		if inspected.Container.RestartCount > 0 {
			wanted = recoveredTime
		}
		if state.Restarting || time.Since(started) < wanted {
			return docker.ComposeServiceLabel(container.Labels), nil
		}
	}
	return "", nil
}

func (s *Service) freeName(ctx context.Context, wanted string) (string, error) {
	name := wanted
	for number := 2; number <= nameTries; number++ {
		taken, err := s.deps.NameTaken(ctx, name)
		if err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
		name = wanted + "-" + strconv.Itoa(number)
	}
	return "", common.Classify(common.ErrConflict, fmt.Errorf("the name %s is taken", wanted))
}

func (s *Service) checkDisk(ctx context.Context, projectID, backupID string) error {
	size, err := s.deps.Backups.BackupSize(ctx, projectID, backupID)
	if err != nil {
		return err
	}
	server, err := s.deps.Server(ctx)
	if err != nil {
		return err
	}
	if server.DiskFreeBytes < size+spareDisk {
		return blocked(types.TrialObstacleDisk, "the server's disk does not have room for a copy of the app's data")
	}
	return nil
}

// adapt turns the restored files of an app into those of a copy that shares nothing with it but what it only reads.
func (s *Service) adapt(ctx context.Context, dir, name, backupID string, manifest types.ProjectManifest, newest bool) (*adaptation, error) {
	directory, err := s.deps.ProjectsDirectory(ctx)
	if err != nil {
		return nil, err
	}
	file, err := singleFile(ctx, directory, dir)
	if err != nil {
		return nil, err
	}
	// An override file only joins a Compose file that has one of the usual names.
	if !slices.Contains(projects.ComposeFileCandidates, filepath.Base(file)) {
		if err = (acfs.Root{Path: dir}).Rename(ctx, "/"+filepath.Base(file), "/"+projects.DefaultComposeFileName); err != nil {
			return nil, fmt.Errorf("prepare the files of the copy: %w", err)
		}
	}
	loaded, err := s.deps.Load(ctx, dir, name)
	if err != nil {
		return nil, err
	}
	// The backup may be older than what was checked.
	if copyErr := checkCopyable(loaded); copyErr != nil {
		return nil, copyErr
	}
	made := &adaptation{files: files{project: loaded, folder: s.deps.HostPath(ctx, dir), volumes: map[string]bool{}, original: manifest.Project.ComposeName}}
	for _, original := range manifest.ProjectDirs {
		made.originals = append(made.originals, original, s.deps.HostPath(ctx, original))
	}
	for _, volume := range manifest.Volumes {
		made.volumes[volume.Key] = volume.Included
	}
	if folderErr := s.bringFolders(ctx, dir, backupID, manifest, made); folderErr != nil {
		return nil, folderErr
	}
	if made.images, err = s.versions(ctx, loaded, manifest.Images, newest); err != nil {
		return nil, err
	}
	if made.taken, err = s.takenPorts(ctx); err != nil {
		return nil, err
	}
	if writeErr := made.writeOverride(ctx, dir); writeErr != nil {
		return nil, writeErr
	}
	adapted, err := s.deps.Load(ctx, dir, name)
	if err != nil {
		return nil, fmt.Errorf("the files of the app could not be adapted for a copy: %w", err)
	}
	if linkErr := made.cutLinks(ctx, adapted, dir, manifest.Folders); linkErr != nil {
		return nil, linkErr
	}
	return made, nil
}

// bringFolders gives the copy its own version of the folders that the app keeps elsewhere on the server.
func (s *Service) bringFolders(ctx context.Context, dir, backupID string, manifest types.ProjectManifest, made *adaptation) error {
	var relocated []types.ProjectFolder
	for _, folder := range manifest.Folders {
		switch {
		case folder.ProjectPath != "":
			if !folder.Included && folder.Skipped != types.ProjectBackupSkipReadOnly {
				made.missing = append(made.missing, folder.ProjectPath)
			}
		case folder.Included && folder.Apart:
			own := path.Join(foldersDir, folder.Key)
			if err := (acfs.Root{Path: dir}).MkdirAll(ctx, "/"+own, 0o755); err != nil {
				return fmt.Errorf("prepare the folders of the copy: %w", err)
			}
			made.folders = append(made.folders, folder)
			// A single file is mounted from the folder that holds it.
			target := folder
			target.Path = path.Join(projects.CleanServerPath(made.folder), own)
			if folder.File {
				target.Path = path.Join(target.Path, path.Base(projects.ServerPath(folder.Path)))
			}
			relocated = append(relocated, target)
		}
	}
	if len(relocated) == 0 {
		return nil
	}
	return s.deps.Backups.RestoreTo(ctx, types.ProjectBackupRestore{ProjectID: manifest.Project.ID, BackupID: backupID, Folders: relocated})
}

// versions returns the very image that each service of the copy runs, so that no name on the server changes meaning for
// the original.
func (s *Service) versions(ctx context.Context, project *composeTypes.Project, images []types.ProjectImage, newest bool) (map[string]string, error) {
	cli, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	versions := map[string]string{}
	if newest {
		// A backup made before Nestor recorded the versions does not name them.
		for _, name := range slices.Sorted(maps.Keys(project.Services)) {
			if service := project.Services[name]; service.Build == nil && !slices.ContainsFunc(images, func(image types.ProjectImage) bool { return image.Service == name }) {
				images = append(slices.Clip(images), types.ProjectImage{Service: name, Ref: service.Image, Digest: digestMark})
			}
		}
	}
	for _, image := range images {
		service, ok := project.Services[image.Service]
		if !ok || refs.IsImmutableReference(service.Image) {
			continue
		}
		if image.Digest == "" {
			// It was built here: it runs as long as the server still has it.
			if _, inspectErr := cli.ImageInspect(ctx, image.ID); image.ID != "" && inspectErr == nil {
				versions[image.Service] = image.ID
			}
			continue
		}
		name, _, _ := strings.Cut(image.Ref, "@")
		digest := image.Digest
		if newest {
			if digest, err = s.deps.LatestDigest(ctx, name); err != nil {
				return nil, fmt.Errorf("look for the newest version of %s: %w", name, err)
			}
		}
		versions[image.Service] = name + "@" + digest
	}
	return versions, nil
}

func (s *Service) takenPorts(ctx context.Context) (map[int]bool, error) {
	cli, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	return dockerInternal.PublishedPorts(ctx, cli, listed.Items), nil
}

// Keep makes a copy an app like any other: it no longer holds to one version, so it gets updates again.
func (s *Service) Keep(ctx context.Context, projectID string, user types.Actor) error {
	project, err := s.deps.Project(ctx, projectID)
	if err != nil {
		return err
	}
	root := acfs.Root{Path: project.Path}
	_, pins, _, err := readPins(ctx, root)
	if err != nil {
		return err
	}
	cli, err := s.deps.Docker.GetClient(ctx)
	if err != nil {
		return err
	}
	// The person may start the app again meanwhile: it is only held once everything is there.
	for _, pin := range pins {
		name, _, _ := strings.Cut(pin, "@")
		// The server may know another version by that name, and an older one must not run on the data of this one.
		if known, inspectErr := cli.ImageInspect(ctx, name); inspectErr == nil {
			if copied, pinErr := cli.ImageInspect(ctx, pin); pinErr == nil && copied.ID == known.ID {
				continue
			}
		}
		if err = s.deps.PullImage(ctx, name, user); err != nil {
			return fmt.Errorf("download %s: %w", name, err)
		}
	}
	running, err := s.release(ctx, projectID)
	if err != nil || !running {
		return err
	}
	return s.deps.Deploy(ctx, projectID, user)
}

// release takes the versions out of the files of a copy, and tells whether it runs and has to start again without them.
func (s *Service) release(ctx context.Context, projectID string) (bool, error) {
	unlock, err := s.deps.LockProject(ctx, "keep a copy", projectID)
	if err != nil {
		return false, err
	}
	defer unlock()
	project, err := s.deps.Project(ctx, projectID)
	if err != nil {
		return false, err
	}
	root := acfs.Root{Path: project.Path}
	released, _, changed, err := readPins(ctx, root)
	if err != nil || !changed {
		return false, err
	}
	if err = root.Write(ctx, "/"+overrideName, released, acfs.WriteOptions{Mode: 0o644}); err != nil {
		return false, fmt.Errorf("write the settings of the copy: %w", err)
	}
	return project.Status != types.ProjectStatusStopped, nil
}

func readPins(ctx context.Context, root acfs.Root) ([]byte, []string, bool, error) {
	content, err := root.ReadFile(ctx, "/"+overrideName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, fmt.Errorf("read the settings of the copy: %w", err)
	}
	return unpin(content)
}

// unpin takes the versions out of an override file, and what says that the app is a copy. It returns the images the file held
// to one version, and whether anything changed.
func unpin(content []byte) ([]byte, []string, bool, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, nil, false, fmt.Errorf("read the settings of the copy: %w", err)
	}
	if len(document.Content) == 0 {
		return content, nil, false, nil
	}
	services := entry(document.Content[0], "services")
	if services == nil {
		return content, nil, false, nil
	}
	var pins []string
	changed := false
	for index := 1; index < len(services.Content); index += 2 {
		service := services.Content[index]
		if labels := entry(service, "labels"); labels != nil && drop(labels, types.TrialCopyLabel) {
			changed = true
		}
		image := entry(service, "image")
		if image == nil || !strings.Contains(image.Value, digestMark) {
			continue
		}
		pins = append(pins, image.Value)
		drop(service, "image")
		drop(service, "pull_policy")
		changed = true
	}
	released, err := yaml.Marshal(&document)
	return released, pins, changed, err
}

// drop takes a key out of a mapping, and tells whether it was there.
func drop(mapping *yaml.Node, key string) bool {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			mapping.Content = slices.Delete(mapping.Content, index, index+2)
			return true
		}
	}
	return false
}

// entry returns the value of a key in a mapping, or nil when it has none.
func entry(mapping *yaml.Node, key string) *yaml.Node {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}
	return nil
}
