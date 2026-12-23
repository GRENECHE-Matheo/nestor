package remote

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app/updater/labels"

	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/pkg/selfcontainer"
	"getarcane.dev/arcane/v3/pkg/tailnet"
	"getarcane.dev/types/v3"
)

type (
	// serverApps reaches the apps of the server from Nestor, by the ports they publish at home.
	serverApps struct {
		hostsAt   time.Time
		checkedAt time.Time
		docker    *dockerInternal.DockerClientService
		hosts     []string
		mu        sync.Mutex
		// hidden is true when the user keeps the apps at home.
		hidden   atomic.Bool
		noAnswer bool
	}

	hostApp struct {
		image *regexp.Regexp
		port  uint16
	}
)

const (
	dialTimeout = 3 * time.Second
	hostsTTL    = 5 * time.Minute
	checkTTL    = 2 * time.Minute
	// checkedPorts is how many ports are tried before Nestor says that it reaches no app.
	checkedPorts = 6
)

// hostApps are the apps that use the network of the server directly, so that Docker does not know their port. The home
// page gives them the same ports.
var hostApps = []hostApp{
	{image: regexp.MustCompile(`(?i)(?:^|/)home-assistant(?:[:@]|$)`), port: 8123},
	{image: regexp.MustCompile(`(?i)(?:^|/)(?:plex|pms-docker)(?:[:@]|$)`), port: 32400},
}

// dial connects to the app published on a port. A port open on the server itself only stays there.
func (a *serverApps) dial(ctx context.Context, port uint16) (net.Conn, error) {
	if a.hidden.Load() {
		return nil, tailnet.ErrNoApp
	}
	ports, err := a.ports(ctx)
	if err != nil {
		return nil, err
	}
	address, found := ports[port]
	if !found {
		return nil, tailnet.ErrNoApp
	}
	return a.connect(ctx, address, port)
}

// ports lists the TCP ports of the running apps with the address each one answers on; an empty one means any.
func (a *serverApps) ports(ctx context.Context) (map[uint16]string, error) {
	containers, err := a.docker.ListContainers(ctx, false)
	if err != nil {
		return nil, err
	}
	ports := map[uint16]string{}
	for _, c := range containers {
		if c.State != mobyContainer.StateRunning || labels.IsArcaneContainer(c.Labels) {
			continue
		}
		if c.HostConfig.NetworkMode == "host" {
			for _, app := range hostApps {
				if app.image.MatchString(c.Image) {
					ports[app.port] = ""
				}
			}
			continue
		}
		for _, port := range c.Ports {
			if port.Type != "tcp" || port.PublicPort == 0 || port.IP.IsLoopback() {
				continue
			}
			address := ""
			if port.IP.IsValid() && !port.IP.IsUnspecified() {
				address = port.IP.String()
			}
			ports[port.PublicPort] = address
		}
	}
	return ports, nil
}

func (a *serverApps) connect(ctx context.Context, address string, port uint16) (net.Conn, error) {
	hosts := []string{address}
	if address == "" {
		hosts = a.serverHosts(ctx)
	}
	var failures []error
	for _, host := range hosts {
		conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
		if err == nil {
			a.prefer(host)
			return conn, nil
		}
		failures = append(failures, err)
	}
	return nil, cmp.Or(errors.Join(failures...), errors.New("the server does not answer Nestor"))
}

// serverHosts lists the addresses of the server, seen from Nestor's container: the gateways of its networks, then the
// names Docker Desktop and Podman give it.
func (a *serverApps) serverHosts(ctx context.Context) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.hosts) > 0 && time.Since(a.hostsAt) < hostsTTL {
		return slices.Clone(a.hosts)
	}
	hosts, err := a.findHosts(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Failed to find the address of the server from Nestor's container", "error", err)
	}
	a.hosts, a.hostsAt = hosts, time.Now()
	return slices.Clone(hosts)
}

func (a *serverApps) findHosts(ctx context.Context) ([]string, error) {
	if !selfcontainer.RunningInContainer() {
		return []string{"127.0.0.1"}, nil
	}
	names := []string{"host.docker.internal", "host.containers.internal"}
	dockerClient, err := a.docker.GetClient(ctx)
	if err != nil {
		return names, err
	}
	self, err := selfcontainer.InspectCurrentArcaneContainer(ctx, dockerClient)
	if err != nil {
		return names, err
	}
	if self.HostConfig != nil && self.HostConfig.NetworkMode.IsHost() {
		return []string{"127.0.0.1"}, nil
	}
	if self.NetworkSettings == nil {
		return names, nil
	}
	var gateways []string
	for _, endpoint := range self.NetworkSettings.Networks {
		if endpoint == nil || !endpoint.Gateway.IsValid() {
			continue
		}
		// The gateway of another kind of network is the home router, not the server.
		network, inspectErr := dockerClient.NetworkInspect(ctx, endpoint.NetworkID, mobyClient.NetworkInspectOptions{})
		if inspectErr == nil && network.Network.Driver == "bridge" {
			gateways = append(gateways, endpoint.Gateway.String())
		}
	}
	slices.Sort(gateways)
	return append(gateways, names...), nil
}

// prefer tries first the address that answered last.
func (a *serverApps) prefer(host string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index := slices.Index(a.hosts, host); index > 0 {
		a.hosts = slices.Insert(slices.Delete(a.hosts, index, index+1), 0, host)
	}
}

// blocked tells whether Nestor reaches none of the apps, which is what a firewall on the server does.
func (a *serverApps) blocked(ctx context.Context) bool {
	a.mu.Lock()
	known, noAnswer := time.Since(a.checkedAt) < checkTTL, a.noAnswer
	a.mu.Unlock()
	if known {
		return noAnswer
	}
	ports, err := a.ports(ctx)
	if err != nil {
		return false
	}
	checkCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	answers := make(chan bool, checkedPorts)
	tried := 0
	for port, address := range ports {
		if tried == checkedPorts {
			break
		}
		tried++
		go func() {
			conn, dialErr := a.connect(checkCtx, address, port)
			if dialErr == nil {
				_ = conn.Close()
			}
			answers <- dialErr == nil
		}()
	}
	reached := tried == 0
	for range tried {
		if reached = <-answers; reached {
			break
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checkedAt, a.noAnswer = time.Now(), !reached
	return a.noAnswer
}

// privateServer answers on the private address like the server of the home address.
func privateServer(web *http.Server) *http.Server {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)
	return &http.Server{
		Handler:           web.Handler,
		Protocols:         &protocols,
		ReadHeaderTimeout: web.ReadHeaderTimeout,
		IdleTimeout:       web.IdleTimeout,
		BaseContext:       web.BaseContext,
		ConnContext:       web.ConnContext,
		HTTP2:             web.HTTP2,
	}
}

func closeNode(ctx context.Context, node *tailnet.Node) error {
	closeCtx, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	return node.Close(closeCtx)
}

func deviceDto(device tailnet.Device) types.RemoteDevice {
	//exhaustruct:enforce
	dto := types.RemoteDevice{Name: device.Name, OS: device.OS, Online: device.Online, LastSeen: nil}
	if !device.LastSeen.IsZero() {
		dto.LastSeen = &device.LastSeen
	}
	return dto
}
