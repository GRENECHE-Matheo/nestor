//go:build !linux

package projects

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"kit.getarcane.app/acfs"
	"kit.getarcane.app/acfs/types"
)

// CheckDirectoryRemoval checks the directory boundary before changing the project.
func CheckDirectoryRemoval(ctx context.Context, path string) error {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) || path == filepath.Dir(path) {
		return fs.ErrInvalid
	}
	entry, err := (acfs.Host{}).Stat(ctx, path, types.StatOptions{})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if entry.IsSymlink || !entry.IsDirectory {
		return fs.ErrPermission
	}
	return nil
}
