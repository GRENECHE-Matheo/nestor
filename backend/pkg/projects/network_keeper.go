package projects

import (
	"context"
	"log/slog"
	"time"

	mobyNetwork "github.com/moby/moby/api/types/network"
	mobyClient "github.com/moby/moby/client"

	kit "kit.getarcane.app"
)

// networkKeeper gives a container back the networks that Docker 29.0 to 29.9 takes from it when it cannot start because
// its port is taken. Without them, the next start leaves the container running but out of reach.
type networkKeeper struct {
	mobyClient.APIClient
}

const (
	networkKeeperTimeout = 15 * time.Second
)

// KeepNetworks returns a client whose failed starts leave a container on its networks.
func KeepNetworks(client mobyClient.APIClient) mobyClient.APIClient {
	return &networkKeeper{APIClient: client}
}

func (k *networkKeeper) ContainerStart(ctx context.Context, containerID string, options mobyClient.ContainerStartOptions) (mobyClient.ContainerStartResult, error) {
	before := k.networks(ctx, containerID)
	result, err := k.APIClient.ContainerStart(ctx, containerID, options)
	if err != nil {
		k.giveBack(ctx, containerID, before)
	}
	return result, err
}

func (k *networkKeeper) ContainerRestart(ctx context.Context, containerID string, options mobyClient.ContainerRestartOptions) (mobyClient.ContainerRestartResult, error) {
	before := k.networks(ctx, containerID)
	result, err := k.APIClient.ContainerRestart(ctx, containerID, options)
	if err != nil {
		k.giveBack(ctx, containerID, before)
	}
	return result, err
}

func (k *networkKeeper) networks(ctx context.Context, containerID string) map[string]*mobyNetwork.EndpointSettings {
	inspected, err := k.ContainerInspect(ctx, containerID, mobyClient.ContainerInspectOptions{})
	if err != nil {
		return nil
	}
	return kit.FromPtr(inspected.Container.NetworkSettings).Networks
}

func (k *networkKeeper) giveBack(ctx context.Context, containerID string, before map[string]*mobyNetwork.EndpointSettings) {
	recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), networkKeeperTimeout)
	defer cancel()
	inspected, err := k.ContainerInspect(recoveryCtx, containerID, mobyClient.ContainerInspectOptions{})
	if err != nil {
		return
	}
	left := kit.FromPtr(inspected.Container.NetworkSettings).Networks
	for name, endpoint := range before {
		if _, kept := left[name]; kept || endpoint == nil {
			continue
		}
		if _, connectErr := k.NetworkConnect(recoveryCtx, name, mobyClient.NetworkConnectOptions{
			Container: containerID,
			EndpointConfig: &mobyNetwork.EndpointSettings{
				IPAMConfig: endpoint.IPAMConfig,
				Links:      endpoint.Links,
				Aliases:    endpoint.Aliases,
				DriverOpts: endpoint.DriverOpts,
				GwPriority: endpoint.GwPriority,
				MacAddress: endpoint.MacAddress,
			},
		}); connectErr != nil {
			slog.WarnContext(ctx, "Failed to give a container that did not start its network back", "container", containerID, "network", name, "error", connectErr)
		}
	}
}
