//go:build linux

package projects

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/acfs/types"
)

// CheckDirectoryRemoval catches protected data folders before Compose takes the app down.
// Never follow an app-created symlink or cross a mount to remove files.
func CheckDirectoryRemoval(ctx context.Context, path string) error {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) || path == filepath.Dir(path) {
		return fs.ErrInvalid
	}
	var parent unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, filepath.Dir(path), unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID, &parent); err != nil {
		return err
	}
	writable := func(dir string) error {
		var stat unix.Statx_t
		if err := unix.Statx(unix.AT_FDCWD, dir, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID|unix.STATX_MODE, &stat); err != nil {
			return err
		}
		if stat.Mnt_id != parent.Mnt_id || stat.Mode&unix.S_IFMT != unix.S_IFDIR {
			return fs.ErrPermission
		}
		return unix.Faccessat(unix.AT_FDCWD, dir, unix.W_OK|unix.X_OK, unix.AT_EACCESS)
	}
	if err := writable(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := writable(filepath.Dir(path)); err != nil {
		return err
	}
	_, err := (acfs.Root{Path: path}).Walk(ctx, "/", types.WalkOptions{}, func(child types.Entry) error {
		if !child.IsDirectory || child.IsSymlink {
			return nil
		}
		return writable(filepath.Join(path, filepath.FromSlash(child.Path)))
	})
	return err
}
