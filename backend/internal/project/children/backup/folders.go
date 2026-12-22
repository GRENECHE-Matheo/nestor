package backup

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/labels"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

// A project also keeps data in the folders of the server its services mount. Such a folder may sit inside the project's
// own folder or inside another one: it is copied with the folder that holds it when that one is, and apart otherwise.
// One that is left out is hidden behind an empty mount, in a copy as in a restore: a restore deletes what the backup
// does not hold, so it must not even see that folder.

type (
	// place is a folder of the server as a helper container sees it.
	place struct {
		Path   string
		Target string
	}
)

const (
	projectPart = "project"
	foldersPart = "folders"
	// The PC's own disks, as Docker Desktop names them.
	desktopDisks = "/run/desktop/mnt/host"
)

var (
	// systemFolders are part of the server itself: no app keeps its data there, and an old copy put back would break it.
	systemFolders = []string{
		"/bin", "/boot", "/dev", "/etc/docker", "/etc/pam.d", "/etc/ssh", "/etc/ssl", "/etc/systemd", "/lib", "/lib32", "/lib64", "/proc", "/run",
		"/sbin", "/sys", "/usr/bin", "/usr/lib", "/usr/sbin", "/usr/share", "/var/log", "/var/run",
	}
	// systemParents hold them.
	systemParents = []string{"/", "/etc", "/usr", "/var", "/var/lib"}
	notInKeys     = regexp.MustCompile(`[^a-z0-9]+`)
)

func isSystemFolder(folder string) bool {
	folder = slashed(folder)
	if kit.FilePathMatches(folder, desktopDisks) {
		return false
	}
	return slices.Contains(systemParents, folder) ||
		slices.ContainsFunc(systemFolders, func(system string) bool { return kit.FilePathMatches(folder, system) })
}

// slashed writes a folder of the server in one way only: Docker Desktop gives those of the PC two names.
func slashed(folder string) string {
	if disk, found := strings.CutPrefix(folder, desktopDisks+"/"); found && (len(disk) == 1 || strings.Index(disk, "/") == 1) {
		folder = disk[:1] + ":/" + disk[min(2, len(disk)):]
	}
	return cleaned(folder)
}

