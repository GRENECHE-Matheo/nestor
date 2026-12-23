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

	// survey is what a look at a project's data found: the size of each part, without the listed folders it holds, and the
	// kind of each folder. A folder without a kind is gone. The sizes are too small when the look is partial.
	survey struct {
		sizes   map[string]int64
		kinds   map[string]string
		partial bool
	}

	surveyPart struct {
		// inner gives the listed folders this part holds, by where they are in it.
		inner  map[string]string
		target string
		size   string
	}
)

const (
	// largeData is the size from which data stays out of the backups until someone asks for it, such as a film library.
	largeData = 20 << 30
	// spareDisk is what a backup leaves free: 5 % of the disk, between these two.
	minSpareDisk = 2 << 30
	maxSpareDisk = 10 << 30
	// surveyTimeout bounds a look; past it, the sizes counted so far are used.
	surveyTimeout = 10 * time.Minute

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
		found, err = s.look(ctx, dockerClient, image, projectMounts, p)
	case len(p.Folders) > 0:
		err = errors.New("the helper image that measures the project's folders could not be downloaded")
	default:
		found.partial = true
	}
	if err != nil {
		return plan{}, err
	}
	last, err := s.lastGood(ctx, project.ID)
	if err != nil {
		return plan{}, err
	}
	held := kit.FromPtr(last)
	p, err = p.decide(found, held)
	if err != nil {
		return plan{}, err
	}
	if p.LocalEnabled {
		if spaceErr := s.checkSpace(ctx, dockerClient, p.Size-kit.Ternary(held.LocalSnapshotID != "", held.Size, 0)); spaceErr != nil {
			return plan{}, spaceErr
		}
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
	own := []string{p.Root, info.Info.DockerRootDir}
	mounts, _ := projects.GetCurrentContainerMounts(ctx, dockerClient)
	for _, mounted := range mounts {
		if mounted.Destination == "/app/data" || mounted.Destination == "/backups" {
			own = append(own, mounted.Source)
		}
	}
	for index, folder := range p.Folders {
		if folder.ProjectPath != "" {
			continue
		}
		p.Folders[index].SharedWith = otherWriters(folder.Path, project.ComposeName, listed.Items)
		if sameOrWithin(info.Info.DockerRootDir, folder.Path) || slices.ContainsFunc(own, func(kept string) bool { return kept != "" && sameOrWithin(folder.Path, kept) }) {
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

// look measures what a copy would read.
func (s *Service) look(ctx context.Context, dockerClient *mobyClient.Client, image string, projectMounts []mobyMount.Mount, p plan) (survey, error) {
	found := survey{sizes: map[string]int64{}, kinds: map[string]string{}}
	var opened []place
	if len(projectMounts) > 0 {
		opened = append(opened, place{Path: p.Root, Target: path.Join(backup.SnapshotRoot, projectPart)})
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
		if p.wants(folder) && closest(holders(), folder.Path) < 0 {
			standing = append(standing, folder)
			opened = append(opened, place{Path: folder.Path, Target: path.Join(backup.SnapshotRoot, foldersPart, folder.Key)})
		}
	}
	mounts := slices.Clone(projectMounts)
	for _, name := range p.volumeNames() {
		mounts = append(mounts, backup.VolumePart(name))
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
	for _, folder := range p.Folders {
		if index := slices.IndexFunc(opened, func(held place) bool { return held.Path == folder.Path }); index >= 0 {
			targets[folder.Path] = opened[index].Target
		} else if holder := closest(holders(), folder.Path); holder >= 0 {
			at, _ := within(opened[holder].Path, folder.Path)
			targets[folder.Path] = path.Join(opened[holder].Target, at)
		}
	}
	if kindErr := s.readKinds(ctx, dockerClient, helperID, targets, found); kindErr != nil {
		return survey{}, kindErr
	}
	parts := make([]surveyPart, 0, len(opened)+len(p.Volumes))
	for _, held := range opened {
		if kind, listed := found.kinds[held.Path]; listed && kind != kindDirectory {
			continue
		}
		inner := map[string]string{}
		for _, folder := range p.Folders {
			if at, ok := within(held.Path, folder.Path); ok {
				inner["/"+at] = folder.Path
			}
		}
		parts = append(parts, surveyPart{target: held.Target, size: held.Path, inner: inner})
	}
	for _, name := range p.volumeNames() {
		parts = append(parts, surveyPart{target: backup.VolumePart(name).Target, size: volumeSize(name), inner: nil})
	}
	walkCtx, cancel := context.WithTimeout(ctx, surveyTimeout)
	defer cancel()
	for _, part := range parts {
		// A file that goes away while it is counted ends the walk; what was counted by then is good enough.
		if walkErr := walk(walkCtx, dockerClient, helperID, part, found.sizes); walkErr != nil {
			if ctx.Err() != nil {
				return survey{}, ctx.Err()
			}
			slog.WarnContext(ctx, "Could not measure all of a project's data", "projectId", p.ProjectID, "part", part.target, "error", walkErr)
			found.partial = true
		}
	}
	return s.lookBehindLinks(ctx, dockerClient, image, p, found)
}

// lookBehindLinks measures the folders that are links inside the folder that holds them: Docker follows such a link when
// it mounts the folder, while a copy of the holder only keeps the link.
func (s *Service) lookBehindLinks(ctx context.Context, dockerClient *mobyClient.Client, image string, p plan, found survey) (survey, error) {
	linked := slices.DeleteFunc(slices.Clone(p.Folders), func(folder types.ProjectFolder) bool { return found.kinds[folder.Path] != kindLink || !p.wants(folder) })
	if len(linked) == 0 {
		return found, nil
	}
	behind, err := s.look(ctx, dockerClient, image, nil, plan{ProjectID: p.ProjectID, Root: p.Root, Folders: linked, Choices: p.Choices, Keep: p.Keep, Safety: p.Safety})
	if err != nil {
		return survey{}, err
	}
	found.partial = found.partial || behind.partial
	for _, folder := range linked {
		found.sizes[folder.Path] = behind.sizes[folder.Path]
		if behind.kinds[folder.Path] == "" {
			delete(found.kinds, folder.Path)
		}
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
		if kind == kindGone {
			continue
		}
		found.kinds[paths[index]] = kind
		if kind != kindDirectory {
			found.sizes[paths[index]], _ = strconv.ParseInt(size, 10, 64)
		}
	}
	return nil
}

// walk adds up a part's files, each counted for the closest listed folder that holds it.
func walk(ctx context.Context, dockerClient *mobyClient.Client, helperID string, part surveyPart, sizes map[string]int64) error {
	reader, writer := io.Pipe()
	go func() {
		_ = writer.CloseWithError(backup.HelperOutput(ctx, dockerClient, helperID, writer, "acfs", "walk", "--root", part.target, "--path", "/"))
	}()
	inner := make([]string, 0, len(part.inner))
	for at := range part.inner {
		inner = append(inner, at)
	}
	decoder := jsontext.NewDecoder(reader)
	for {
		var record acfstypes.WalkRecord
		if err := json.UnmarshalDecode(decoder, &record); err != nil {
			_ = reader.CloseWithError(err)
			return kit.Ternary(errors.Is(err, io.EOF), nil, err)
		}
		if record.Entry == nil || record.Entry.IsDirectory {
			continue
		}
		counted := part.size
		if index := closest(inner, record.Entry.Path); index >= 0 {
			counted = part.inner[inner[index]]
		}
		sizes[counted] += record.Entry.Size
	}
}

// decide settles what the copy holds. What the latest backup held stays in however much it grew, so that nothing leaves
// the backups unnoticed.
func (p plan) decide(found survey, held ProjectBackup) (plan, error) {
	if files := found.sizes[p.Root]; p.Files && files > largeData && !p.Safety && !p.Choices.Files && !held.Files {
		return plan{}, &codedError{code: types.ProjectBackupErrorTooBig, error: common.Classify(common.ErrValidation, fmt.Errorf(
			"the project's own folder holds %d GB, more than a backup copies without being asked to", files>>30,
		))}
	}
	p.Size = kit.Ternary(p.Files, found.sizes[p.Root], 0)
	p.Volumes = slices.Clone(p.Volumes)
	p.Captured = make([]types.ProjectBackupVolume, 0, len(p.Volumes))
	for index, volume := range p.Volumes {
		size := found.sizes[volumeSize(volume.Name)]
		var skipped types.ProjectBackupSkip
		if !p.Requested && !p.Safety && (volume.Included || volume.Missing) {
			chosen, decided := p.Choices.Volumes[volume.Key]
			before := slices.IndexFunc(held.Volumes, func(kept types.ProjectBackupVolume) bool { return kept.Key == volume.Key && kept.Included })
			skipped = skip(chosen, decided, before >= 0, size)
			if before >= 0 && skipped == "" {
				if err := p.vanished(found, volume.Name, held.Volumes[before].Size, size); err != nil {
					return plan{}, err
				}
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
	return p.decideFolders(found, held)
}

func skip(chosen, decided, before bool, size int64) types.ProjectBackupSkip {
	switch {
	case decided && !chosen:
		return types.ProjectBackupSkipExcluded
	case !decided && !before && size > largeData:
		return types.ProjectBackupSkipTooBig
	}
	return ""
}

func (p plan) decideFolders(found survey, held ProjectBackup) (plan, error) {
	var holders []string
	copied := map[string]bool{p.Root: p.Files}
	if p.Files {
		holders = append(holders, p.Root)
	}
	folders := make([]types.ProjectFolder, 0, len(p.Folders))
	for _, folder := range p.Folders {
		kind, size := found.kinds[folder.Path], found.sizes[folder.Path]
		holder := closest(holders, folder.Path)
		inside := holder >= 0 && copied[holders[holder]] && kind != kindLink
		file := strings.HasPrefix(kind, "regular")
		if (file && (inside || path.Dir(folder.Path) == "/etc")) || (kind != "" && kind != kindDirectory && kind != kindLink && !file) {
			// A file goes with the folder that holds it, /etc is the server's, and a socket or a device holds no data.
			continue
		}
		apart, keep := p.Keep[folder.Path]
		skipped := p.skipFolder(folder, kind, size, inside, holds(held.Files, held.Folders, folder))
		if skipped == "" || skipped == types.ProjectBackupSkipMissing {
			if err := p.vanished(found, folder.Path, sizeIn(held.Folders, folder.Key), size); err != nil {
				return plan{}, err
			}
		}
		included := skipped == ""
		holders = append(holders, folder.Path)
		copied[folder.Path] = included
		p.Size += kit.Ternary(included, size, 0)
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
	return p, nil
}

// vanished stops a backup that would go on without data the latest one holds, as when a disk is unplugged: the good
// copies would expire one after the other.
func (p plan) vanished(found survey, name string, held, size int64) error {
	if held == 0 || size > 0 || found.partial || p.Safety || p.AllowMissing {
		return nil
	}
	return &codedError{code: types.ProjectBackupErrorMissing, about: name, error: common.Classify(common.ErrConflict, fmt.Errorf(
		"%s, which the latest backup holds, is empty or gone now: a disk may be unplugged", name,
	))}
}

func (p plan) skipFolder(folder types.ProjectFolder, kind string, size int64, inside, before bool) types.ProjectBackupSkip {
	_, keep := p.Keep[folder.Path]
	chosen, decided := p.Choices.Folders[folder.Path]
	switch {
	case folder.Skipped == types.ProjectBackupSkipProtected:
		return types.ProjectBackupSkipProtected
	case kind == "" && (inside || p.wants(folder)):
		return types.ProjectBackupSkipMissing
	case keep:
		return ""
	case p.Safety && !inside:
		return types.ProjectBackupSkipExcluded
	case !inside && !decided && folder.Skipped == types.ProjectBackupSkipReadOnly:
		return types.ProjectBackupSkipReadOnly
	}
	return skip(chosen, decided, before, size)
}

func sizeIn(folders []types.ProjectFolder, key string) int64 {
	index := slices.IndexFunc(folders, func(folder types.ProjectFolder) bool { return folder.Key == key && folder.Included })
	if index < 0 {
		return 0
	}
	return folders[index].Size
}

// lastGood returns the newest backup of a project that can be restored, safety backups aside. Triggers narrow it down.
func (s *Service) lastGood(ctx context.Context, projectID string, triggers ...string) (*ProjectBackup, error) {
	query := s.deps.DB.WithContext(ctx).
		Where("project_id = ? AND status = ? AND trigger <> ?", projectID, types.VolumeBackupStatusSucceeded, types.VolumeBackupTriggerSafety)
	if len(triggers) > 0 {
		query = query.Where("trigger IN ?", triggers)
	}
	var latest []ProjectBackup
	if err := query.Order("created_at DESC").Limit(1).Find(&latest).Error; err != nil {
		return nil, fmt.Errorf("failed to load the latest project backup: %w", err)
	}
	if len(latest) == 0 {
		return nil, nil
	}
	return &latest[0], nil
}

// storeDisk reads the disk that keeps the backups of this server: the one mounted for them, or Docker's. It cannot read
// the disk of a volume that someone placed elsewhere without mounting it here.
func (s *Service) storeDisk(ctx context.Context, dockerClient *mobyClient.Client) (usage *disk.UsageStat, spare int64, err error) {
	usage, err = disk.UsageWithContext(ctx, "/backups")
	if err != nil {
		name := s.deps.Repository.StorageVolume(ctx)
		inspected, inspectErr := dockerClient.VolumeInspect(ctx, name, mobyClient.VolumeInspectOptions{})
		if inspectErr == nil && inspected.Volume.Options["device"] != "" {
			return nil, 0, fmt.Errorf("volume %s is on a disk of its own", name)
		}
		usage, err = disk.UsageWithContext(ctx, "/")
	}
	if err != nil {
		return nil, 0, err
	}
	return usage, min(max(minSpareDisk, int64(usage.Total/20)), maxSpareDisk), nil
}

// checkSpace refuses a copy that would fill the server's disk, which would take every app down.
func (s *Service) checkSpace(ctx context.Context, dockerClient *mobyClient.Client, needed int64) error {
	usage, spare, err := s.storeDisk(ctx, dockerClient)
	if err != nil {
		slog.WarnContext(ctx, "Could not read the free space left for the backups", "error", err)
		return nil
	}
	if free := int64(usage.Free); free-max(needed, 0) < spare {
		return &codedError{code: types.ProjectBackupErrorDiskFull, error: common.Classify(common.ErrConflict, fmt.Errorf(
			"the backup may need %d MB, but only %d MB are free and %d MB must stay free for the server", max(needed, 0)>>20, free>>20, spare>>20,
		))}
	}
	return nil
}
