package sharing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	mobyMount "github.com/moby/moby/api/types/mount"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"
	"kit.getarcane.app/docker"
	"kit.getarcane.app/updater/labels"

	"getarcane.dev/arcane/v3/internal/backup"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/arcane/v3/pkg/volumes"
	"getarcane.dev/types/v3"
)

// guard knows the folders that must not be shared: whoever could write there would command the server.
type guard struct {
	// uses names the apps that keep files in a folder.
	uses map[string][]string
	// settings are the folders that hold the settings of an app or of Nestor. What is inside one may be shared.
	settings []string
	// stores are Docker's and Nestor's own data. Nothing inside may be shared either.
	stores []string
}

const (
	refusedSystem   = "system"
	refusedSettings = "settings"
	// listed bounds how many folders are shown at once.
	listed = 1000
	// readFolder prints the group of the folder, then the name of each one inside. A link would lead elsewhere from there.
	readFolder = `cd /folder || exit 9
printf '%s\0' "$(stat -c %g .)"
for entry in *; do
	if test -d "$entry" && ! test -L "$entry"; then printf '%s\0' "$entry"; fi
done`
)

var (
	// closedFolders belong to the server, whatever is inside.
	closedFolders = []string{
		"/etc", "/usr", "/root", "/boot", "/lost+found", "/var/backups", "/var/cache", "/var/lib", "/var/lock", "/var/log", "/var/mail", "/var/spool", "/var/tmp",
	}
	// peopleFolders hold the own folder of each account of the server.
	peopleFolders = []string{"/home", "/var/home"}
	// innerFolders are what the apps usually call the folders that nobody wants to open: settings, databases, logs.
	innerFolders = regexp.MustCompile(`(?i)^(?:conf(?:igs?)?|settings|db|database|(?:my)?sql|mariadb|postgres(?:ql)?|pgdata|redis|cache|logs?|te?mp|certs?|ssl|secrets?|scripts?)$`)
)

func (g guard) closed(folder string) bool {
	inside := func(holder string) bool { return projects.HoldsFolder(holder, folder) }
	if slices.ContainsFunc(closedFolders, inside) || slices.ContainsFunc(g.stores, inside) {
		return true
	}
	// /var is part of the server, but not all that is inside.
	return projects.IsSystemFolder(folder) && projects.IsSystemFolder(path.Join(folder, "any"))
}

// refusal tells why a folder cannot be shared, if so.
func (g guard) refusal(folder string) string {
	// Someone's own folder holds the keys and the commands of their account, and so do the hidden ones inside.
	if strings.Contains(folder, "/.") || g.closed(folder) || projects.IsSystemFolder(folder) || slices.Contains(peopleFolders, folder) || slices.Contains(peopleFolders, path.Dir(folder)) {
		return refusedSystem
	}
	holds := func(kept string) bool { return projects.HoldsFolder(folder, kept) }
	if slices.ContainsFunc(g.settings, holds) || slices.ContainsFunc(g.stores, holds) {
		return refusedSettings
	}
	return ""
}

func (s *SharingService) guard(ctx context.Context) (guard, error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return guard{}, err
	}
	containers, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return guard{}, fmt.Errorf("list containers: %w", err)
	}
	info, err := cli.Info(ctx, mobyClient.InfoOptions{})
	if err != nil {
		return guard{}, fmt.Errorf("read where Docker keeps its data: %w", err)
	}
	known, err := s.projects.ListAllProjects(ctx)
	if err != nil {
		return guard{}, err
	}
	mounts, err := projects.GetCurrentContainerMounts(ctx, cli)
	// Without them, nothing tells where Nestor's own data is.
	if err != nil && selfcontainer.RunningInContainer() {
		return guard{}, fmt.Errorf("read where Nestor keeps its data: %w", err)
	}
	found := guard{uses: map[string][]string{}, stores: []string{info.Info.DockerRootDir}}
	add := func(to *[]string, folder string) {
		if strings.HasPrefix(folder, "/") {
			*to = append(*to, projects.ServerPath(folder))
		}
	}
	for _, mounted := range mounts {
		switch mounted.Destination {
		case "/app/data", "/backups":
			add(&found.stores, mounted.Source)
		}
	}
	for index := range known {
		add(&found.settings, known[index].Path)
		add(&found.settings, projects.ResolveHostPath(mounts, known[index].Path).OrEmpty())
	}
	for _, c := range containers.Items {
		if volumes.IsHelperContainer(c) {
			continue
		}
		add(&found.settings, c.Labels["com.docker.compose.project.working_dir"])
		app := docker.ComposeProjectLabel(c.Labels)
		if labels.IsArcaneContainer(c.Labels) || app == composeProject {
			continue
		}
		app = kit.Ternary(app == "", docker.ContainerNameFromNames(c.Names), app)
		for _, mounted := range c.Mounts {
			if mounted.Type == mobyMount.TypeBind && !slices.Contains(found.uses[mounted.Source], app) {
				found.uses[mounted.Source] = append(found.uses[mounted.Source], app)
			}
		}
	}
	return found, nil
}