// cleaned writes a folder with one kind of slash: Compose gives those of a Windows PC with either.
func cleaned(folder string) string {
	if projects.IsWindowsDrivePath(folder) {
		folder = strings.ReplaceAll(folder, `\`, "/")
	}
	return path.Clean(folder)
}

// within tells where a folder sits inside another one. Both are paths of the server, which may be a Windows PC.
func within(holder, folder string) (string, bool) {
	holder, folder = strings.TrimSuffix(slashed(holder), "/")+"/", slashed(folder)
	if len(folder) <= len(holder) {
		return "", false
	}
	head, rest := folder[:len(holder)], folder[len(holder):]
	if head != holder && (!projects.IsWindowsDrivePath(holder) || !strings.EqualFold(head, holder)) {
		return "", false
	}
	return rest, true
}

func sameOrWithin(holder, folder string) bool {
	_, inside := within(holder, folder)
	return inside || sameFolder(holder, folder)
}

func sameFolder(one, other string) bool {
	one, other = slashed(one), slashed(other)
	return one == other || (projects.IsWindowsDrivePath(one) && strings.EqualFold(one, other))
}

// closest returns the index of the deepest of the folders that holds this one, or -1.
func closest(holders []string, folder string) int {
	found := -1
	for index, holder := range holders {
		if _, inside := within(holder, folder); inside && (found < 0 || len(slashed(holder)) > len(slashed(holders[found]))) {
			found = index
		}
	}
	return found
}

func folderKey(folder types.ProjectFolder) string {
	name := strings.Trim(notInKeys.ReplaceAllString(strings.ToLower(path.Base(slashed(folder.Path))), "-"), "-")
	identity := sha256.Sum256([]byte(kit.Ternary(folder.ProjectPath != "", "./"+folder.ProjectPath, folder.Path)))
	return strings.TrimPrefix(fmt.Sprintf("%.40s-%x", name, identity[:4]), "-")
}

// projectFolders lists the folders of the server a project mounts, holders first, plus the ones to keep in any case.
// root is where the project's own folder is on the server.
func projectFolders(project types.Project, root string, keep map[string]bool) []types.ProjectFolder {
	written := map[string]bool{}
	add := func(source string, readOnly bool) {
		// Apps read the server's clock and name in files such as /etc/localtime.
		clock := readOnly && path.Dir(slashed(source)) == "/etc"
		if source != "" && !sameFolder(source, root) && !isSystemFolder(source) && !clock {
			written[cleaned(source)] = written[cleaned(source)] || !readOnly
		}
	}
	for i := range project.Services {
		for _, volume := range project.Services[i].Volumes {
			switch volume.Type {
			case composeTypes.VolumeTypeBind:
				add(volume.Source, volume.ReadOnly)
			case composeTypes.VolumeTypeVolume:
				if device, ok := projects.BindVolumeDevice(project.Volumes[volume.Source]); ok {
					add(device, volume.ReadOnly)
				}
			}
		}
	}
	for folder := range keep {
		add(folder, false)
	}
	folders := make([]types.ProjectFolder, 0, len(written))
	for _, source := range slices.Sorted(maps.Keys(written)) {
		inProject, _ := within(root, source)
		folder := types.ProjectFolder{Path: source, ProjectPath: inProject}
		folders = append(folders, types.ProjectFolder{ //exhaustruct:enforce
			Key:         folderKey(folder),
			Path:        source,
			ProjectPath: inProject,
			Skipped:     kit.Ternary(written[source], "", types.ProjectBackupSkipReadOnly),
			SharedWith:  nil,
			Size:        0,
			File:        false,
			Included:    false,
			Apart:       false,
		})
	}
	return folders
}

// otherWriters names the containers of other apps that write to a folder or inside it.
func otherWriters(folder, composeName string, containers []mobyContainer.Summary) []string {
	var writers []string
	for _, c := range containers {
		if docker.ComposeProjectLabel(c.Labels) == composeName || volumes.IsHelperContainer(c) || labels.IsArcaneContainer(c.Labels) {
			continue
		}
		if slices.ContainsFunc(c.Mounts, func(mounted mobyContainer.MountPoint) bool {
			return mounted.Type == mobyMount.TypeBind && mounted.RW && sameOrWithin(folder, mounted.Source)
		}) {
			writers = append(writers, docker.ContainerNameFromNames(c.Names))
		}
	}
	slices.Sort(writers)
	return writers
}

// folderMounts mounts the folders kept apart below base, and an empty folder over each folder that is hidden or kept
// apart inside an opened one: every folder is copied and restored in one place only.
func folderMounts(base string, opened []place, apart []types.ProjectFolder, hidden []string, writable bool) []mobyMount.Mount {
	var mounts []mobyMount.Mount
	places := slices.Clone(opened)
	hidden = slices.Clone(hidden)
	for _, folder := range apart {
		target := path.Join(base, foldersPart, folder.Key)
		places = append(places, place{Path: folder.Path, Target: target})
		if !folder.File {
			hidden = append(hidden, folder.Path)
		}
		mounts = append(mounts, mobyMount.Mount{
			Type: mobyMount.TypeBind, Source: folder.Path, Target: target, ReadOnly: !writable,
			BindOptions: &mobyMount.BindOptions{CreateMountpoint: writable && !folder.File},
		})
	}
	for _, holder := range places {
		var inside []string
		for _, folder := range hidden {
			if at, ok := within(holder.Path, folder); ok && !slices.Contains(inside, at) {
				inside = append(inside, at)
			}
		}
		for _, at := range inside {
			if closest(inside, at) < 0 {
				mounts = append(mounts, mobyMount.Mount{
					Type: mobyMount.TypeTmpfs, Target: path.Join(holder.Target, at), TmpfsOptions: &mobyMount.TmpfsOptions{SizeBytes: 1 << 20, Mode: 0o755},
				})
			}
		}
	}
	return mounts
}

// copyMounts returns what a copy reads besides the project's own folder and its volumes.
func (p plan) copyMounts() []mobyMount.Mount {
	var hidden []string
	for _, folder := range p.Folders {
		if !folder.Included && !folder.File && folder.Skipped != types.ProjectBackupSkipMissing {
			hidden = append(hidden, folder.Path)
		}
	}
	var opened []place
	if p.Files {
		opened = append(opened, place{Path: p.Root, Target: path.Join(backup.SnapshotRoot, projectPart)})
	}
	return folderMounts(backup.SnapshotRoot, opened, apartFolders(p.Folders), hidden, false)
}

// apartFolders returns the folders a backup keeps on their own.
func apartFolders(folders []types.ProjectFolder) []types.ProjectFolder {
	var apart []types.ProjectFolder
	for _, folder := range folders {
		if folder.Included && folder.Apart {
			apart = append(apart, folder)
		}
	}
	return apart
}

// locate returns where a backup's folder is on the server now: the project may have moved since.
func locate(folder types.ProjectFolder, root string) string {
	return cleaned(kit.Ternary(folder.ProjectPath != "", strings.TrimSuffix(root, "/")+"/"+folder.ProjectPath, folder.Path))
}

// chosenFolders returns the keys of the folders a restore writes besides the project's own.
func chosenFolders(manifest types.ProjectManifest, project types.Project, root string, files bool, request types.RestoreProjectBackupRequest) ([]string, error) {
	used := projectFolders(project, root, nil)
	apart := apartFolders(manifest.Folders)
	inUse := func(key string) bool {
		return files || slices.ContainsFunc(used, func(folder types.ProjectFolder) bool { return folder.Key == key })
	}
	for _, key := range request.Folders {
		switch {
		case !slices.ContainsFunc(apart, func(folder types.ProjectFolder) bool { return folder.Key == key }):
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("the backup does not keep folder %s on its own", key))
		case !inUse(key):
			return nil, common.Classify(common.ErrValidation, fmt.Errorf("project %s no longer uses folder %s", project.Name, key))
		}
	}
	if request.Folders != nil {
		return request.Folders, nil
	}
	var keys []string
	for _, folder := range apart {
		if request.Volumes == nil && inUse(folder.Key) {
			keys = append(keys, folder.Key)
		}
	}
	return keys, nil
}

// restoredFolders returns the folders a restore writes, and the ones it must leave as they are because the backup does
// not hold them or nobody asked for them.
func restoredFolders(manifest types.ProjectManifest, root string, keys []string) (written []types.ProjectFolder, untouched []string, err error) {
	for _, folder := range manifest.Folders {
		at := locate(folder, root)
		wanted := folder.Included && folder.Apart && slices.Contains(keys, folder.Key)
		switch {
		case wanted && isSystemFolder(at):
			return nil, nil, common.Classify(common.ErrValidation, fmt.Errorf("folder %s is part of the server itself, so it cannot be restored", at))
		case wanted:
			written = append(written, types.ProjectFolder{ //exhaustruct:enforce
				Key:         folder.Key,
				Path:        at,
				ProjectPath: folder.ProjectPath,
				Skipped:     "",
				SharedWith:  nil,
				Size:        folder.Size,
				File:        folder.File,
				Included:    true,
				Apart:       true,
			})
		case !folder.File && (!folder.Included || folder.Apart):
			untouched = append(untouched, at)
		}
	}
	return written, untouched, nil
}

// holds tells whether a backup has a folder's data. A backup made before folders were listed has those of the project's
// own folder.
func holds(files bool, folders []types.ProjectFolder, folder types.ProjectFolder) bool {
	index := slices.IndexFunc(folders, func(kept types.ProjectFolder) bool { return kept.Key == folder.Key })
	if index < 0 {
		return files && folder.ProjectPath != ""
	}
	return folders[index].Included
}
