package projects

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/compose/v5/pkg/api"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/docker"
)

type (
	// startedContainer is a container of a service being deployed.
	startedContainer struct {
		id, name string
		// Another service waits for this one to complete, so stopping is its job.
		completes bool
	}
)

const (
	readyPollInterval = 500 * time.Millisecond
)

// waitReady blocks until every service of the project runs, and is healthy when it has a health check. Compose's own
// wait fails as soon as any container stops, and leaves the others unchecked: here a helper that did its job is ready.
func waitReady(ctx context.Context, cli mobyClient.APIClient, project *composeTypes.Project, timeout time.Duration, progress io.Writer) error {
	listed, err := cli.ContainerList(ctx, mobyClient.ContainerListOptions{
		All: true, Filters: make(mobyClient.Filters).Add("label", api.ProjectLabel+"="+project.Name),
	})
	if err != nil {
		return fmt.Errorf("list the project's containers: %w", err)
	}
	waiting, others, err := startedContainers(project, listed.Items)
	if err != nil {
		return err
	}
	for _, container := range waiting {
		_, _ = fmt.Fprintln(progress, " Container", container.name, api.StatusWaiting)
	}

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(readyPollInterval)
	defer ticker.Stop()
	var finished []string
	for len(waiting) > 0 {
		// A container is first checked after a moment: one that stops at once would pass for running.
		select {
		case <-ticker.C:
		case <-waitCtx.Done():
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if waitCtx.Err() != nil {
			return fmt.Errorf("application not healthy after %s", timeout)
		}
		pending := make([]startedContainer, 0, len(waiting))
		for _, container := range waiting {
			inspected, inspectErr := cli.ContainerInspect(waitCtx, container.id, mobyClient.ContainerInspectOptions{})
			if inspectErr != nil {
				if waitCtx.Err() != nil {
					pending = append(pending, container)
					continue
				}
				return fmt.Errorf("inspect container %s: %w", container.name, inspectErr)
			}
			state, stateErr := containerProgress(container, inspected.Container)
			if stateErr != nil {
				return stateErr
			}
			switch state {
			case api.StatusWaiting:
				pending = append(pending, container)
				continue
			case api.StatusExited:
				finished = append(finished, container.name)
			default:
				others = true
			}
			_, _ = fmt.Fprintln(progress, " Container", container.name, state)
		}
		waiting = pending
	}
	// A helper helps something: when nothing of the project runs, it did not start.
	if len(finished) > 0 && !others {
		return fmt.Errorf("container %s exited (0) and nothing else runs", finished[0])
	}
	return nil
}

// startedContainers returns the containers of the project's services, and whether the project has others that run.
func startedContainers(project *composeTypes.Project, containers []mobyContainer.Summary) (started []startedContainer, others bool, err error) {
	completes := make(map[string]bool)
	for _, service := range project.Services {
		for name, dependency := range service.DependsOn {
			completes[name] = completes[name] || dependency.Condition == composeTypes.ServiceConditionCompletedSuccessfully
		}
	}
	found := make(map[string]bool, len(project.Services))
	for _, container := range containers {
		if len(ContainerServices([]mobyContainer.Summary{container})) == 0 {
			continue
		}
		name := docker.ComposeServiceLabel(container.Labels)
		if _, selected := project.Services[name]; !selected {
			others = others || container.State == mobyContainer.StateRunning
			continue
		}
		found[name] = true
		started = append(started, startedContainer{ //exhaustruct:enforce
			id: container.ID, name: strings.TrimPrefix(firstName(container), "/"), completes: completes[name],
		})
	}
	for name, service := range project.Services {
		if !found[name] && service.GetScale() > 0 && service.Provider == nil {
			return nil, false, fmt.Errorf("service %s has no container", name)
		}
	}
	return started, others, nil
}

func firstName(container mobyContainer.Summary) string {
	if len(container.Names) == 0 {
		return container.ID
	}
	return container.Names[0]
}

// containerProgress returns whether a container is ready ("Healthy"), did its job ("Exited") or needs more time
// ("Waiting"), or why it failed.
func containerProgress(container startedContainer, inspected mobyContainer.InspectResponse) (string, error) {
	if inspected.State == nil || inspected.Config == nil || inspected.HostConfig == nil {
		return "", fmt.Errorf("container %s has an unknown state", container.name)
	}
	if inspected.State.Status == mobyContainer.StateExited {
		// Nothing restarts a helper, and it publishes no port: a server that stops has failed, even with code 0.
		restart := inspected.HostConfig.RestartPolicy
		helper := (restart.IsNone() || restart.IsOnFailure()) && len(inspected.HostConfig.PortBindings) == 0
		if inspected.State.ExitCode == 0 && (helper || container.completes) {
			return api.StatusExited, nil
		}
		return "", fmt.Errorf("container %s exited (%d)", container.name, inspected.State.ExitCode)
	}
	check := inspected.Config.Healthcheck
	if check == nil || (len(check.Test) > 0 && check.Test[0] == "NONE") {
		if inspected.State.Status == mobyContainer.StateRunning {
			return api.StatusHealthy, nil
		}
		return api.StatusWaiting, nil
	}
	if inspected.State.Health == nil {
		return "", fmt.Errorf("container %s has no healthcheck configured", container.name)
	}
	switch inspected.State.Health.Status {
	case mobyContainer.Healthy:
		return api.StatusHealthy, nil
	case mobyContainer.Unhealthy:
		return "", fmt.Errorf("container %s is unhealthy", container.name)
	default:
		return api.StatusWaiting, nil
	}
}
