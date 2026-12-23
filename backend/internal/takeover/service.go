// Package takeover lets Nestor take over an app started outside it (by another tool, or by hand): Nestor writes a
// compose project that runs the same containers, with the same storage and networks, then swaps the old containers for
// the new ones. The old containers are only removed once the new ones run; if they do not, the old ones are put back.
package takeover

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/minecraft"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/pkg/httpx"
	"getarcane.dev/arcane/v3/pkg/projects"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/types/v3"
)

type (
	TakeoverService struct {
		docker    *dockerInternal.DockerClientService
		projects  *project.ProjectService
		minecraft *minecraft.MinecraftService
		// mu keeps one take-over at a time.
		mu sync.Mutex
	}

	// draft is what a take-over needs beyond its plan.
	draft struct {
		server  *mobyContainer.InspectResponse
		compose string
		members []mobyContainer.InspectResponse
		files   []stackFile
	}
)

const (
	projectLabel     = composeLabelPrefix + "project"
	configFilesLabel = composeLabelPrefix + "project.config_files"
	swarmLabel       = "com.docker.swarm.service.id"
	// oldSuffix names the old containers while the new ones start.
	oldSuffix = "-avant-nestor"
	// backupsDir keeps the copy of a Minecraft world made before taking the server over.
	backupsDir = "data/minecraft-backups"
	// startTimeout is how long the new containers have to run (and be healthy, when the image checks it).
	startTimeout = 5 * time.Minute
	// steadyFor is how long a container without health check must keep running to count as started.
	steadyFor = 15 * time.Second
	// serverStopTimeout leaves a Minecraft server time to save before it stops.
	serverStopTimeout = 60
	// defaultStopTimeout is how long Docker waits for a container to stop, unless told otherwise.
	defaultStopTimeout = 10
	// keptBackups is how many copies of one server's world Nestor keeps from take-overs.
	keptBackups = 2
	// maxStackFiles bounds what Nestor reads of the files stacks copied into their containers.
	maxStackFiles = 64 << 20
	// maxBackupBytes caps world backup archiving to prevent disk exhaustion during takeover.
	maxBackupBytes = 10 << 30
)

var (
	projectNameCharacters = regexp.MustCompile(`[^a-z0-9_-]+`)

	// packClient validates remote destinations and redirects against private/loopback/metadata IP ranges (SSRF protection).
	packClient = newPackClient()

	// gatewayPackClient is only used for same-host NAT-hairpinning fallback when an already-validated public HTTP pack
	// address times out; it never follows redirects.
	gatewayPackClient = &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	errBlocked       = common.Classify(common.ErrConflict, errors.New("this app cannot be taken over"))
	errPlayersOnline = common.Classify(common.ErrConflict, errors.New("players are online: confirm to disconnect them"))
	errNotStarted    = errors.New("the new containers did not start")
)

func newPackClient() *http.Client {
	base := &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			ResponseHeaderTimeout: 20 * time.Second,
		},
	}
	safe, err := httpx.NewSafeOutboundHTTPClient(base, nil)
	if err != nil {
		return base
	}
	return safe
}

func NewTakeoverService(docker *dockerInternal.DockerClientService, projectService *project.ProjectService, minecraftService *minecraft.MinecraftService) *TakeoverService {
	return &TakeoverService{docker: docker, projects: projectService, minecraft: minecraftService}
}

// List returns the apps that run outside Nestor: one entry per compose project, or per container on its own.
func (s *TakeoverService) List(ctx context.Context) ([]types.TakeoverApp, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	selfProject, selfID := s.self(ctx)
	apps := []types.TakeoverApp{}
	byProject := map[string]int{}
	for _, summary := range listed.Items {
		name := strings.TrimPrefix(firstOf(summary.Names), "/")
		if summary.ID == selfID || summary.Labels[selfcontainer.InternalResourceLabel] == "true" || summary.Labels[swarmLabel] != "" || strings.HasSuffix(name, oldSuffix) {
			continue
		}
		projectName := summary.Labels[projectLabel]
		if projectName != "" {
			if projectName == selfProject || s.managed(ctx, projectName) {
				continue
			}
			if index, seen := byProject[projectName]; seen {
				apps[index].Containers = append(apps[index].Containers, name)
				continue
			}
			byProject[projectName] = len(apps)
		}
		apps = append(apps, types.TakeoverApp{
			ContainerID: summary.ID,
			Name:        cmp.Or(projectName, name),
			Project:     projectName,
			Manager:     managerOf(summary.Labels),
			Containers:  []string{name},
		})
	}
	slices.SortFunc(apps, func(a, b types.TakeoverApp) int { return strings.Compare(a.Name, b.Name) })
	return apps, nil
}

