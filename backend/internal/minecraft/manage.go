package minecraft

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/containerd/errdefs"
	mobyStdCopy "github.com/moby/moby/api/pkg/stdcopy"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/mcserver"
	"getarcane.dev/types/v3"
)

// impatientWriter feeds a download.
type impatientWriter struct {
	reader *io.PipeReader
	writer *io.PipeWriter
}

const (
	// propertiesFile is the server's settings file in the image.
	propertiesFile = "/data/server.properties"
	// maxLogLines bounds the log shown in the console.
	maxLogLines = 500
	// escape starts the colour codes of a terminal.
	escape = 0x1b
	// pausedPrefix names the notes about servers that a download keeps from saving.
	pausedPrefix = "minecraft-paused:"
	// downloadPatience is how long a download may stand still.
	downloadPatience = time.Minute
)

var (
	errPlayersOnline = common.Classify(common.ErrConflict, errors.New("players are online: confirm to disconnect them"))
	errPaused        = common.Classify(common.ErrConflict, errors.New("the server is paused: resume it first"))
	errBadCommand    = common.Classify(common.ErrValidation, errors.New("a command is one line of at most 256 characters"))
	errStalled       = errors.New("nobody read the download anymore")
)

// server inspects a Minecraft server, refusing any other container.
func (s *MinecraftService) server(ctx context.Context, id string) (mobyContainer.InspectResponse, error) {
	inspected, err := s.inspect(ctx, id)
	if errdefs.IsNotFound(err) {
		return mobyContainer.InspectResponse{}, errNotFound
	}
	if err != nil {
		return mobyContainer.InspectResponse{}, err
	}
	if inspected.Config == nil || !mcserver.IsImage(inspected.Config.Image) {
		return mobyContainer.InspectResponse{}, errNotFound
	}
	return inspected, nil
}

// onlinePlayers asks a running server who is online; a server that does not answer has nobody to disconnect.
func (s *MinecraftService) onlinePlayers(ctx context.Context, id string) []string {
	output, err := s.console(ctx, id, "list")
	if err != nil {
		return nil
	}
	_, _, names, _ := parsePlayers(output)
	return names
}

// Power starts, stops, restarts or resumes a server. Stopping or restarting with players online needs their
// confirmation: they would be disconnected.
func (s *MinecraftService) Power(ctx context.Context, actor types.Actor, id, action string, confirm bool) error {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return err
	}
	running := inspected.State != nil && inspected.State.Running && !inspected.State.Paused
	if (action == "stop" || action == "restart") && running && !confirm {
		if players := s.onlinePlayers(ctx, id); len(players) > 0 {
			return common.Classify(common.ErrConflict, fmt.Errorf("%w: %s", errPlayersOnline, strings.Join(players, ", ")))
		}
	}
	switch action {
	case "start":
		return s.containers.StartContainer(ctx, id, actor)
	case "stop":
		return s.containers.StopContainer(ctx, id, actor)
	case "restart":
		return s.containers.RestartContainer(ctx, id, actor)
	case "resume":
		return s.containers.UnpauseContainer(ctx, id, actor)
	}
	return common.Classify(common.ErrValidation, errors.New("unknown action"))
}

// Logs returns the last lines of the server log, without terminal colour codes.
func (s *MinecraftService) Logs(ctx context.Context, id string, lines int) ([]string, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return nil, err
	}
	lines = min(max(lines, 1), maxLogLines)
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, err
	}
	logs, err := dockerClient.ContainerLogs(ctx, id, mobyClient.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       strconv.Itoa(lines),
	})
	if err != nil {
		return nil, fmt.Errorf("read the server log: %w", err)
	}
	defer func() { _ = logs.Close() }()
	var out bytes.Buffer
	limited := io.LimitReader(logs, 4<<20)
	// A container with a terminal sends its log as is; otherwise both outputs come mixed in frames.
	if inspected.Config.Tty {
		_, err = io.Copy(&out, limited)
	} else {
		_, err = mobyStdCopy.StdCopy(&out, &out, limited)
	}
	if err != nil {
		return nil, fmt.Errorf("read the server log: %w", err)
	}
	result := []string{}
	for line := range strings.Lines(stripColours(out.String())) {
		line = strings.TrimRight(line, "\r\n")
		// Each console command Nestor sends logs its connection: noise, left out.
		if line != "" && !strings.Contains(line, "RCON Listener") && !strings.Contains(line, "RCON Client /") {
			result = append(result, line)
		}
	}
	return result, nil
}

// stripColours removes the colour codes a terminal log carries (ESC [ ... letter).
func stripColours(text string) string {
	if !strings.ContainsRune(text, escape) {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == escape && i+1 < len(text) && text[i+1] == '[' {
			j := i + 2
			for j < len(text) && (text[j] < '@' || text[j] > '~') {
				j++
			}
			i = j
			continue
		}
		out.WriteByte(text[i])
	}
	return out.String()
}

