package backup

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"
	"github.com/shirou/gopsutil/v4/disk"

	kit "kit.getarcane.app"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

type (
	// codedError is a failure the interface explains in plain words.
	codedError struct {
		error

		code types.ProjectBackupErrorCode
		// about is the folder or volume the error is about.
		about string
	}

	// survey is what a look at a project's data found.
	survey struct {
		// sizes are those of the project's own folder, of each listed one without the listed ones it holds, and of each volume.
		sizes map[string]int64
		// kinds tells what each folder is, or that it is gone. One that nobody wants may not have been looked at.
		kinds map[string]string
		// alone marks the folders that a copy of the one holding them misses, as only a link leads to them there.
		alone map[string]bool
		// short marks what is too big to be counted in time: its size is what was counted by then.
		short map[string]bool
	}

	surveyPart struct {
		// name is what the part's size goes by.
		name   string
		target string
		// inner are the listed folders it holds, by where they are in it. Each is a part of its own.
		inner []string
	}

	// kept is what a backup says of a volume or folder, or nothing when it does not list it.
	kept struct {
		skipped  types.ProjectBackupSkip
		size     int64
		included bool
	}

	// trace is what the earlier backups of a project hold of a volume or folder.
	trace struct {
		// in is the newest backup that holds it.
		in *ProjectBackup
		// size is what that one holds, or nothing once someone accepted to go on without it.
		size int64
	}
)

const (
	// largeData is the size from which data stays out of the backups until someone asks for it, such as a film library.
	largeData = 20 << 30
	// surveyTimeout is the time each part has to be counted.
	surveyTimeout = 5 * time.Minute
	// surveyBatch is how many folders are read at once.
	surveyBatch = 200
	// readFolders reads the folders it is given, each with what is in it or everything below it, and tells how each went.
	readFolders = `root=$1; shift
while test $# -gt 0; do
	if test "$1" = list; then
		all=$(acfs list --root "$root" --path "$2"); code=$?
		test $code -ne 0 || printf '%s\n' "$all"
	else
		acfs walk --root "$root" --path "$2"; code=$?
	fi
	printf '%s\n' $code
	shift 2
done`

	kindDirectory = "directory"
	kindLink      = "symbolic link"
	kindGone      = "gone"
)

func (e *codedError) Unwrap() error { return e.error }

// reason tells which of the known reasons an error comes down to, if any, and what it is about.
func reason(err error) (code types.ProjectBackupErrorCode, about string) {
	if coded, ok := errors.AsType[*codedError](err); ok {
		return coded.code, coded.about
	}
	if backup.DiskFull(err) {
		return types.ProjectBackupErrorDiskFull, ""
	}
	return "", ""
}

// settle looks at the project's data while the app still runs, and decides what the copy holds.
func (s *Service) settle(ctx context.Context, dockerClient *mobyClient.Client, image string, project types.Project, p plan) (plan, error) {
	choices, err := s.choices(ctx, project.ID)
	if err != nil {
		return plan{}, err
	}
	p.Choices = choices
	p.Root = hostFolder(ctx, dockerClient, project.Path)
	p.Folders = projectFolders(project, p.Root, p.Keep)
	if describeErr := s.describeFolders(ctx, dockerClient, project, p); describeErr != nil {
		return plan{}, describeErr
	}
	projectMounts, err := s.projectFiles(ctx, dockerClient, project, p.Files)
	if err != nil {
		return plan{}, err
	}
	var found survey
	switch {
	case image == volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value):
		found, err = s.look(ctx, dockerClient, image, projectMounts, p, p.wants)
	case len(p.Folders) > 0 || !p.Safety:
		err = errors.New("the helper image that measures the project's data could not be downloaded")
	}
	if err != nil {
		return plan{}, err
	}
	past, err := s.good(ctx, project.ID)
	if err != nil {
		return plan{}, err
	}
	p, err = p.decide(found, past)
	if err != nil {
		return plan{}, err
	}
	if spaceErr := s.checkSpace(ctx, dockerClient, p); spaceErr != nil {
		return plan{}, spaceErr
	}
	p.Settled = true
	return p, nil
}

// hostFolder returns where the project's own folder is on the server.
func hostFolder(ctx context.Context, dockerClient *mobyClient.Client, projectPath string) string {
	host, err := projects.GetHostPathForContainerPath(ctx, dockerClient, projectPath)
	if err != nil {
		return projectPath
	}
	return cmp.Or(host, projectPath)
}

