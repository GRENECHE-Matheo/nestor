package docker

import (
	"context"
	"regexp"
	"strconv"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"
)

// takenPortError finds the port Docker could not publish, in "Bind for 0.0.0.0:8080 failed: port is already allocated",
// "listen tcp4 0.0.0.0:53: bind: address already in use", or on Windows "listen tcp 0.0.0.0:8113: bind: Only one usage of
// each socket address…".
var takenPortError = regexp.MustCompile(`(?i):(\d{2,5})\b[^\n]{0,40}?(?:port is already allocated|address already in use|only one usage of each socket address)`)

// PublishedPorts returns the ports of the server that containers use, or would use once started.
func PublishedPorts(ctx context.Context, cli *mobyClient.Client, containers []mobyContainer.Summary) map[int]bool {
	ports := map[int]bool{}
	for _, summary := range containers {
		for _, port := range summary.Ports {
			if port.PublicPort > 0 {
				ports[int(port.PublicPort)] = true
			}
		}
		// Docker leaves those of stopped containers out of the list.
		if summary.State != mobyContainer.StateExited && summary.State != mobyContainer.StateCreated {
			continue
		}
		inspected, err := cli.ContainerInspect(ctx, summary.ID, mobyClient.ContainerInspectOptions{})
		if err != nil || inspected.Container.HostConfig == nil {
			continue
		}
		for _, bindings := range inspected.Container.HostConfig.PortBindings {
			for _, binding := range bindings {
				if port, parseErr := strconv.Atoi(binding.HostPort); parseErr == nil && port > 0 {
					ports[port] = true
				}
			}
		}
	}
	return ports
}

// TakenPort returns the port of the server that an app could not have, or zero when it failed to start for another reason.
func TakenPort(err error) int {
	match := takenPortError.FindStringSubmatch(err.Error())
	if match == nil {
		return 0
	}
	port, _ := strconv.Atoi(match[1])
	return port
}
