package docker

import (
	"context"
	"fmt"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"
)

const (
	// steadyTime is how long the services of an app run before it counts as started, and recoveredTime the same for those that
	// had to start again, as many do while their database is not ready. settleTime bounds the wait.
	steadyTime    = 5 * time.Second
	recoveredTime = 20 * time.Second
	settleTime    = 90 * time.Second
)

// WaitSteady waits for a Compose project that was just started to keep running. It returns the service that keeps stopping, if
// there is one.
func WaitSteady(ctx context.Context, cli *mobyClient.Client, composeName string) (string, error) {
	for deadline := time.Now().Add(settleTime); ; {
		unsteady, err := unsteadyService(ctx, cli, composeName)
		if err != nil || unsteady == "" || time.Now().After(deadline) {
			return unsteady, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Running returns the containers of a Compose project that run, by ID.
func Running(ctx context.Context, cli *mobyClient.Client, composeName string) ([]string, error) {
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
		Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+composeName).Add("status", string(mobyContainer.StateRunning)),
	})
	if err != nil {
		return nil, fmt.Errorf("list what runs of the app: %w", err)
	}
	running := make([]string, 0, len(listed.Items))
	for _, container := range listed.Items {
		running = append(running, container.ID)
	}
	return running, nil
}

// unsteadyService returns a service of a Compose project that has not run for long enough yet, if there is one.
func unsteadyService(ctx context.Context, cli *mobyClient.Client, composeName string) (string, error) {
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
		All: true, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+composeName),
	})
	if err != nil {
		return "", fmt.Errorf("list the containers of the app: %w", err)
	}
	for _, container := range listed.Items {
		if container.State == mobyContainer.StateCreated {
			continue
		}
		inspected, inspectErr := cli.ContainerInspect(ctx, container.ID, mobyClient.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) {
			continue
		}
		if inspectErr != nil {
			return "", fmt.Errorf("inspect a container of the app: %w", inspectErr)
		}
		state := inspected.Container.State
		if !state.Running && !state.Restarting {
			// What only had a task to do is over once it is done.
			if state.ExitCode != 0 {
				return docker.ComposeServiceLabel(container.Labels), nil
			}
			continue
		}
		started, parseErr := time.Parse(time.RFC3339Nano, state.StartedAt)
		if parseErr != nil {
			return "", fmt.Errorf("read when a container of the app started: %w", parseErr)
		}
		wanted := steadyTime
		if inspected.Container.RestartCount > 0 {
			wanted = recoveredTime
		}
		if state.Restarting || time.Since(started) < wanted {
			return docker.ComposeServiceLabel(container.Labels), nil
		}
	}
	return "", nil
}
