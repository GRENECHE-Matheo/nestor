// Package minecraft shows the Minecraft Java servers of the host (containers of the itzg/minecraft-server image)
// with who is online, and manages who may join them and who runs their commands, through the server console.
// It never restarts a server: changes apply live, players stay connected.
package minecraft

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/container"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/types/v3"
)

type MinecraftService struct {
	docker     *dockerInternal.DockerClientService
	containers *container.ContainerService
	kv         *kv.KVService
	// appURL is Nestor's address, from which the players' game downloads the resource packs.
	appURL func() string
	// sharingMu keeps one change of the packs sharing at a time.
	sharingMu sync.Mutex
}

const (
	// serverImage is the image Nestor recognises as a Minecraft Java server; its console tool is rcon-cli.
	serverImage = "itzg/minecraft-server"
	// gamePort is the port the server listens on inside its container, unless SERVER_PORT says otherwise.
	gamePort = 25565
	// consoleTimeout bounds one console command, so a stuck server never holds the page.
	consoleTimeout = 8 * time.Second
	// operatorsFile is where the server keeps its operators.
	operatorsFile = "/data/ops.json"
)

var (
	errNotFound   = common.Classify(common.ErrNotFound, errors.New("minecraft server not found"))
	errNotRunning = common.Classify(common.ErrConflict, errors.New("the server must be running"))
	errBadName    = common.Classify(common.ErrValidation, errors.New("a player name is 2 to 16 letters, digits or _"))
	// errUnknownPlayer is the server's answer for a name no Minecraft account has; the console still exits with 0.
	errUnknownPlayer = common.Classify(common.ErrValidation, errors.New("unknown player: no Minecraft account has this name"))
)

func NewMinecraftService(dockerService *dockerInternal.DockerClientService, containers *container.ContainerService, kvService *kv.KVService, cfg *config.Config) *MinecraftService {
	return &MinecraftService{docker: dockerService, containers: containers, kv: kvService, appURL: cfg.GetAppURL}
}

// isServerImage tells whether an image reference is the official itzg/minecraft-server image (not an arbitrary registry).
func isServerImage(image string) bool {
	name, _, _ := strings.Cut(strings.TrimSpace(image), "@")
	if slash := strings.LastIndex(name, "/"); slash >= 0 {
		if colon := strings.LastIndex(name, ":"); colon > slash {
			name = name[:colon]
		}
	} else if colon := strings.LastIndex(name, ":"); colon >= 0 {
		name = name[:colon]
	}
	switch strings.ToLower(name) {
	case serverImage, "docker.io/" + serverImage, "index.docker.io/" + serverImage, "ghcr.io/" + serverImage:
		return true
	default:
		return false
	}
}

// List returns the Minecraft servers of the host, each with who is online when it answers.
func (s *MinecraftService) List(ctx context.Context) ([]types.MinecraftServer, error) {
	listed, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerListResult, error) {
		return cli.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	servers := []types.MinecraftServer{}
	for _, summary := range listed.Items {
		if !isServerImage(summary.Image) {
			continue
		}
		server := types.MinecraftServer{
			ID:    summary.ID,
			Name:  strings.TrimPrefix(cmp.Or(firstOf(summary.Names), summary.ID[:min(12, len(summary.ID))]), "/"),
			State: string(summary.State),
		}
		inspected, inspectErr := s.inspect(ctx, summary.ID)
		if inspectErr == nil && inspected.Config != nil {
			env := envMap(inspected.Config.Env)
			server.Type = env["TYPE"]
			server.Version = env["VERSION"]
			server.MOTD = env["MOTD"]
			private := gamePort
			if port, convErr := strconv.Atoi(env["SERVER_PORT"]); convErr == nil && port > 0 {
				private = port
			}
			for _, port := range summary.Ports {
				if int(port.PrivatePort) == private && port.PublicPort > 0 {
					server.Port = int(port.PublicPort)
					break
				}
			}
			if server.Port == 0 {
				server.Port = proxiedPort(listed.Items, summary, private)
			}
		}
		servers = append(servers, server)
	}
	slices.SortFunc(servers, func(a, b types.MinecraftServer) int { return strings.Compare(a.Name, b.Name) })

	// Who is online, asked to every running server at once.
	var wg sync.WaitGroup
	for i := range servers {
		if servers[i].State != string(mobyContainer.StateRunning) {
			continue
		}
		wg.Go(func() {
			output, consoleErr := s.console(ctx, servers[i].ID, "list")
			if consoleErr != nil {
				return
			}
			if online, maxPlayers, names, ok := parsePlayers(output); ok {
				servers[i].Players = &types.MinecraftPlayers{Online: online, Max: maxPlayers, Names: names}
			}
		})
	}
	wg.Wait()
	return servers, nil
}

// Get returns one server, with who is online.
func (s *MinecraftService) Get(ctx context.Context, id string) (types.MinecraftServer, error) {
	servers, err := s.List(ctx)
	if err != nil {
		return types.MinecraftServer{}, err
	}
	for _, server := range servers {
		if server.ID == id || strings.HasPrefix(server.ID, id) && len(id) >= 12 {
			return server, nil
		}
	}
	return types.MinecraftServer{}, errNotFound
}

// Access returns the whitelist and the operators of a running server.
func (s *MinecraftService) Access(ctx context.Context, id string) (types.MinecraftAccess, error) {
	if err := s.requireRunningServer(ctx, id); err != nil {
		return types.MinecraftAccess{}, err
	}
	whitelist, err := s.console(ctx, id, "whitelist", "list")
	if err != nil {
		return types.MinecraftAccess{}, err
	}
	operators, err := s.readSmallContainerFile(ctx, id, operatorsFile, 1<<20)
	if err != nil {
		// A server that never had an operator has no file yet.
		operators = "[]"
	}
	return types.MinecraftAccess{Whitelist: parseWhitelist(whitelist), Operators: parseOperators(operators)}, nil
}