// Command runs a command in the server console and returns its answer.
func (s *MinecraftService) Command(ctx context.Context, id, command string) (string, error) {
	command = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(command), "/"))
	if command == "" || len(command) > 256 || strings.HasPrefix(command, "-") || strings.ContainsFunc(command, func(r rune) bool { return r < 0x20 }) {
		return "", errBadCommand
	}
	if err := s.requireRunningServer(ctx, id); err != nil {
		return "", err
	}
	output, err := s.console(ctx, id, command)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(stripColours(colourCodes.ReplaceAllString(output, ""))), nil
}

// readProperties reads server.properties from the server's container, running or not, with its tar header (owner,
// mode).
func (s *MinecraftService) readProperties(ctx context.Context, id string) ([]byte, *tar.Header, error) {
	path := propertiesFile
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, nil, err
	}
	result, err := dockerClient.CopyFromContainer(ctx, id, mobyClient.CopyFromContainerOptions{SourcePath: path})
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = result.Content.Close() }()
	reader := tar.NewReader(result.Content)
	header, err := reader.Next()
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	content, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	return content, header, nil
}

// locks tells which settings the image variables fix: the server puts them back at each start.
func locks(env []string) map[string]string {
	values := envMap(env)
	locked := map[string]string{}
	for name, setting := range settings {
		for _, variable := range setting.env {
			if strings.TrimSpace(values[variable]) != "" {
				locked[name] = variable
				break
			}
		}
	}
	return locked
}

// Settings returns the settings Nestor can change, and those the container's configuration fixes.
func (s *MinecraftService) Settings(ctx context.Context, id string) (types.MinecraftSettings, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftSettings{}, err
	}
	content, _, err := s.readProperties(ctx, id)
	if err != nil && !errdefs.IsNotFound(err) {
		return types.MinecraftSettings{}, err
	}
	all := readProperties(string(content))
	values := map[string]string{}
	for name := range settings {
		values[name] = all[name]
	}
	return types.MinecraftSettings{Values: values, Locked: locks(inspected.Config.Env)}, nil
}

// SaveSettings writes settings to server.properties, keeping the rest of the file and its owner. They apply at the
// next start of the server.
func (s *MinecraftService) SaveSettings(ctx context.Context, id string, changes map[string]string) (types.MinecraftSettings, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftSettings{}, err
	}
	if inspected.State != nil && inspected.State.Paused {
		return types.MinecraftSettings{}, errPaused
	}
	locked := locks(inspected.Config.Env)
	for name, value := range changes {
		setting, known := settings[name]
		if !known {
			return types.MinecraftSettings{}, common.Classify(common.ErrValidation, fmt.Errorf("%s cannot be changed here", name))
		}
		if variable, fixed := locked[name]; fixed {
			return types.MinecraftSettings{}, common.Classify(common.ErrValidation, fmt.Errorf("%s is fixed by the container (%s)", name, variable))
		}
		if checkErr := setting.check(strings.TrimSpace(value)); checkErr != nil {
			return types.MinecraftSettings{}, common.Classify(common.ErrValidation, fmt.Errorf("%s: %w", name, checkErr))
		}
		changes[name] = strings.TrimSpace(value)
	}
	return s.writeSettings(ctx, id, changes)
}

// writeSettings writes values to server.properties, keeping the rest of the file and its owner.
func (s *MinecraftService) writeSettings(ctx context.Context, id string, changes map[string]string) (types.MinecraftSettings, error) {
	content, header, err := s.readProperties(ctx, id)
	if err != nil {
		return types.MinecraftSettings{}, fmt.Errorf("read the server settings: %w", err)
	}
	updated := []byte(writeProperties(string(content), changes))

	// The file keeps its owner and mode: the server, which does not run as root, writes it at each start.
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	if err = writer.WriteHeader(&tar.Header{
		Name:     "server.properties",
		Mode:     header.Mode,
		Uid:      header.Uid,
		Gid:      header.Gid,
		Size:     int64(len(updated)),
		ModTime:  time.Now(),
		Typeflag: tar.TypeReg,
	}); err == nil {
		_, err = writer.Write(updated)
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return types.MinecraftSettings{}, fmt.Errorf("prepare the server settings: %w", err)
	}
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return types.MinecraftSettings{}, err
	}
	if _, err = dockerClient.CopyToContainer(ctx, id, mobyClient.CopyToContainerOptions{DestinationPath: "/data", Content: &archive}); err != nil {
		return types.MinecraftSettings{}, fmt.Errorf("write the server settings: %w", err)
	}
	return s.Settings(ctx, id)
}