// describeFolders marks the folders that hold Docker's or Nestor's own data, and names who else writes to the others.
func (s *Service) describeFolders(ctx context.Context, dockerClient *mobyClient.Client, project types.Project, p plan) error {
	if len(p.Folders) == 0 {
		return nil
	}
	listed, err := dockerClient.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	info, err := dockerClient.Info(ctx, mobyClient.InfoOptions{})
	if err != nil {
		return fmt.Errorf("read where Docker keeps its data: %w", err)
	}
	// Copying a part of the backups would make each one hold the ones before it.
	stores, own := []string{info.Info.DockerRootDir}, []string{p.Root}
	mounts, _ := projects.GetCurrentContainerMounts(ctx, dockerClient)
	for _, mounted := range mounts {
		switch mounted.Destination {
		case "/app/data":
			own = append(own, mounted.Source)
		case "/backups":
			stores = append(stores, mounted.Source)
		}
	}
	if store, inspectErr := dockerClient.VolumeInspect(ctx, s.deps.Repository.StorageVolume(ctx), mobyClient.VolumeInspectOptions{}); inspectErr == nil {
		stores = append(stores, store.Volume.Options["device"])
	}
	for index, folder := range p.Folders {
		if folder.ProjectPath != "" {
			continue
		}
		p.Folders[index].SharedWith = otherWriters(folder.Path, project.ComposeName, listed.Items)
		if slices.ContainsFunc(stores, func(store string) bool {
			return store != "" && (sameOrWithin(store, folder.Path) || sameOrWithin(folder.Path, store))
		}) ||
			slices.ContainsFunc(own, func(kept string) bool { return kept != "" && sameOrWithin(folder.Path, kept) }) {
			p.Folders[index].Skipped = types.ProjectBackupSkipProtected
		}
	}
	return nil
}

// wants tells whether to open a folder that is not inside a copied one.
func (p plan) wants(folder types.ProjectFolder) bool {
	_, keep := p.Keep[folder.Path]
	chosen, decided := p.Choices.Folders[folder.Path]
	switch {
	case folder.Skipped == types.ProjectBackupSkipProtected:
		return false
	case keep || p.Safety:
		return keep
	case decided:
		return chosen
	}
	return folder.Skipped == ""
}

// look measures what a copy would read. A folder that no opened one holds is only opened when it is wanted.
func (s *Service) look(
	ctx context.Context, dockerClient *mobyClient.Client, image string, projectMounts []mobyMount.Mount, p plan, wants func(types.ProjectFolder) bool,
) (survey, error) {
	found := survey{sizes: map[string]int64{}, kinds: map[string]string{}, alone: map[string]bool{}, short: map[string]bool{}}
	var parts []surveyPart
	var opened []place
	if len(projectMounts) > 0 {
		opened = append(opened, place{Path: p.Root, Target: path.Join(backup.SnapshotRoot, projectPart)})
		parts = append(parts, surveyPart{name: p.Root, target: opened[0].Target, inner: p.listedIn(p.Root)})
	}
	holders := func() []string {
		paths := make([]string, 0, len(opened))
		for _, held := range opened {
			paths = append(paths, held.Path)
		}
		return paths
	}
	var standing []types.ProjectFolder
	for _, folder := range p.Folders {
		if wants(folder) && closest(holders(), folder.Path) < 0 {
			standing = append(standing, folder)
			opened = append(opened, place{Path: folder.Path, Target: path.Join(backup.SnapshotRoot, foldersPart, folder.Key)})
		}
	}
	mounts := slices.Clone(projectMounts)
	for _, name := range p.volumeNames() {
		mounts = append(mounts, backup.VolumePart(name))
		parts = append(parts, surveyPart{name: volumeSize(name), target: backup.VolumePart(name).Target, inner: nil})
	}
	if len(mounts)+len(standing) == 0 {
		return found, nil
	}
	helperID, removeHelper, gone, err := s.openHelper(ctx, image, mounts, standing)
	if err != nil {
		return survey{}, err
	}
	defer removeHelper()
	opened = slices.DeleteFunc(opened, func(held place) bool { return slices.Contains(gone, held.Path) })

	targets := map[string]string{}
	var reached []types.ProjectFolder
	for _, folder := range p.Folders {
		if index := slices.IndexFunc(opened, func(held place) bool { return held.Path == folder.Path }); index >= 0 {
			targets[folder.Path] = opened[index].Target
		} else if holder := closest(holders(), folder.Path); holder >= 0 {
			at, _ := within(opened[holder].Path, folder.Path)
			targets[folder.Path] = path.Join(opened[holder].Target, at)
			reached = append(reached, folder)
		}
	}
	if kindErr := s.readKinds(ctx, dockerClient, helperID, targets, found); kindErr != nil {
		return survey{}, kindErr
	}
	for _, folder := range p.Folders {
		if found.kinds[folder.Path] == "" && wants(folder) {
			found.kinds[folder.Path] = kindGone
		}
		if _, keep := p.Keep[folder.Path]; found.kinds[folder.Path] == kindDirectory && (keep || !p.Safety) {
			parts = append(parts, surveyPart{name: folder.Path, target: targets[folder.Path], inner: p.listedIn(folder.Path)})
		}
	}
	for _, part := range parts {
		size, short, measureErr := measure(ctx, dockerClient, helperID, part)
		if ctx.Err() != nil {
			return survey{}, ctx.Err()
		}
		if measureErr != nil {
			return survey{}, fmt.Errorf("measure the project's data: %w", measureErr)
		}
		if short {
			slog.WarnContext(ctx, "A part of a project's data is too big to be counted in time", "projectId", p.ProjectID, "part", part.target, "counted", size)
		}
		found.sizes[part.name], found.short[part.name] = size, short
	}
	return s.lookBehindLinks(ctx, dockerClient, image, p, found, reached)
}