// Plan says what taking over the app of a container does, without doing anything.
func (s *TakeoverService) Plan(ctx context.Context, containerID string) (types.TakeoverPlan, error) {
	plan, _, err := s.plan(ctx, containerID)
	return plan, err
}

func (s *TakeoverService) plan(ctx context.Context, containerID string) (types.TakeoverPlan, draft, error) {
	target, err := s.inspect(ctx, containerID)
	if err != nil {
		return types.TakeoverPlan{}, draft{}, err
	}
	labels := map[string]string{}
	if target.Config != nil && target.Config.Labels != nil {
		labels = target.Config.Labels
	}
	oldProject := labels[projectLabel]
	plan := types.TakeoverPlan{Project: oldProject, Manager: managerOf(labels), Containers: []string{}}
	selfProject, selfID := s.self(ctx)
	switch {
	case target.ID == selfID || (oldProject != "" && oldProject == selfProject):
		plan.Blocked = "self"
	case labels[selfcontainer.InternalResourceLabel] == "true":
		plan.Blocked = "internal"
	case labels[swarmLabel] != "":
		plan.Blocked = "swarm"
	case oldProject != "" && s.managed(ctx, oldProject):
		plan.Blocked = "managed"
	}
	if plan.Blocked != "" {
		plan.Name = cmp.Or(oldProject, containerName(target))
		return plan, draft{}, nil
	}

	members := []mobyContainer.InspectResponse{target}
	if oldProject != "" {
		if members, err = s.projectContainers(ctx, oldProject); err != nil {
			return types.TakeoverPlan{}, draft{}, err
		}
	}
	images := map[string]imageDefaults{}
	leaveOut := map[string][]string{}
	copied := map[string][]stackFile{}
	var work draft
	work.members = members
	for i := range members {
		member := members[i]
		plan.Containers = append(plan.Containers, containerName(member))
		if member.State != nil && member.State.Running {
			plan.Running = true
		}
		if _, known := images[member.Image]; !known {
			inspected, imageErr := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ImageInspectResult, error) {
				return cli.ImageInspect(ctx, member.Image)
			})
			if imageErr != nil {
				return types.TakeoverPlan{}, draft{}, fmt.Errorf("read the image of %s: %w", containerName(member), imageErr)
			}
			images[member.Image] = defaultsOf(inspected.InspectResponse)
		}
		if copied[member.ID], err = s.stackFiles(ctx, member); err != nil {
			return types.TakeoverPlan{}, draft{}, fmt.Errorf("read the files the stack copied into %s: %w", containerName(member), err)
		}
		if minecraft.IsServer(member) && work.server == nil {
			work.server = &members[i]
			plan.Minecraft = true
			plan.Pack = s.minecraft.ConfiguredPack(ctx, member)
			// Nestor takes the pack over: the configuration no longer sets it.
			leaveOut[member.ID] = minecraft.PackVariables
			if member.State != nil && member.State.Running && !member.State.Paused {
				plan.Players = s.minecraft.PlayersOnline(ctx, member.ID)
			}
		}
	}
	if plan.Name, err = s.projectName(ctx, oldProject, members); err != nil {
		return types.TakeoverPlan{}, draft{}, err
	}
	file, notes := buildCompose(plan.Name, members, images, leaveOut, copied)
	if work.compose, err = file.render(); err != nil {
		return types.TakeoverPlan{}, draft{}, err
	}
	work.files = file.Files
	plan.Compose = work.compose
	plan.Notes = notes
	return plan, work, nil
}

