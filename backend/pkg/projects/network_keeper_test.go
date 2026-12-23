package projects

import (
	"context"
	"errors"
	"testing"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyNetwork "github.com/moby/moby/api/types/network"
	mobyClient "github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

// forgetfulDocker drops the network of a container that cannot start, as Docker 29.0 to 29.9 does.
type forgetfulDocker struct {
	mobyClient.APIClient

	networks map[string]*mobyNetwork.EndpointSettings
}

func (d *forgetfulDocker) ContainerInspect(context.Context, string, mobyClient.ContainerInspectOptions) (mobyClient.ContainerInspectResult, error) {
	left := map[string]*mobyNetwork.EndpointSettings{}
	for name, endpoint := range d.networks {
		left[name] = endpoint
	}
	return mobyClient.ContainerInspectResult{Container: mobyContainer.InspectResponse{NetworkSettings: &mobyContainer.NetworkSettings{Networks: left}}}, nil
}

func (d *forgetfulDocker) ContainerStart(context.Context, string, mobyClient.ContainerStartOptions) (mobyClient.ContainerStartResult, error) {
	delete(d.networks, "notes_default")
	return mobyClient.ContainerStartResult{}, errors.New("port is already allocated")
}

func (d *forgetfulDocker) NetworkConnect(_ context.Context, name string, options mobyClient.NetworkConnectOptions) (mobyClient.NetworkConnectResult, error) {
	d.networks[name] = options.EndpointConfig
	return mobyClient.NetworkConnectResult{}, nil
}

func TestKeepNetworksGivesBackTheNetworkOfAFailedStart(t *testing.T) {
	database := &mobyNetwork.EndpointSettings{Aliases: []string{"db"}}
	docker := &forgetfulDocker{networks: map[string]*mobyNetwork.EndpointSettings{
		"notes_default":  {Aliases: []string{"app"}, NetworkID: "old"},
		"notes_database": database,
	}}

	_, err := KeepNetworks(docker).ContainerStart(t.Context(), "notes", mobyClient.ContainerStartOptions{})

	require.EqualError(t, err, "port is already allocated")
	require.Equal(t, map[string]*mobyNetwork.EndpointSettings{
		"notes_default":  {Aliases: []string{"app"}},
		"notes_database": database,
	}, docker.networks)
}