// listedIn returns where the listed folders are inside another one.
func (p plan) listedIn(holder string) []string {
	var inner []string
	for _, folder := range p.Folders {
		if at, ok := within(holder, folder.Path); ok {
			inner = append(inner, "/"+at)
		}
	}
	return inner
}

// lookBehindLinks looks for the folders that only a link leads to from the folder that holds them: Docker follows it when
// it mounts them, while a copy of the holder only keeps the link.
func (s *Service) lookBehindLinks(
	ctx context.Context, dockerClient *mobyClient.Client, image string, p plan, found survey, reached []types.ProjectFolder,
) (survey, error) {
	linked := slices.DeleteFunc(slices.Clone(reached), func(folder types.ProjectFolder) bool {
		return found.kinds[folder.Path] != kindGone && found.kinds[folder.Path] != kindLink
	})
	if len(linked) == 0 {
		return found, nil
	}
	all := func(types.ProjectFolder) bool { return true }
	behind, err := s.look(ctx, dockerClient, image, nil, plan{ProjectID: p.ProjectID, Root: p.Root, Folders: linked, Keep: p.Keep, Safety: p.Safety}, all)
	if err != nil {
		return survey{}, err
	}
	var seen []string
	for _, folder := range linked {
		if behind.kinds[folder.Path] != kindGone {
			found.alone[folder.Path] = behind.alone[folder.Path] || closest(seen, folder.Path) < 0
			seen = append(seen, folder.Path)
		}
		found.kinds[folder.Path], found.sizes[folder.Path], found.short[folder.Path] = behind.kinds[folder.Path], behind.sizes[folder.Path], behind.short[folder.Path]
	}
	return found, nil
}

func volumeSize(name string) string { return "volume:" + name }

// openHelper starts the container that looks at the data. Docker refuses to mount a folder that is gone, without a sure
// way to tell which: each one is then tried alone.
func (s *Service) openHelper(
	ctx context.Context, image string, mounts []mobyMount.Mount, standing []types.ProjectFolder,
) (helperID string, remove func(), gone []string, err error) {
	open := func(mounts []mobyMount.Mount, folders ...types.ProjectFolder) (string, func(), error) {
		return backup.StartHelper(ctx, s.deps.Docker, image, slices.Concat(mounts, standingMounts(folders)))
	}
	helperID, remove, err = open(mounts, standing...)
	if err == nil || len(standing) == 0 {
		return helperID, remove, nil, err
	}
	var there []types.ProjectFolder
	for _, folder := range standing {
		_, removeProbe, probeErr := open(nil, folder)
		switch {
		case probeErr == nil:
			removeProbe()
			there = append(there, folder)
		case strings.Contains(probeErr.Error(), "does not exist") || strings.Contains(strings.ToLower(probeErr.Error()), "no such file"):
			gone = append(gone, folder.Path)
		default:
			return "", nil, nil, probeErr
		}
	}
	helperID, remove, err = open(mounts, there...)
	return helperID, remove, gone, err
}