// Take takes the app of a container over: Nestor keeps it as one of its projects, with the same containers, storage
// and networks. A Minecraft server's world is copied first, and its pack is taken over with it.
func (s *TakeoverService) Take(ctx context.Context, actor types.Actor, containerID string, input types.TakeoverInput) (types.TakeoverResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The swap goes to its end even when the page that asked for it goes away.
	ctx = context.WithoutCancel(ctx)
	plan, work, err := s.plan(ctx, containerID)
	if err != nil {
		return types.TakeoverResult{}, err
	}
	if plan.Blocked != "" {
		return types.TakeoverResult{}, common.Classify(common.ErrConflict, fmt.Errorf("%w: %s", errBlocked, plan.Blocked))
	}
	if len(plan.Players) > 0 && !input.Confirm {
		return types.TakeoverResult{}, common.Classify(common.ErrConflict, fmt.Errorf("%w: %s", errPlayersOnline, strings.Join(plan.Players, ", ")))
	}
	result := types.TakeoverResult{ProjectName: plan.Name, Notes: plan.Notes}

	// Nothing has changed yet: the project is written first, so a mistake in it stops everything here.
	files, uploads := projectFiles(work.files)
	created, err := s.projects.CreateProject(ctx, project.CreateProjectOptions{
		Name:           plan.Name,
		ComposeContent: work.compose,
		Manifest:       files,
		Uploads:        uploads,
		Actor:          actor,
	})
	if err != nil {
		return types.TakeoverResult{}, fmt.Errorf("write the project: %w", err)
	}
	result.ProjectID = created.ID
	dropProject := func() {
		if destroyErr := s.projects.DestroyProject(ctx, created.ID, types.ProjectDestroyOptions{RemoveFiles: true}, actor); destroyErr != nil {
			slog.WarnContext(ctx, "Could not remove the project of a failed take-over", "project", plan.Name, "error", destroyErr)
		}
	}
	if err = keepRunnable(created.Path, work.files); err != nil {
		dropProject()
		return types.TakeoverResult{}, err
	}

	var packFile *os.File
	if work.server != nil {
		if result.Backup, err = s.backupWorld(ctx, *work.server); err != nil {
			dropProject()
			return types.TakeoverResult{}, fmt.Errorf("copy the world first: %w", err)
		}
		if plan.Pack != nil {
			packFile, err = downloadPack(ctx, plan.Pack.URL)
			if err != nil {
				result.PackError = err.Error()
			} else {
				defer func() {
					_ = packFile.Close()
					_ = os.Remove(packFile.Name())
				}()
			}
		}
	}

	wasRunning := map[string]bool{}
	for _, member := range work.members {
		wasRunning[member.ID] = member.State != nil && member.State.Running
	}
	if err = s.stopAll(ctx, work.members); err != nil {
		s.restartOld(ctx, work.members, wasRunning, actor)
		dropProject()
		return types.TakeoverResult{}, err
	}

	var sharing *minecraft.SharingState
	if packFile != nil {
		if input.SharePacks && plan.Pack.ShareAddress != "" {
			state, shareErr := s.minecraft.ShareAt(ctx, actor, plan.Pack.ShareAddress, plan.Pack.SharePort)
			if shareErr != nil {
				result.Notes = append(result.Notes, "packs sharing: "+shareErr.Error())
			} else {
				sharing = &state
			}
		}
		// Written through the old container, stopped, which sees the same files: the new one starts with the pack.
		if _, err = packFile.Seek(0, io.SeekStart); err == nil {
			err = s.minecraft.AdoptPack(ctx, work.server.ID, containerName(*work.server), path.Base(packURLPath(plan.Pack.URL)), packFile, plan.Pack.Required)
		}
		if err != nil {
			result.PackError = err.Error()
		} else {
			result.PackTaken = true
		}
	}

	if err = s.swap(ctx, actor, created.ID, plan.Name, work.members); err != nil {
		if sharing != nil {
			s.minecraft.RestoreSharing(ctx, actor, *sharing)
		}
		s.restartOld(ctx, work.members, wasRunning, actor)
		dropProject()
		return types.TakeoverResult{}, err
	}
	if started, listErr := s.projectContainers(ctx, plan.Name); listErr == nil {
		result.Containers = map[string]string{}
		for _, container := range started {
			result.Containers[containerName(container)] = container.ID
		}
		// An app that was stopped stays stopped: it was only started to check it runs.
		if !plan.Running {
			_ = s.stopAll(ctx, started)
		}
	}
	return result, nil
}