// Backup streams a copy of the server's world (with its nether and end, for the server types that keep them apart) as a
// .tar.gz. A running server writes everything to disk first and stops saving while it is copied.
func (s *MinecraftService) Backup(ctx context.Context, id string) (io.ReadCloser, string, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if inspected.State != nil && inspected.State.Paused {
		return nil, "", errPaused
	}
	level := "world"
	if content, _, readErr := s.readProperties(ctx, id); readErr == nil {
		if name := strings.TrimSpace(readProperties(string(content))["level-name"]); name != "" && !strings.ContainsAny(name, "/\\") && name != "." && name != ".." {
			level = name
		}
	}
	dockerClient, err := s.docker.GetClient(ctx)
	if err != nil {
		return nil, "", err
	}
	name := strings.TrimPrefix(inspected.Name, "/")
	filename := fmt.Sprintf("%s-%s-%s.tar.gz", name, level, time.Now().Format("2006-01-02-1504"))

	reader, writer := io.Pipe()
	go func() {
		resume := s.pauseSaves(ctx, dockerClient, mcserver.Running(inspected))
		copyErr := copyWorlds(ctx, dockerClient, id, level, impatientWriter{reader: reader, writer: writer})
		if copyErr != nil {
			slog.WarnContext(ctx, "A download of a Minecraft world was cut short", "container", id, "error", copyErr)
		}
		// Nestor waits for its downloads before it stops: the server saves again before this one ends.
		resume()
		writer.CloseWithError(copyErr)
	}()
	return reader, filename, nil
}

// Write gives up on a download that nobody reads anymore: its server would not save until then.
func (w impatientWriter) Write(data []byte) (int, error) {
	patience := time.AfterFunc(downloadPatience, func() { _ = w.reader.CloseWithError(errStalled) })
	defer patience.Stop()
	return w.writer.Write(data)
}

// pauseSaves keeps a running server from saving during a download, and returns what lets it save again. A note tells the
// next start of Nestor to do it, should this one be killed.
func (s *MinecraftService) pauseSaves(ctx context.Context, dockerClient *mobyClient.Client, server *mcserver.Server) (resume func()) {
	if server == nil {
		return func() {}
	}
	copyID := uuid.New().String()
	settled := context.WithoutCancel(ctx)
	note, err := json.Marshal(server)
	if err == nil {
		err = s.kv.Set(settled, pausedPrefix+copyID, string(note))
	}
	if err != nil {
		slog.WarnContext(ctx, "Could not note that a Minecraft server is paused", "container", server.ID, "error", err)
	}
	held, err := mcserver.PauseSaving(ctx, dockerClient, *server, copyID)
	if err != nil {
		slog.WarnContext(ctx, "Minecraft server could not pause its saves for a copy of its world", "container", server.ID, "error", err)
	}
	return func() {
		if held {
			err = mcserver.ResumeSaving(settled, dockerClient, *server, copyID)
		}
		if held && err != nil {
			slog.ErrorContext(ctx, "Minecraft server could not be told to save its world again", "container", server.ID, "error", err)
			return
		}
		if err = s.kv.Delete(settled, pausedPrefix+copyID); err != nil {
			slog.WarnContext(ctx, "Could not forget that a Minecraft server was paused", "container", server.ID, "error", err)
		}
	}
}

// ResumeSaves lets the servers save again that a download was keeping quiet when Nestor was killed.
func (s *MinecraftService) ResumeSaves(ctx context.Context) {
	notes, err := s.kv.ListByPrefix(ctx, pausedPrefix)
	if err != nil {
		slog.WarnContext(ctx, "Could not look for Minecraft servers left paused", "error", err)
	}
	for _, note := range notes {
		var server mcserver.Server
		dockerClient, resumeErr := s.docker.GetClient(ctx)
		if resumeErr == nil {
			resumeErr = json.Unmarshal([]byte(note.Value), &server)
		}
		if resumeErr == nil {
			resumeErr = mcserver.ResumeSaving(ctx, dockerClient, server, strings.TrimPrefix(note.Key, pausedPrefix))
		}
		if resumeErr == nil {
			resumeErr = s.kv.Delete(ctx, note.Key)
		}
		if resumeErr != nil {
			slog.ErrorContext(ctx, "Minecraft server could not be told to save its world again", "container", server.ID, "error", resumeErr)
		}
	}
}

// copyWorlds writes the world folders of a server into one gzip-compressed tar.
func copyWorlds(ctx context.Context, dockerClient *mobyClient.Client, id, level string, out io.Writer) error {
	compressed := gzip.NewWriter(out)
	archive := tar.NewWriter(compressed)
	copied := 0
	for _, folder := range []string{level, level + "_nether", level + "_the_end"} {
		result, err := dockerClient.CopyFromContainer(ctx, id, mobyClient.CopyFromContainerOptions{SourcePath: "/data/" + folder})
		if errdefs.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("copy %s: %w", folder, err)
		}
		copyErr := copyEntries(tar.NewReader(result.Content), archive)
		_ = result.Content.Close()
		if copyErr != nil {
			return fmt.Errorf("copy %s: %w", folder, copyErr)
		}
		copied++
	}
	if copied == 0 {
		slog.WarnContext(ctx, "Minecraft backup found no world folder", "container", id, "level", level)
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return compressed.Close()
}

func copyEntries(from *tar.Reader, to *tar.Writer) error {
	for {
		header, err := from.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if writeErr := to.WriteHeader(header); writeErr != nil {
			return writeErr
		}
		if _, copyErr := io.Copy(to, from); copyErr != nil {
			return copyErr
		}
	}
}