// createFiles makes sure the single files a restore writes exist: Docker mounts a file only when it does.
func (s *Service) createFiles(ctx context.Context, dockerClient *mobyClient.Client, folders []types.ProjectFolder) error {
	command := []string{"sh", "-c", `for file; do test -e "$file" || : > "$file" || exit 1; done`, "sh"}
	var mounts []mobyMount.Mount
	for _, folder := range folders {
		if folder.File {
			target := path.Join("/holders", folder.Key)
			command = append(command, path.Join(target, path.Base(slashed(folder.Path))))
			mounts = append(mounts, mobyMount.Mount{
				Type: mobyMount.TypeBind, Source: path.Dir(slashed(folder.Path)), Target: target, BindOptions: &mobyMount.BindOptions{CreateMountpoint: true},
			})
		}
	}
	if len(mounts) == 0 {
		return nil
	}
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return err
	}
	helperID, remove, err := backup.StartHelper(ctx, s.deps.Docker, image, mounts)
	if err != nil {
		return err
	}
	defer remove()
	if err = backup.HelperOutput(ctx, dockerClient, helperID, io.Discard, command...); err != nil {
		return fmt.Errorf("create the files to restore: %w", err)
	}
	return nil
}

// vacantFolders returns the folders kept apart that a new project does not find on this server, or finds empty: they are
// for the restore to bring back. It leaves the others as they are.
func (s *Service) vacantFolders(
	ctx context.Context, dockerClient *mobyClient.Client, manifest types.ProjectManifest, root string, opts types.ProjectBackupRestore,
) ([]types.ProjectFolder, error) {
	apart := apartFolders(manifest.Folders)
	if len(apart) == 0 {
		return nil, nil
	}
	running, err := volumes.ListRunningContainers(ctx, dockerClient)
	if err != nil {
		return nil, err
	}
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return nil, err
	}
	var vacant []types.ProjectFolder
	for _, folder := range apart {
		folder.Path = locate(folder, root)
		var why string
		switch {
		case isSystemFolder(folder.Path):
			why = "it is part of the server itself"
		case folder.File && folder.ProjectPath != "":
			why = "only a link leads to it"
		case folder.ProjectPath == "" && !opts.MayWriteFolders:
			why = "restoring it requires " + authz.PermProjectsRestore
		case len(otherWriters(folder.Path, "", running)) > 0:
			why = "a running app uses the one on the server"
		default:
			empty, lookErr := s.vacant(ctx, dockerClient, image, folder)
			if lookErr == nil && empty {
				vacant = append(vacant, folder)
				continue
			}
			why = "the one on the server holds data already"
			if lookErr != nil {
				why = lookErr.Error()
			}
		}
		opts.Report(ctx, fmt.Sprintf("Folder %s was left as it is: %s", folder.Path, why))
	}
	return vacant, nil
}

// vacant tells whether there is nothing at a folder's place, which it creates when it can.
func (s *Service) vacant(ctx context.Context, dockerClient *mobyClient.Client, image string, folder types.ProjectFolder) (bool, error) {
	source, command := folder.Path, []string{"acfs", "list", "--root", "/place", "--path", "/"}
	if folder.File {
		source = path.Dir(slashed(folder.Path))
		command = []string{"sh", "-c", `if test -s "$1"; then printf '{"entries":[{}]}'; else printf '{"entries":[]}'; fi`, "sh", path.Join("/place", path.Base(slashed(folder.Path)))}
	}
	helperID, remove, err := backup.StartHelper(ctx, s.deps.Docker, image, []mobyMount.Mount{{
		Type: mobyMount.TypeBind, Source: source, Target: "/place", ReadOnly: true, BindOptions: &mobyMount.BindOptions{CreateMountpoint: true},
	}})
	if err != nil {
		return false, err
	}
	defer remove()
	var out bytes.Buffer
	if listErr := backup.HelperOutput(ctx, dockerClient, helperID, &out, command...); listErr != nil {
		return false, listErr
	}
	var found struct {
		Entries []jsontext.Value `json:"entries"`
	}
	if err = json.Unmarshal(out.Bytes(), &found); err != nil {
		return false, fmt.Errorf("look into folder %s: %w", folder.Path, err)
	}
	return len(found.Entries) == 0, nil
}

