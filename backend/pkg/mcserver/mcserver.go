// Package mcserver talks to the Minecraft Java servers run with the itzg/minecraft-server image.
package mcserver

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"
)

type (
	// Server is a running server, as it was started: one that started again since then saves its world by itself.
	Server struct {
		ID        string `json:"id"`
		StartedAt string `json:"startedAt"`
	}

	// hold names the copies that keep a server from saving: only the last one to end lets it write again.
	hold struct {
		copies map[string]bool
		server Server
		mu     sync.Mutex
	}
)

const (
	// image is the image recognised as a Minecraft Java server; its console tool is rcon-cli.
	image = "itzg/minecraft-server"
	// ConsoleTimeout bounds one console command, so a stuck server never holds a page.
	ConsoleTimeout = 8 * time.Second
	// flushTimeout leaves a big world the time to reach the disk.
	flushTimeout = 2 * time.Minute
	// A server that does not hear "save-on" would lose everything since the copy in a crash, so it is told again.
	resumeAttempts = 6
	resumePause    = 5 * time.Second
)

var (
	// relays pass players on to servers and hold no world.
	relays     = []string{"itzg/bungeecord", "itzg/mc-proxy", "itzg/mc-router"}
	registries = []string{"docker.io/", "index.docker.io/", "ghcr.io/"}
	// holds has the hold of each server, by container ID.
	holds sync.Map
)

// IsImage tells whether an image reference is the official image, not one of the same name on another registry.
func IsImage(reference string) bool { return repository(reference) == image }

// IsRelay tells whether an image only passes players on to the servers behind it.
func IsRelay(reference string) bool { return slices.Contains(relays, repository(reference)) }

// repository returns the name an image has on the registries the official ones are published on.
func repository(reference string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(reference), "@")
	if colon := strings.LastIndex(name, ":"); colon > strings.LastIndex(name, "/") {
		name = name[:colon]
	}
	name = strings.ToLower(name)
	for _, registry := range registries {
		if official, found := strings.CutPrefix(name, registry); found {
			return official
		}
	}
	return name
}

// Running returns the server a container runs, or nothing when that container is stopped.
func Running(container mobyContainer.InspectResponse) *Server {
	if container.Config == nil || !IsImage(container.Config.Image) || container.State == nil || !container.State.Running {
		return nil
	}
	return &Server{ID: container.ID, StartedAt: container.State.StartedAt}
}

// Console sends one command to the server console with rcon-cli, which the image sets up.
func Console(ctx context.Context, dockerClient *mobyClient.Client, containerID string, command ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	exitCode, err := docker.ExecInContainer(ctx, dockerClient, docker.ExecRequest{
		Stdout:      &stdout,
		Stderr:      &stderr,
		ContainerID: containerID,
		Options:     mobyClient.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: append([]string{"rcon-cli"}, command...)},
	})
	if err != nil {
		return "", fmt.Errorf("run rcon-cli: %w", err)
	}
	if exitCode != 0 {
		return "", fmt.Errorf("rcon-cli exited with code %d: %s", exitCode, strings.TrimSpace(cmp.Or(stderr.String(), stdout.String())))
	}
	return stdout.String(), nil
}

// PauseSaving writes everything the server holds to disk, then keeps it from writing until ResumeSaving is called for the
// same copy. Players stay connected. held tells whether that is needed: after a failure, the server usually saves as before.
func PauseSaving(ctx context.Context, dockerClient *mobyClient.Client, server Server, copyID string) (held bool, err error) {
	current := holdOf(server)
	current.mu.Lock()
	defer current.mu.Unlock()
	quiet := len(current.copies) > 0 && current.server == server
	current.server = server
	current.copies[copyID] = true
	if quiet {
		// Another copy is reading the world: writing it out again would change it meanwhile.
		return true, nil
	}
	err = tell(ctx, dockerClient, server.ID, ConsoleTimeout, "save-off")
	if err != nil && ctx.Err() == nil && !errors.Is(err, context.DeadlineExceeded) {
		delete(current.copies, copyID)
		return false, err
	}
	if err == nil {
		err = tell(ctx, dockerClient, server.ID, flushTimeout, "save-all", "flush")
	}
	if err == nil {
		return true, nil
	}
	// A command cut short may have reached the server all the same.
	resumeErr := current.release(context.WithoutCancel(ctx), dockerClient, server, copyID)
	return resumeErr != nil, errors.Join(err, resumeErr)
}

// ResumeSaving lets the server save again, once no other copy needs it quiet.
func ResumeSaving(ctx context.Context, dockerClient *mobyClient.Client, server Server, copyID string) error {
	current := holdOf(server)
	current.mu.Lock()
	defer current.mu.Unlock()
	return current.release(ctx, dockerClient, server, copyID)
}

func holdOf(server Server) *hold {
	current, _ := holds.LoadOrStore(server.ID, &hold{copies: map[string]bool{}})
	return current.(*hold)
}

// release ends one copy's hold. A server that nothing holds is told all the same: it may have been paused before a restart.
func (h *hold) release(ctx context.Context, dockerClient *mobyClient.Client, server Server, copyID string) error {
	delete(h.copies, copyID)
	if len(h.copies) > 0 {
		return nil
	}
	var err error
	for attempt := range resumeAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return errors.Join(err, ctx.Err())
			case <-time.After(resumePause):
			}
		}
		if err = tell(ctx, dockerClient, server.ID, ConsoleTimeout, "save-on"); err == nil {
			return nil
		}
		inspected, inspectErr := dockerClient.ContainerInspect(ctx, server.ID, mobyClient.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) {
			return nil
		}
		if inspectErr == nil && *cmp.Or(Running(inspected.Container), new(Server)) != server {
			return nil
		}
	}
	return err
}

// tell runs a command whose refusal matters: the console exits with 0 even when the server did not know the command.
func tell(ctx context.Context, dockerClient *mobyClient.Client, containerID string, timeout time.Duration, command ...string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	answer, err := Console(ctx, dockerClient, containerID, command...)
	if err != nil {
		return err
	}
	if strings.Contains(answer, "Unknown") {
		return fmt.Errorf("the server refused %q: %s", strings.Join(command, " "), strings.TrimSpace(answer))
	}
	return nil
}