// Folders lists the folders inside one of the server, or where to start.
func (s *SharingService) Folders(ctx context.Context, folder string) (types.ServerFolders, error) {
	start := folder == ""
	if start {
		folder = "/"
	}
	if !path.IsAbs(folder) || path.Clean(folder) != folder {
		return types.ServerFolders{}, errFolder
	}
	limits, err := s.guard(ctx)
	if err != nil {
		return types.ServerFolders{}, err
	}
	if limits.closed(folder) && folder != "/" {
		return types.ServerFolders{}, errRefused
	}
	names, _, err := s.read(ctx, folder)
	if err != nil {
		return types.ServerFolders{}, err
	}
	found := types.ServerFolders{Path: folder, Refused: limits.refusal(folder), Folders: []types.ServerFolder{}, Suggested: []types.ServerFolder{}}
	for _, name := range names {
		inside := path.Join(folder, name)
		if checkFolder(inside) != nil || limits.closed(inside) {
			continue
		}
		if len(found.Folders) == listed {
			found.Truncated = true
			break
		}
		found.Folders = append(found.Folders, types.ServerFolder{Path: inside, Refused: limits.refusal(inside), UsedBy: limits.uses[inside]})
	}
	if start {
		found.Suggested, err = s.suggested(ctx, limits)
	}
	return found, err
}

// suggested lists the folders Nestor made for shares that are gone, then those the apps use.
func (s *SharingService) suggested(ctx context.Context, limits guard) ([]types.ServerFolder, error) {
	current, held, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	made, err := foldersMade(held)
	if err != nil {
		return nil, err
	}
	folders := []types.ServerFolder{}
	for _, name := range made {
		own := ownFolders + name
		if !slices.ContainsFunc(current.Shares, func(shared share) bool { return shared.Folder == own }) {
			folders = append(folders, types.ServerFolder{Path: own})
		}
	}
	for _, source := range slices.Sorted(maps.Keys(limits.uses)) {
		// A name with an extension is most often a file of settings.
		if checkFolder(source) == nil && path.Ext(source) == "" && !innerFolders.MatchString(path.Base(source)) && limits.refusal(source) == "" {
			folders = append(folders, types.ServerFolder{Path: source, UsedBy: limits.uses[source]})
		}
	}
	return folders, nil
}

// foldersMade names the folders Nestor made for sharing, those no longer shared included.
func foldersMade(held *project.Project) ([]string, error) {
	if held == nil {
		return nil, nil
	}
	entries, err := os.ReadDir(filepath.Join(held.Path, filepath.FromSlash(ownFolders)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("list the folders made for sharing: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// read names the folders inside one of the server, and the group it belongs to. A helper container that sees nothing
// else, and cannot change it, looks at it.
func (s *SharingService) read(ctx context.Context, folder string) (names []string, group int, err error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, 0, err
	}
	helper, err := volumes.ResolveHelperImage(ctx, cli, volumes.ToolsImage(s.settings.GetSettingsConfig().ToolsImageRegistry.Value))
	if err != nil {
		return nil, 0, err
	}
	id, remove, err := backup.StartHelper(ctx, s.docker, helper, []mobyMount.Mount{{Type: mobyMount.TypeBind, Source: folder, Target: "/folder", ReadOnly: true}})
	if err != nil {
		if folderGone(err) {
			return nil, 0, errGone
		}
		return nil, 0, err
	}
	defer remove()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, s.docker.CallTimeout(dockerInternal.TimeoutDockerAPI))
	defer cancel()
	if outputErr := backup.HelperOutput(ctx, cli, id, &out, "sh", "-c", readFolder); outputErr != nil {
		// The script only leaves early when this is a file.
		if ctx.Err() == nil {
			outputErr = errors.Join(errFolder, outputErr)
		}
		return nil, 0, fmt.Errorf("read the folder: %w", outputErr)
	}
	names = strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00")
	group, err = strconv.Atoi(names[0])
	return names[1:], group, err
}

func folderGone(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "bind source path does not exist") || strings.Contains(text, "no such file or directory")
}
