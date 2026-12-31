package trial

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	composeTypes "github.com/compose-spec/compose-go/v2/types"

	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/types/v3"
)

// maxLinks bounds the links followed to reach one folder.
const maxLinks = 40

// cutLinks removes the links that would take a folder of the copy to the data of the original, or of anything else on the
// server. Docker follows them on its own, so nothing in the Compose files shows where they lead.
func (a *adaptation) cutLinks(ctx context.Context, adapted *composeTypes.Project, dir string, folders []types.ProjectFolder) error {
	for _, service := range adapted.Services {
		for _, volume := range service.Volumes {
			inside, own := projects.FolderWithin(a.folder, volume.Source)
			if volume.Type != composeTypes.VolumeTypeBind || !own || volume.ReadOnly {
				continue
			}
			link, err := strayLink(dir, inside)
			if err != nil {
				return fmt.Errorf("follow the folder %s of the copy: %w", inside, err)
			}
			if link == "" {
				continue
			}
			if slices.ContainsFunc(folders, func(folder types.ProjectFolder) bool { return folder.File && folder.ProjectPath == inside }) {
				return blocked(types.TrialObstacleFiles, "the file "+inside+" is kept elsewhere on the server")
			}
			if err = os.Remove(filepath.Join(dir, filepath.FromSlash(link))); err != nil {
				return fmt.Errorf("take the link %s out of the copy: %w", link, err)
			}
			if !slices.ContainsFunc(a.empty, func(folder string) bool { return folder == link || strings.HasPrefix(folder, link+"/") }) {
				a.empty = append(a.empty, link)
			}
		}
	}
	slices.Sort(a.empty)
	return ctx.Err()
}

// strayLink returns the first link on the way to a path of a folder that leads out of it, or nothing.
func strayLink(dir, inside string) (string, error) {
	for range maxLinks {
		link, next, err := followLink(dir, inside)
		if err != nil || link == "" {
			return "", err
		}
		if !filepath.IsLocal(next) {
			return link, nil
		}
		inside = next
	}
	return "", errors.New("too many links")
}

// followLink returns the first link on the way to a path of a folder, and the path it changes it to. Both are empty when
// there is none.
func followLink(dir, inside string) (string, string, error) {
	parts := strings.Split(path.Clean(filepath.ToSlash(inside)), "/")
	for index := range parts {
		link := path.Join(parts[:index+1]...)
		entry, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(link)))
		if errors.Is(err, fs.ErrNotExist) {
			return "", "", nil
		}
		if err != nil {
			return "", "", err
		}
		if entry.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		target, err := os.Readlink(filepath.Join(dir, filepath.FromSlash(link)))
		if err != nil {
			return "", "", err
		}
		target = filepath.ToSlash(target)
		if !path.IsAbs(target) && !filepath.IsAbs(target) {
			target = path.Join(path.Dir(link), target)
		}
		return link, path.Join(target, path.Join(parts[index+1:]...)), nil
	}
	return "", "", nil
}