// swap renames the old containers, starts the new ones and, once they run, removes the old ones.
func (s *TakeoverService) swap(ctx context.Context, actor types.Actor, projectID, name string, members []mobyContainer.InspectResponse) error {
	for _, member := range members {
		if err := s.rename(ctx, member.ID, containerName(member)+oldSuffix); err != nil {
			return err
		}
	}
	deployErr := s.projects.DeployProject(ctx, projectID, actor, &types.ProjectDeployOptions{PullPolicy: "missing"})
	if deployErr == nil {
		deployErr = s.waitStarted(ctx, name, len(members))
	}
	if deployErr != nil {
		if downErr := s.projects.DownProject(ctx, projectID, actor); downErr != nil {
			slog.WarnContext(ctx, "Could not stop the new containers of a failed take-over", "error", downErr)
		}
		return fmt.Errorf("%w: %w", errNotStarted, deployErr)
	}
	for _, member := range members {
		if _, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerRemoveResult, error) {
			// The volumes stay: the new containers use them.
			return cli.ContainerRemove(ctx, member.ID, mobyClient.ContainerRemoveOptions{})
		}); err != nil && !errdefs.IsNotFound(err) {
			slog.WarnContext(ctx, "Could not remove an old container after a take-over", "container", containerName(member), "error", err)
		}
	}
	return nil
}

// waitStarted waits until the containers of the new project run, and are healthy when their image checks it.
func (s *TakeoverService) waitStarted(ctx context.Context, name string, expected int) error {
	deadline := time.Now().Add(startTimeout)
	steadySince := map[string]time.Time{}
	for {
		members, err := s.projectContainers(ctx, name)
		if err != nil {
			return err
		}
		pending := 0
		if len(members) < expected {
			pending++
		}
		for _, member := range members {
			memberName := containerName(member)
			state := member.State
			switch {
			case state == nil || state.Status == "exited" || state.Status == "dead" || state.Status == "created":
				return fmt.Errorf("%s stopped right after starting", memberName)
			case state.Restarting:
				return fmt.Errorf("%s keeps restarting", memberName)
			case state.Health != nil && state.Health.Status == "unhealthy":
				return fmt.Errorf("%s is not healthy", memberName)
			case state.Health != nil && state.Health.Status == "healthy":
			case state.Health != nil:
				pending++
			default:
				if _, seen := steadySince[member.ID]; !seen {
					steadySince[member.ID] = time.Now()
				}
				if time.Since(steadySince[member.ID]) < steadyFor {
					pending++
				}
			}
		}
		if pending == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("still not ready after 5 minutes")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

// restartOld puts the old containers back: their names, and running when they ran.
func (s *TakeoverService) restartOld(ctx context.Context, members []mobyContainer.InspectResponse, wasRunning map[string]bool, actor types.Actor) {
	for _, member := range members {
		if err := s.rename(ctx, member.ID, containerName(member)); err != nil {
			slog.WarnContext(ctx, "Could not give an old container its name back", "container", containerName(member), "error", err)
		}
	}
	for _, member := range members {
		if !wasRunning[member.ID] {
			continue
		}
		if _, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerStartResult, error) {
			return projects.KeepNetworks(cli).ContainerStart(ctx, member.ID, mobyClient.ContainerStartOptions{})
		}); err != nil {
			slog.ErrorContext(ctx, "Could not start an old container again after a failed take-over", "container", containerName(member), "error", err, "actor", actor.Username)
		}
	}
}