// emptyFolders empties again the folders that a restore found vacant.
func (s *Service) emptyFolders(ctx context.Context, dockerClient *mobyClient.Client, folders []types.ProjectFolder) error {
	if len(folders) == 0 {
		return nil
	}
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return err
	}
	command := []string{"sh", "-c", `for place; do if test -d "$place"; then rm -rf "$place"/* "$place"/.[!.]* "$place"/..?*; else : > "$place"; fi || exit 1; done`, "sh"}
	mounts := make([]mobyMount.Mount, 0, len(folders))
	for _, folder := range folders {
		target := path.Join("/places", folder.Key)
		command = append(command, target)
		mounts = append(mounts, mobyMount.Mount{Type: mobyMount.TypeBind, Source: folder.Path, Target: target})
	}
	helperID, remove, err := backup.StartHelper(ctx, s.deps.Docker, image, mounts)
	if err != nil {
		return err
	}
	defer remove()
	if err = backup.HelperOutput(ctx, dockerClient, helperID, io.Discard, command...); err != nil {
		return fmt.Errorf("remove what the restore wrote: %w", err)
	}
	return nil
}

func standingMounts(folders []types.ProjectFolder) []mobyMount.Mount {
	mounts := make([]mobyMount.Mount, 0, len(folders))
	for _, folder := range folders {
		mounts = append(mounts, mobyMount.Mount{Type: mobyMount.TypeBind, Source: folder.Path, Target: path.Join(backup.SnapshotRoot, foldersPart, folder.Key), ReadOnly: true})
	}
	return mounts
}

// readKinds tells folders, files and links apart, and gives the size of the files.
func (s *Service) readKinds(ctx context.Context, dockerClient *mobyClient.Client, helperID string, targets map[string]string, found survey) error {
	if len(targets) == 0 {
		return nil
	}
	paths := make([]string, 0, len(targets))
	// One line per folder, in order: names never go through the output.
	command := []string{"sh", "-c", `for folder; do stat -c '%F|%s' "$folder" 2>/dev/null || stat -c '` + kindGone + `|0' /; done`, "sh"}
	for folder, target := range targets {
		paths = append(paths, folder)
		command = append(command, target)
	}
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, s.deps.Docker.CallTimeout(dockerInternal.TimeoutDockerAPI))
	defer cancel()
	if err := backup.HelperOutput(ctx, dockerClient, helperID, &out, command...); err != nil {
		return fmt.Errorf("look at the project's folders: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != len(paths) {
		return fmt.Errorf("look at the project's folders: %d answers for %d folders", len(lines), len(paths))
	}
	for index, line := range lines {
		kind, size, _ := strings.Cut(strings.TrimSpace(line), "|")
		found.kinds[paths[index]] = kind
		if kind != kindDirectory {
			found.sizes[paths[index]], _ = strconv.ParseInt(size, 10, 64)
		}
	}
	return nil
}

// measure adds up what a part holds, apart from the listed folders inside it, and tells whether the time ran out first.
func measure(ctx context.Context, dockerClient *mobyClient.Client, helperID string, part surveyPart) (size int64, short bool, err error) {
	limited, cancel := context.WithTimeout(ctx, surveyTimeout)
	defer cancel()
	for left := []string{"/"}; len(left) > 0; {
		batch := left[:min(len(left), surveyBatch)]
		counted, missed, readErr := read(limited, dockerClient, helperID, part, batch)
		size += counted
		if readErr != nil && limited.Err() != nil && ctx.Err() == nil {
			return size, true, nil
		}
		if readErr != nil {
			return size, false, readErr
		}
		left = append(missed, left[len(batch):]...)
	}
	return size, false, nil
}

