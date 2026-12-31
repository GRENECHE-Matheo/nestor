package origin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"
)

type (
	// taken is a file that an app takes along from its repository.
	taken struct {
		// place is where it goes in the folder of the app, and source where it is in the repository.
		place  string
		source string
		mode   fs.FileMode
	}

	// Undo puts back the files that a change of version replaced.
	Undo func(ctx context.Context) error
)

const (
	documentMode = 0o644
	programMode  = 0o755
	folderMode   = 0o755
)

// taken lists the files that an app takes along. The links are left out: they may lead anywhere on the server.
func (c *Checkout) taken(ctx context.Context, app App) ([]taken, error) {
	var found []taken
	size := int64(0)
	add := func(entry acfstypes.Entry, place string) error {
		size += entry.Size
		if len(found) == mostCopied || size > largestCopy {
			return unsupported("it takes along too many files of the repository")
		}
		if clean := path.Clean(place); clean == envFile || composeFile.MatchString(clean) {
			return unsupported("it reads its own settings file, " + clean)
		}
		mode := fs.FileMode(documentMode)
		if entry.UnixMode&0o111 != 0 {
			mode = programMode
		}
		found = append(found, taken{place: place, source: entry.Path, mode: mode})
		return nil
	}
	for place, source := range app.files {
		entry, err := c.root().Stat(ctx, "/"+source, acfstypes.StatOptions{})
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", source, err)
		}
		if !entry.IsDirectory {
			err = add(entry, place)
			if err != nil {
				return nil, err
			}
			continue
		}
		if _, err = c.root().Walk(ctx, "/"+source, acfstypes.WalkOptions{}, func(child acfstypes.Entry) error {
			switch {
			case child.IsDirectory && child.Name == ".git":
				return fs.SkipDir
			case child.IsDirectory || child.IsSymlink:
				return nil
			}
			return add(child, path.Join(place, strings.TrimPrefix(child.Path, "/"+source)))
		}); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(found, func(a, b taken) int { return strings.Compare(a.place, b.place) })
	return found, nil
}

// Write puts the files that an app takes along in its folder.
func (c *Checkout) Write(ctx context.Context, app App, dir string) error {
	files, err := c.taken(ctx, app)
	if err != nil {
		return err
	}
	target := acfs.Root{Path: dir}
	for _, file := range files {
		written, readErr := c.root().ReadFile(ctx, file.source)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", file.source, readErr)
		}
		err = put(ctx, target, file, written)
		if err != nil {
			return err
		}
	}
	return nil
}

func put(ctx context.Context, target acfs.Root, file taken, written []byte) error {
	if err := target.MkdirAll(ctx, path.Dir("/"+file.place), folderMode); err != nil {
		return fmt.Errorf("make the folder of %s: %w", file.place, err)
	}
	if err := target.Write(ctx, "/"+file.place, written, acfs.WriteOptions{Mode: file.mode}); err != nil {
		return fmt.Errorf("write %s: %w", file.place, err)
	}
	return nil
}

// Replace brings the files of another version of an app. Those that the person changed since they were brought stay as they are.
func (c *Checkout) Replace(ctx context.Context, app App, before *Checkout, former App, dir string) (Undo, error) {
	nothing := func(context.Context) error { return nil }
	files, err := c.taken(ctx, app)
	if err != nil {
		return nothing, err
	}
	brought := map[string]string{}
	if before != nil {
		known, listErr := before.taken(ctx, former)
		if listErr != nil {
			return nothing, listErr
		}
		for _, file := range known {
			brought[file.place] = file.source
		}
	}
	target := acfs.Root{Path: dir}
	var undone []func(ctx context.Context) error
	undo := func(ctx context.Context) error {
		var failed []error
		for _, step := range slices.Backward(undone) {
			failed = append(failed, step(ctx))
		}
		return errors.Join(failed...)
	}
	for _, file := range files {
		written, readErr := c.root().ReadFile(ctx, file.source)
		if readErr != nil {
			return undo, fmt.Errorf("read %s: %w", file.source, readErr)
		}
		current, readErr := target.ReadFile(ctx, "/"+file.place)
		missing := errors.Is(readErr, fs.ErrNotExist)
		if readErr != nil && !missing || bytes.Equal(current, written) && !missing {
			// A folder or a link of the person took its place, or nothing changes.
			continue
		}
		if !missing {
			source := brought[file.place]
			if source == "" {
				continue
			}
			if original, originalErr := before.root().ReadFile(ctx, source); originalErr != nil || !bytes.Equal(original, current) {
				continue
			}
		}
		undone = append(undone, func(ctx context.Context) error {
			if missing {
				return target.Remove(ctx, "/"+file.place)
			}
			return put(ctx, target, file, current)
		})
		err = put(ctx, target, file, written)
		if err != nil {
			return undo, err
		}
	}
	return undo, nil
}