func (s *TakeoverService) stopAll(ctx context.Context, members []mobyContainer.InspectResponse) error {
	for _, member := range members {
		if member.State == nil || !member.State.Running {
			continue
		}
		// A Minecraft server saves its world before it stops; other apps stop as Docker stops them.
		timeout := defaultStopTimeout
		if minecraft.IsServer(member) {
			timeout = serverStopTimeout
		}
		if member.Config != nil && member.Config.StopTimeout != nil {
			timeout = max(timeout, *member.Config.StopTimeout)
		}
		cli, err := s.docker.GetClient(ctx)
		if err != nil {
			return err
		}
		stopCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout+30)*time.Second)
		_, err = cli.ContainerStop(stopCtx, member.ID, mobyClient.ContainerStopOptions{Timeout: &timeout})
		cancel()
		if err != nil {
			return fmt.Errorf("stop %s: %w", containerName(member), err)
		}
	}
	return nil
}

func (s *TakeoverService) rename(ctx context.Context, id, name string) error {
	current, err := s.inspect(ctx, id)
	if err != nil {
		return err
	}
	if containerName(current) == name {
		return nil
	}
	if _, err = s.docker.Call(ctx, dockerInternal.TimeoutContainer, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerRenameResult, error) {
		return cli.ContainerRename(ctx, id, mobyClient.ContainerRenameOptions{NewName: name})
	}); err != nil {
		return fmt.Errorf("rename %s: %w", containerName(current), err)
	}
	return nil
}

// backupWorld copies a Minecraft server's world into Nestor's data, keeping the last copies of each server.
func (s *TakeoverService) backupWorld(ctx context.Context, server mobyContainer.InspectResponse) (string, error) {
	reader, filename, err := s.minecraft.Backup(ctx, server.ID)
	if err != nil {
		return "", err
	}
	defer func() { _ = reader.Close() }()
	if mkdirErr := os.MkdirAll(backupsDir, 0o750); mkdirErr != nil {
		return "", mkdirErr
	}
	target := filepath.Join(backupsDir, filename)
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return "", err
	}
	written, copyErr := io.Copy(file, io.LimitReader(reader, maxBackupBytes+1))
	closeErr := file.Close()
	if copyErr == nil && written > maxBackupBytes {
		copyErr = errors.New("world backup exceeds maximum allowed size")
	}
	if err = cmp.Or(copyErr, closeErr); err != nil {
		_ = os.Remove(target)
		return "", err
	}
	// Only the last copies of this server stay.
	previous, _ := filepath.Glob(filepath.Join(backupsDir, containerName(server)+"-*.tar.gz"))
	slices.Sort(previous)
	for len(previous) > keptBackups {
		_ = os.Remove(previous[0])
		previous = previous[1:]
	}
	return filename, nil
}

// downloadPack fetches the pack a server's configuration offers using an SSRF-safe client. When a validated public HTTP
// address does not answer due to missing home-router NAT hairpinning, the pack is requested from the local gateway once
// without following redirects.
func downloadPack(ctx context.Context, address string) (*os.File, error) {
	parsed, validateErr := httpx.ValidateSafeRemoteURL(ctx, address, nil)
	if validateErr != nil {
		return nil, fmt.Errorf("download the pack: %w", validateErr)
	}
	file, err := fetchPack(ctx, packClient, parsed.String())
	if err == nil {
		return file, nil
	}
	if errors.Is(err, common.ErrUnsafeRemoteURL) || parsed.Scheme != "http" {
		return nil, err
	}
	gateway := defaultGateway()
	if gateway == "" {
		return nil, err
	}
	port := cmp.Or(parsed.Port(), "80")
	local := *parsed
	local.Host = net.JoinHostPort(gateway, port)
	if fetched, localErr := fetchPack(ctx, gatewayPackClient, local.String()); localErr == nil {
		return fetched, nil
	}
	return nil, err
}

