package projects

import (
	"path"
	"slices"
	"strings"

	kit "kit.getarcane.app"
)

// The PC's own disks, as Docker Desktop names them.
const desktopDisks = "/run/desktop/mnt/host"

var (
	// systemFolders are part of the server itself: no app keeps its data there, and an old copy put back would break it.
	systemFolders = []string{
		"/bin", "/boot", "/dev", "/etc/docker", "/etc/pam.d", "/etc/ssh", "/etc/ssl", "/etc/systemd", "/lib", "/lib32", "/lib64", "/proc", "/run",
		"/sbin", "/sys", "/usr/bin", "/usr/lib", "/usr/sbin", "/usr/share", "/var/log", "/var/run",
	}
	// systemParents hold them.
	systemParents = []string{"/", "/etc", "/usr", "/var", "/var/lib"}
)

// IsSystemFolder tells whether a folder is part of the server itself.
func IsSystemFolder(folder string) bool {
	folder = ServerPath(folder)
	if kit.FilePathMatches(folder, desktopDisks) {
		return false
	}
	return slices.Contains(systemParents, folder) ||
		slices.ContainsFunc(systemFolders, func(system string) bool { return kit.FilePathMatches(folder, system) })
}

// ServerPath writes a folder of the server in one way only: Docker Desktop gives those of the PC two names.
func ServerPath(folder string) string {
	if disk, found := strings.CutPrefix(folder, desktopDisks+"/"); found && (len(disk) == 1 || strings.Index(disk, "/") == 1) {
		folder = disk[:1] + ":/" + disk[min(2, len(disk)):]
	}
	return CleanServerPath(folder)
}

// CleanServerPath writes a folder with one kind of slash: Compose gives those of a Windows PC with either.
func CleanServerPath(folder string) string {
	if IsWindowsDrivePath(folder) {
		folder = strings.ReplaceAll(folder, `\`, "/")
	}
	return path.Clean(folder)
}

// FolderWithin tells where a folder sits inside another one. Both are paths of the server, which may be a Windows PC.
func FolderWithin(holder, folder string) (string, bool) {
	holder, folder = strings.TrimSuffix(ServerPath(holder), "/")+"/", ServerPath(folder)
	if len(folder) <= len(holder) {
		return "", false
	}
	head, rest := folder[:len(holder)], folder[len(holder):]
	if head != holder && (!IsWindowsDrivePath(holder) || !strings.EqualFold(head, holder)) {
		return "", false
	}
	return rest, true
}

// HoldsFolder tells whether a folder is this one or sits inside it.
func HoldsFolder(holder, folder string) bool {
	_, inside := FolderWithin(holder, folder)
	return inside || SameFolder(holder, folder)
}

func SameFolder(one, other string) bool {
	one, other = ServerPath(one), ServerPath(other)
	return one == other || (IsWindowsDrivePath(one) && strings.EqualFold(one, other))
}