// readSmallContainerFile reads a small file from a container via CopyFromContainer instead of executing a shell/cat command.
func (s *MinecraftService) readSmallContainerFile(ctx context.Context, id, sourcePath string, maxBytes int64) (string, error) {
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return "", err
	}
	copied, err := dockerClient.CopyFromContainer(ctx, id, mobyClient.CopyFromContainerOptions{SourcePath: sourcePath})
	if err != nil {
		return "", err
	}
	defer func() { _ = copied.Content.Close() }()
	tr := tar.NewReader(copied.Content)
	if _, nextErr := tr.Next(); nextErr != nil {
		return "", nextErr
	}
	data, readErr := io.ReadAll(io.LimitReader(tr, maxBytes))
	if readErr != nil {
		return "", readErr
	}
	return string(data), nil
}

// SetWhitelisted adds a player to the whitelist of a running server, or removes them.
func (s *MinecraftService) SetWhitelisted(ctx context.Context, id, name string, allowed bool) error {
	return s.playerCommand(ctx, id, name, "whitelist", map[bool]string{true: "add", false: "remove"}[allowed])
}

// SetOperator makes a player an operator of a running server, or takes it back.
func (s *MinecraftService) SetOperator(ctx context.Context, id, name string, operator bool) error {
	return s.playerCommand(ctx, id, name, map[bool]string{true: "op", false: "deop"}[operator])
}

func (s *MinecraftService) playerCommand(ctx context.Context, id, name string, command ...string) error {
	if !validPlayerName(name) {
		return errBadName
	}
	if err := s.requireRunningServer(ctx, id); err != nil {
		return err
	}
	output, err := s.console(ctx, id, append(command, name)...)
	if err != nil {
		return err
	}
	return commandError(output)
}

// commandError reads the console's answer to a player command: the console exits with 0 even when the server refused.
// "Already whitelisted" or "nothing changed" mean the player is already where they were asked to be: no error.
func commandError(output string) error {
	answer := strings.TrimSpace(colourCodes.ReplaceAllString(output, ""))
	switch {
	case strings.Contains(answer, "does not exist"):
		return errUnknownPlayer
	case strings.HasPrefix(answer, "Unknown") || strings.HasPrefix(answer, "Incorrect argument"):
		return common.Classify(common.ErrValidation, fmt.Errorf("the server refused the command: %s", answer))
	}
	return nil
}

// requireRunningServer refuses anything that is not a running Minecraft server: the console is reached by running a
// command in the container, which must never be any other container.
func (s *MinecraftService) requireRunningServer(ctx context.Context, id string) error {
	inspected, err := s.inspect(ctx, id)
	if errdefs.IsNotFound(err) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if inspected.Config == nil || !isServerImage(inspected.Config.Image) {
		return errNotFound
	}
	if inspected.State == nil || !inspected.State.Running || inspected.State.Paused {
		return errNotRunning
	}
	return nil
}

func (s *MinecraftService) inspect(ctx context.Context, id string) (mobyContainer.InspectResponse, error) {
	result, err := s.docker.Call(ctx, dockerInternal.TimeoutDockerAPI, func(ctx context.Context, cli *mobyClient.Client) (mobyClient.ContainerInspectResult, error) {
		return cli.ContainerInspect(ctx, id, mobyClient.ContainerInspectOptions{})
	})
	if err != nil {
		return mobyContainer.InspectResponse{}, err
	}
	return result.Container, nil
}

// console sends a command to the server console with rcon-cli, which the image sets up.
func (s *MinecraftService) console(ctx context.Context, id string, command ...string) (string, error) {
	return s.exec(ctx, id, append([]string{"rcon-cli"}, command...)...)
}

func (s *MinecraftService) exec(ctx context.Context, id string, cmd ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, consoleTimeout)
	defer cancel()
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return "", err
	}
	var stdout, stderr bytes.Buffer
	exitCode, err := docker.ExecInContainer(ctx, dockerClient, docker.ExecRequest{
		Stdout:      &stdout,
		Stderr:      &stderr,
		ContainerID: id,
		Options:     mobyClient.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: cmd},
	})
	if err != nil {
		return "", fmt.Errorf("run %s: %w", cmd[0], err)
	}
	if exitCode != 0 {
		return "", fmt.Errorf("%s exited with code %d: %s", cmd[0], exitCode, strings.TrimSpace(cmp.Or(stderr.String(), stdout.String())))
	}
	return stdout.String(), nil
}

func envMap(env []string) map[string]string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			values[key] = value
		}
	}
	return values
}

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// proxiedPort finds the port players reach a server through when it publishes none: a container on one of its networks
// (a reverse proxy) that publishes the game port.
func proxiedPort(all []mobyContainer.Summary, server mobyContainer.Summary, gamePort int) int {
	if server.NetworkSettings == nil {
		return 0
	}
	for _, other := range all {
		if other.ID == server.ID || other.NetworkSettings == nil || string(other.State) != string(mobyContainer.StateRunning) {
			continue
		}
		shared := false
		for network := range other.NetworkSettings.Networks {
			if _, ok := server.NetworkSettings.Networks[network]; ok {
				shared = true
				break
			}
		}
		if !shared {
			continue
		}
		for _, port := range other.Ports {
			if int(port.PrivatePort) == gamePort && port.PublicPort > 0 {
				return int(port.PublicPort)
			}
		}
	}
	return 0
}
