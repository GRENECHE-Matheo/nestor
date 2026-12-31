package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"uuid"

	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

// A project restored as new gets back the folders it keeps outside its own one, when this server lacks them. An empty
// folder may be where an unplugged disk goes, and that disk may come back at any moment: the restore writes to a folder
// of its own inside the place, a stage, whose contents only move up once all of them are there and if the place is still
// vacant. Nothing else in a place is ever removed.

const (
	stagePrefix = ".nestor-restore-"
	// atPlaceTools serve the place of a folder, or of a single file in the folder that holds it. Docker leaves an empty
	// folder where an app mounted a file that is gone. The helper image has no echo, and its find knows no negation.
	atPlaceTools = `place=/place stage=$1 name=$2
taken() {
	if test -n "$name"; then
		rmdir "$place/$name" 2>/dev/null
		test -L "$place/$name" || test -d "$place/$name" || test -s "$place/$name"
	else
		found=$(find "$place" -mindepth 1 -maxdepth 1 -name '` + stagePrefix + `*' -o -print) || exit 1
		test -n "$found"
	fi
}
clean() {
	rm -rf "$place/$stage${name:+/$name}" || exit 1
	rmdir "$place/$stage" 2>/dev/null || :
}
`
	// lookAtPlace also removes what a restore that was cut short left there.
	lookAtPlace = atPlaceTools + `if taken; then printf taken; else rm -rf "$place"/` + stagePrefix + `*; fi`
	landAtPlace = atPlaceTools + `if ! test -e "$place/$stage/$name"; then
	printf hidden
elif taken; then
	printf taken
	clean
elif test -n "$name"; then
	mv "$place/$stage/$name" "$place/$name" || exit 1
	clean
else
	for entry in "$place/$stage"/* "$place/$stage"/.[!.]* "$place/$stage"/..?*; do
		if test -e "$entry" || test -L "$entry"; then mv "$entry" "$place/" || exit 1; fi
	done
	chown "$(stat -c %u:%g "$place/$stage")" "$place" 2>/dev/null
	chmod "$(stat -c %a "$place/$stage")" "$place" 2>/dev/null
	rmdir "$place/$stage"
fi`
	cleanAtPlace = atPlaceTools + "clean"
)

// fillVacant lets a restore write the folders that a new project does not find on this server, or finds empty.
func (s *Service) fillVacant(
	ctx context.Context, dockerClient *mobyClient.Client, manifest types.ProjectManifest, root string, opts types.ProjectBackupRestore,
	write func(ctx context.Context, folders []types.ProjectFolder, stage string) error,
) error {
	apart := apartFolders(manifest.Folders)
	if len(apart) == 0 {
		return write(ctx, nil, "")
	}
	// Two restores never fill the same place at once.
	held, letGo, err := s.deps.Repository.HoldLocal(ctx)
	if err != nil {
		return err
	}
	defer letGo()
	vacant, err := s.vacantFolders(ctx, dockerClient, apart, root, opts)
	if err != nil {
		return err
	}
	stage := stagePrefix + uuid.New().String()
	restoreErr := write(held, vacant, stage)
	settled := context.WithoutCancel(ctx)
	for _, folder := range vacant {
		if restoreErr != nil {
			if _, cleanErr := s.atPlace(settled, dockerClient, cleanAtPlace, stage, folder); cleanErr != nil {
				restoreErr = errors.Join(restoreErr, fmt.Errorf("remove what the restore wrote to folder %s: %w", folder.Path, cleanErr))
			}
			continue
		}
		answer, landErr := s.atPlace(settled, dockerClient, landAtPlace, stage, folder)
		switch {
		case landErr != nil:
			err = errors.Join(err, fmt.Errorf("put folder %s in place: %w", folder.Path, landErr))
		case answer == "taken":
			reportLeft(settled, opts, folder, "something else was put there during the restore")
		case answer == "hidden":
			reportLeft(settled, opts, folder, "a disk came back there during the restore, which wrote below it, to "+stage)
		}
	}
	return errors.Join(restoreErr, err)
}