// read adds up what some folders of a part hold, and returns the folders inside them that are still to be read. The reader
// stops at a folder that goes away under it: the ones it had not reached yet are read on their own.
func read(ctx context.Context, dockerClient *mobyClient.Client, helperID string, part surveyPart, folders []string) (size int64, left []string, err error) {
	command := []string{"sh", "-c", readFolders, "sh", part.target}
	holdsListed := make([]bool, 0, len(folders))
	for _, folder := range folders {
		holds := slices.ContainsFunc(part.inner, func(at string) bool { _, inside := within(folder, at); return inside })
		holdsListed = append(holdsListed, holds)
		command = append(command, kit.Ternary(holds, "list", "walk"), folder)
	}
	reader, writer := io.Pipe()
	go func() {
		_ = writer.CloseWithError(backup.HelperOutput(ctx, dockerClient, helperID, writer, command...))
	}()
	defer func() { _ = reader.Close() }()
	decoder := jsontext.NewDecoder(reader)
	for _, holds := range holdsListed {
		unread, empty := map[string]bool{}, true
		for decoder.PeekKind() == jsontext.KindBeginObject {
			var record struct {
				Entry   *acfstypes.Entry  `json:"entry"`
				Entries []acfstypes.Entry `json:"entries"`
			}
			if entryErr := json.UnmarshalDecode(decoder, &record); entryErr != nil {
				return size, nil, entryErr
			}
			if record.Entry != nil {
				record.Entries = append(record.Entries, *record.Entry)
			}
			for _, entry := range record.Entries {
				empty = false
				delete(unread, path.Dir(entry.Path))
				if entry.IsDirectory {
					unread[entry.Path] = true
				} else {
					size += entry.Size
				}
			}
		}
		var code int
		if codeErr := json.UnmarshalDecode(decoder, &code); codeErr != nil {
			return size, nil, codeErr
		}
		if holds || (code != 0 && !empty) {
			for folder := range unread {
				if !slices.Contains(part.inner, folder) {
					left = append(left, folder)
				}
			}
		}
	}
	return size, left, nil
}

// decide settles what the copy holds. What an earlier backup held stays in however much it grew, so that nothing leaves the
// backups unnoticed.
func (p plan) decide(found survey, past []ProjectBackup) (plan, error) {
	files := found.sizes[p.Root]
	if p.Files && (files > largeData || found.short[p.Root]) && !p.Safety && !p.Choices.Files && !slices.ContainsFunc(past, func(entry ProjectBackup) bool { return entry.Files }) {
		return plan{}, &codedError{code: types.ProjectBackupErrorTooBig, error: common.Classify(common.ErrValidation, fmt.Errorf(
			"the project's own folder holds %d GB or more, too much for a backup that was not asked to copy it", files>>30,
		))}
	}
	p.Size = kit.Ternary(p.Files, files, 0)
	p.Volumes = slices.Clone(p.Volumes)
	p.Captured = make([]types.ProjectBackupVolume, 0, len(p.Volumes))
	for index, volume := range p.Volumes {
		name := volumeSize(volume.Name)
		size := found.sizes[name]
		var skipped types.ProjectBackupSkip
		// A backup made for a few volumes leaves the others out without a reason.
		if !p.Safety && (volume.Included || (volume.Missing && !p.Requested)) {
			before := traceOf(past, func(entry *ProjectBackup) kept { return keptVolume(entry, volume.Key) })
			if chosen, decided := p.Choices.Volumes[volume.Key]; !p.Requested {
				skipped = skip(chosen, decided, before.in != nil, size > largeData || found.short[name])
			}
			if skipped == "" && size == 0 && before.size > 0 && !p.AllowMissing {
				return plan{}, vanished(volume.Name)
			}
			if skipped == "" && volume.Missing && before.in != nil {
				skipped = types.ProjectBackupSkipMissing
			}
			if found.short[name] {
				size = max(size, before.size)
			}
		}
		included := volume.Included && skipped == ""
		p.Volumes[index].Included = included
		p.Size += kit.Ternary(included, size, 0)
		p.Captured = append(p.Captured, types.ProjectBackupVolume{ //exhaustruct:enforce
			Key:      volume.Key,
			Name:     volume.Name,
			Kind:     volume.Kind,
			Skipped:  skipped,
			Size:     size,
			Included: included,
		})
	}
	p, err := p.decideFolders(found, past)
	if err != nil {
		return plan{}, err
	}
	p.Needed = p.growth(files, past)
	return p, nil
}

// growth estimates what the copy adds to the backups of this server, which do not store twice what one of them holds.
func (p plan) growth(files int64, past []ProjectBackup) int64 {
	needed := p.Size
	for index := range past {
		entry := &past[index]
		if entry.LocalSnapshotID == "" {
			continue
		}
		stored := kit.Ternary(p.Files && entry.Files, files, 0)
		for _, volume := range p.Captured {
			stored += kit.Ternary(volume.Included && keptVolume(entry, volume.Key).included, volume.Size, 0)
		}
		for _, folder := range p.Folders {
			stored += kit.Ternary(folder.Included && keptFolder(entry, folder, folder.Size).included, folder.Size, 0)
		}
		needed = min(needed, p.Size-min(stored, entry.Size))
	}
	return needed
}