func fetchPack(ctx context.Context, client *http.Client, address string) (*os.File, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download the pack: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download the pack: %s", response.Status)
	}
	file, err := os.CreateTemp("", "nestor-pack-*.zip")
	if err != nil {
		return nil, err
	}
	// The game takes packs up to 250 MB; one byte more tells it is too big.
	if _, err = io.Copy(file, io.LimitReader(response.Body, 250<<20+1)); err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return nil, fmt.Errorf("download the pack: %w", err)
	}
	return file, nil
}

// defaultGateway is the address of the server, seen from Nestor's container: the gateway of its network.
func defaultGateway() string {
	raw, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(raw)) {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[1] != "00000000" {
			continue
		}
		value, convErr := strconv.ParseUint(fields[2], 16, 32)
		if convErr != nil || value == 0 {
			continue
		}
		return net.IPv4(byte(value), byte(value>>8), byte(value>>16), byte(value>>24)).String()
	}
	return ""
}

func packURLPath(address string) string {
	if parsed, err := url.Parse(address); err == nil && parsed.Path != "" {
		return parsed.Path
	}
	return "pack.zip"
}

// projectName chooses the name of the new project: the app's, but never the old compose project's (its tool would take
// the containers back as its own), nor one already used.
func (s *TakeoverService) projectName(ctx context.Context, oldProject string, members []mobyContainer.InspectResponse) (string, error) {
	base := oldProject
	if len(members) == 1 {
		base = containerName(members[0])
	}
	base = strings.Trim(projectNameCharacters.ReplaceAllString(strings.ToLower(base), "-"), "-_")
	base = cmp.Or(base, "app")
	if base == oldProject {
		base += "-nestor"
	}
	used, err := s.composeProjects(ctx)
	if err != nil {
		return "", err
	}
	name := base
	for i := 2; used[name] || s.managed(ctx, name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name, nil
}

// composeProjects are the compose projects of the containers of the host.
func (s *TakeoverService) composeProjects(ctx context.Context) (map[string]bool, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, summary := range listed.Items {
		if name := summary.Labels[projectLabel]; name != "" {
			used[name] = true
		}
	}
	return used, nil
}

// projectContainers are all the containers of a compose project.
func (s *TakeoverService) projectContainers(ctx context.Context, name string) ([]mobyContainer.InspectResponse, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true, Filters: make(mobyClient.Filters).Add("label", projectLabel+"="+name)})
	})
	if err != nil {
		return nil, fmt.Errorf("list the containers of %s: %w", name, err)
	}
	members := make([]mobyContainer.InspectResponse, 0, len(listed.Items))
	for _, summary := range listed.Items {
		inspected, inspectErr := s.inspect(ctx, summary.ID)
		if inspectErr != nil {
			return nil, inspectErr
		}
		members = append(members, inspected)
	}
	return members, nil
}

// managed tells whether Nestor already keeps a compose project.
func (s *TakeoverService) managed(ctx context.Context, name string) bool {
	found, err := s.projects.GetProjectByComposeName(ctx, name)
	return err == nil && found != nil
}

// self is Nestor's own container and compose project, when it runs in Docker.
func (s *TakeoverService) self(ctx context.Context) (string, string) {
	if !selfcontainer.RunningInContainer() {
		return "", ""
	}
	current, err := s.docker.Call(ctx, dockerInternal.TimeoutContainer, selfcontainer.InspectCurrentArcaneContainer)
	if err != nil || current == nil {
		return "", ""
	}
	if current.Config != nil {
		return current.Config.Labels[projectLabel], current.ID
	}
	return "", current.ID
}