func (s *Service) vacantFolders(
	ctx context.Context, dockerClient *mobyClient.Client, apart []types.ProjectFolder, root string, opts types.ProjectBackupRestore,
) ([]types.ProjectFolder, error) {
	running, err := volumes.ListRunningContainers(ctx, dockerClient)
	if err != nil {
		return nil, err
	}
	var vacant []types.ProjectFolder
	for _, folder := range apart {
		folder.Path = locate(folder, root)
		// The folder that holds it comes back with its link.
		linked := slices.ContainsFunc(vacant, func(holder types.ProjectFolder) bool {
			_, inside := projects.FolderWithin(holder.Path, folder.Path)
			return inside
		})
		var why string
		if opts.FoldersElsewhere && folder.ProjectPath == "" {
			continue
		}
		switch {
		case projects.IsSystemFolder(folder.Path):
			why = "it is part of the server itself"
		case linked || (folder.File && folder.ProjectPath != ""):
			why = "only a link leads to it"
		case folder.ProjectPath == "" && !opts.MayWriteFolders:
			why = "restoring it requires " + authz.PermProjectsRestore
		case len(otherWriters(folder.Path, "", running)) > 0:
			why = "a running app uses the one on the server"
		default:
			answer, lookErr := s.atPlace(ctx, dockerClient, lookAtPlace, "", folder)
			if lookErr == nil && answer == "" {
				vacant = append(vacant, folder)
				continue
			}
			why = "the one on the server holds data already"
			if lookErr != nil {
				why = lookErr.Error()
			}
		}
		reportLeft(ctx, opts, folder, why)
	}
	return vacant, nil
}

func reportLeft(ctx context.Context, opts types.ProjectBackupRestore, folder types.ProjectFolder, why string) {
	opts.Report(ctx, fmt.Sprintf("Folder %s was left as it is: %s", folder.Path, why))
}

// atPlace runs a script where a folder goes, which it creates when it can, and returns what the script answers.
func (s *Service) atPlace(ctx context.Context, dockerClient *mobyClient.Client, script, stage string, folder types.ProjectFolder) (string, error) {
	image, err := volumes.ResolveHelperImage(ctx, dockerClient, volumes.ToolsImage(s.deps.Settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return "", err
	}
	source, name := folder.Path, ""
	if folder.File {
		source, name = path.Split(projects.ServerPath(folder.Path))
	}
	helperID, remove, err := backup.StartHelper(ctx, s.deps.Docker, image, []mobyMount.Mount{{
		Type: mobyMount.TypeBind, Source: path.Clean(source), Target: "/place", BindOptions: &mobyMount.BindOptions{CreateMountpoint: true},
	}})
	if err != nil {
		return "", err
	}
	defer remove()
	var out bytes.Buffer
	err = backup.HelperOutput(ctx, dockerClient, helperID, &out, "sh", "-c", script, "sh", stage, name)
	return strings.TrimSpace(out.String()), err
}

// staged returns where a restore writes folders before they move to their places.
func staged(folders []types.ProjectFolder, stage string) []types.ProjectFolder {
	if stage == "" {
		return folders
	}
	aside := slices.Clone(folders)
	for index, folder := range aside {
		if folder.File {
			holder, name := path.Split(projects.ServerPath(folder.Path))
			aside[index].Path = path.Join(holder, stage, name)
		} else {
			aside[index].Path = path.Join(folder.Path, stage)
		}
	}
	return aside
}

// createFiles makes sure the single files a restore writes exist: Docker mounts a file only when it does.
func (s *Service) createFiles(ctx context.Context, dockerClient *mobyClient.Client, folders []types.ProjectFolder) error {
	command := []string{"sh", "-c", `for file; do test -e "$file" || : > "$file" || exit 1; done`, "sh"}
	var mounts []mobyMount.Mount
	for _, folder := range folders {
		if folder.File {
			target := path.Join("/holders", folder.Key)
			command = append(command, path.Join(target, path.Base(projects.ServerPath(folder.Path))))
			mounts = append(mounts, mobyMount.Mount{
				Type: mobyMount.TypeBind, Source: path.Dir(projects.ServerPath(folder.Path)), Target: target, BindOptions: &mobyMount.BindOptions{CreateMountpoint: true},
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