func keptVolume(entry *ProjectBackup, key string) kept {
	for _, volume := range entry.Volumes {
		if volume.Key == key {
			return kept{skipped: volume.Skipped, size: volume.Size, included: volume.Included}
		}
	}
	return kept{skipped: "", size: 0, included: false}
}

// keptFolder also finds a folder of the project's own one in a backup that does not list it: that backup may be older than
// the lists, or than the folder's own place in them. It then holds about as much without a name.
func keptFolder(entry *ProjectBackup, folder types.ProjectFolder, size int64) kept {
	unnamed := entry.Size
	for _, listed := range entry.Folders {
		if listed.Key == folder.Key {
			return kept{skipped: listed.Skipped, size: listed.Size, included: listed.Included}
		}
		unnamed -= kit.Ternary(listed.Included, listed.Size, 0)
	}
	for _, volume := range entry.Volumes {
		unnamed -= kit.Ternary(volume.Included, volume.Size, 0)
	}
	return kept{skipped: "", size: 0, included: entry.Files && folder.ProjectPath != "" && (entry.Folders == nil || unnamed >= size/2)}
}

// traceOf goes back through the backups of a project, newest first, up to the one that settles whether they hold something.
// One made for a few volumes says nothing of the others.
func traceOf(past []ProjectBackup, look func(entry *ProjectBackup) kept) trace {
	accepted := false
	for index := range past {
		found := look(&past[index])
		switch {
		case found.included:
			return trace{in: &past[index], size: kit.Ternary(accepted, 0, found.size)}
		case found.skipped == types.ProjectBackupSkipMissing:
			accepted = true
		case found.skipped != "":
			return trace{in: nil, size: 0}
		}
	}
	return trace{in: nil, size: 0}
}

func skip(chosen, decided, before, large bool) types.ProjectBackupSkip {
	switch {
	case decided && !chosen:
		return types.ProjectBackupSkipExcluded
	case !decided && !before && large:
		return types.ProjectBackupSkipTooBig
	}
	return ""
}

func (p plan) decideFolders(found survey, past []ProjectBackup) (plan, error) {
	var holders []string
	copied := map[string]bool{p.Root: p.Files}
	if p.Files {
		holders = append(holders, p.Root)
	}
	folders := make([]types.ProjectFolder, 0, len(p.Folders))
	traces := make([]trace, 0, len(p.Folders))
	for _, folder := range p.Folders {
		kind, size := found.kinds[folder.Path], found.sizes[folder.Path]
		holder := closest(holders, folder.Path)
		inside := holder >= 0 && copied[holders[holder]] && !found.alone[folder.Path]
		file := strings.HasPrefix(kind, "regular")
		if (file && (inside || path.Dir(folder.Path) == "/etc")) || (!file && !slices.Contains([]string{"", kindDirectory, kindGone}, kind)) {
			// A file goes with the folder that holds it, /etc is the server's, and a socket or a device holds no data.
			continue
		}
		before := traceOf(past, func(entry *ProjectBackup) kept { return keptFolder(entry, folder, size) })
		if found.short[folder.Path] {
			size = max(size, before.size)
		}
		apart, keep := p.Keep[folder.Path]
		skipped := p.skipFolder(folder, kind, inside, before.in != nil, size > largeData || found.short[folder.Path])
		included := skipped == ""
		holders = append(holders, folder.Path)
		copied[folder.Path] = included
		p.Size += kit.Ternary(included, size, 0)
		traces = append(traces, before)
		folders = append(folders, types.ProjectFolder{ //exhaustruct:enforce
			Key:         folder.Key,
			Path:        folder.Path,
			ProjectPath: folder.ProjectPath,
			Skipped:     skipped,
			SharedWith:  folder.SharedWith,
			Size:        size,
			File:        file,
			Included:    included,
			Apart:       included && (!inside || (keep && apart)),
		})
	}
	p.Folders = folders
	if p.Safety || p.AllowMissing {
		return p, nil
	}
	// The deepest folder comes first: it is the one to name when a disk mounted inside another folder is gone.
	for index, folder := range slices.Backward(folders) {
		chosen, decided := p.Choices.Folders[folder.Path]
		expected := folder.Included || (folder.Skipped == types.ProjectBackupSkipMissing && (chosen || !decided))
		if expected && traces[index].size > 0 && found.now(folder, folders, traces[index].in) == 0 {
			return plan{}, vanished(folder.Path)
		}
	}
	return p, nil
}