// stackFiles reads the files a compose stack copied into the container's own layer: its configs and secrets given by
// content, which compose writes read-only (0444 unless told otherwise) and docker inspect does not show. Files the app
// writes for itself can be written to by their owner, and what is in the container's storage stays where it is.
func (s *TakeoverService) stackFiles(ctx context.Context, inspected mobyContainer.InspectResponse) ([]stackFile, error) {
	cli, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	changed, err := cli.ContainerDiff(ctx, inspected.ID, mobyClient.ContainerDiffOptions{})
	if err != nil {
		return nil, err
	}
	var mounted []string
	for _, point := range inspected.Mounts {
		mounted = append(mounted, point.Destination)
	}
	if inspected.HostConfig != nil {
		mounted = slices.AppendSeq(mounted, maps.Keys(inspected.HostConfig.Tmpfs))
	}
	var files []stackFile
	read := int64(0)
	for _, change := range changed.Changes {
		if change.Kind == mobyContainer.ChangeDelete || slices.ContainsFunc(mounted, func(target string) bool {
			return change.Path == target || strings.HasPrefix(change.Path, strings.TrimSuffix(target, "/")+"/")
		}) {
			continue
		}
		stat, statErr := cli.ContainerStatPath(ctx, inspected.ID, mobyClient.ContainerStatPathOptions{Path: change.Path})
		if statErr != nil {
			return nil, statErr
		}
		if !stat.Stat.Mode.IsRegular() || stat.Stat.Mode.Perm()&0o200 != 0 {
			continue
		}
		if read += stat.Stat.Size; read > maxStackFiles {
			return nil, fmt.Errorf("more than %d MB to keep", maxStackFiles>>20)
		}
		content, readErr := readFile(ctx, cli, inspected.ID, change.Path)
		if readErr != nil {
			return nil, readErr
		}
		files = append(files, stackFile{Target: change.Path, Content: content, Mode: stat.Stat.Mode.Perm()})
	}
	return files, nil
}

// projectFiles lists the files a stack copied in as files of the new project.
func projectFiles(files []stackFile) (types.CreateProjectWorkspaceManifest, map[int][]byte) {
	var manifest types.CreateProjectWorkspaceManifest
	uploads := make(map[int][]byte, len(files))
	for i, kept := range files {
		manifest.FileChanges = append(manifest.FileChanges, types.WorkspaceFileChange{Operation: types.FileOpCreateFile, RelativePath: kept.Path, UploadIndex: new(i)})
		uploads[i] = kept.Content
	}
	return manifest, uploads
}

// keepRunnable gives back the execute bit the project does not write: a script the stack copied in must still run.
func keepRunnable(projectPath string, files []stackFile) error {
	cleanRoot := filepath.Clean(projectPath)
	for _, kept := range files {
		if kept.Mode&0o111 == 0 {
			continue
		}
		target := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(kept.Path)))
		rel, relErr := filepath.Rel(cleanRoot, target)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return fmt.Errorf("keep %s runnable: path escapes project directory", kept.Target)
		}
		if err := os.Chmod(target, 0o755); err != nil {
			return fmt.Errorf("keep %s runnable: %w", kept.Target, err)
		}
	}
	return nil
}

// readFile reads one file of a container, running or not.
func readFile(ctx context.Context, cli *mobyClient.Client, id, name string) ([]byte, error) {
	copied, err := cli.CopyFromContainer(ctx, id, mobyClient.CopyFromContainerOptions{SourcePath: name})
	if err != nil {
		return nil, err
	}
	defer func() { _ = copied.Content.Close() }()
	archive := tar.NewReader(copied.Content)
	if _, err = archive.Next(); err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	content, err := io.ReadAll(io.LimitReader(archive, maxStackFiles))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return content, nil
}

func (s *TakeoverService) inspect(ctx context.Context, id string) (mobyContainer.InspectResponse, error) {
	result, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerInspectResult, error) {
		return cli.ContainerInspect(ctx, id, mobyClient.ContainerInspectOptions{})
	})
	if errdefs.IsNotFound(err) {
		return mobyContainer.InspectResponse{}, common.Classify(common.ErrNotFound, fmt.Errorf("container not found: %s", id))
	}
	if err != nil {
		return mobyContainer.InspectResponse{}, err
	}
	return result.Container, nil
}

// managerOf recognises the tool that started a compose project.
func managerOf(labels map[string]string) string {
	if labels[projectLabel] == "" {
		return ""
	}
	if strings.Contains(strings.ToLower(labels[configFilesLabel]), "portainer") {
		return "portainer"
	}
	return "compose"
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