// now tells how much there is of what a backup holds of a folder: the ones listed since then were a part of it.
func (f survey) now(folder types.ProjectFolder, folders []types.ProjectFolder, held *ProjectBackup) int64 {
	size := f.sizes[folder.Path]
	for _, inner := range folders {
		if _, inside := within(folder.Path, inner.Path); inside && !slices.ContainsFunc(held.Folders, func(listed types.ProjectFolder) bool { return listed.Key == inner.Key }) {
			size += f.sizes[inner.Path]
		}
	}
	return size
}

// vanished stops a backup that would go on without data an earlier one holds, as when a disk is unplugged: the good copies
// would expire one after the other.
func vanished(name string) error {
	return &codedError{code: types.ProjectBackupErrorMissing, about: name, error: common.Classify(common.ErrConflict, fmt.Errorf(
		"%s, which an earlier backup holds, is empty or gone now: a disk may be unplugged", name,
	))}
}

func (p plan) skipFolder(folder types.ProjectFolder, kind string, inside, before, large bool) types.ProjectBackupSkip {
	_, keep := p.Keep[folder.Path]
	chosen, decided := p.Choices.Folders[folder.Path]
	switch {
	case folder.Skipped == types.ProjectBackupSkipProtected:
		return types.ProjectBackupSkipProtected
	case kind == kindGone:
		return types.ProjectBackupSkipMissing
	case keep:
		return ""
	case p.Safety:
		// The restore leaves this folder as it is.
		return types.ProjectBackupSkipExcluded
	case !inside && !decided && folder.Skipped == types.ProjectBackupSkipReadOnly:
		return types.ProjectBackupSkipReadOnly
	}
	return skip(chosen, decided, before, large)
}

// good returns the backups of a project that can be restored, newest first, safety backups aside. Triggers narrow them down.
func (s *Service) good(ctx context.Context, projectID string, triggers ...string) ([]ProjectBackup, error) {
	query := s.deps.DB.WithContext(ctx).
		Where("project_id = ? AND status = ? AND trigger <> ?", projectID, types.VolumeBackupStatusSucceeded, types.VolumeBackupTriggerSafety)
	if len(triggers) > 0 {
		query = query.Where("trigger IN ?", triggers)
	}
	var good []ProjectBackup
	if err := query.Order("created_at DESC").Find(&good).Error; err != nil {
		return nil, fmt.Errorf("failed to load the project's backups: %w", err)
	}
	return good, nil
}

// storeDisk reads the disk that keeps the backups of this server: the one mounted for them, or Docker's. It cannot read
// the disk of a volume that someone placed elsewhere without mounting it here.
func (s *Service) storeDisk(ctx context.Context, dockerClient *mobyClient.Client) (*disk.UsageStat, error) {
	usage, err := disk.UsageWithContext(ctx, "/backups")
	if err == nil {
		return usage, nil
	}
	name := s.deps.Repository.StorageVolume(ctx)
	inspected, inspectErr := dockerClient.VolumeInspect(ctx, name, mobyClient.VolumeInspectOptions{})
	if inspectErr == nil && inspected.Volume.Options["device"] != "" {
		return nil, fmt.Errorf("volume %s is on a disk of its own", name)
	}
	return disk.UsageWithContext(ctx, "/")
}

// checkSpace refuses a copy that would fill the server's disk.
func (s *Service) checkSpace(ctx context.Context, dockerClient *mobyClient.Client, p plan) error {
	if !p.LocalEnabled {
		return nil
	}
	usage, err := s.storeDisk(ctx, dockerClient)
	if err != nil {
		slog.WarnContext(ctx, "Could not read the free space left for the backups", "error", err)
		return nil
	}
	spare := backup.SpareDisk(usage)
	if p.Safety {
		// A disk that is nearly full must not be in the way of a restore that hardly needs any room.
		spare = min(spare, int64(usage.Free/2))
	}
	return backup.CheckRoom(usage, p.Needed, spare)
}
