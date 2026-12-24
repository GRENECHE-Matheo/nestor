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
		// networks are the Docker networks of Nestor's own container.
		networks []string
		mu       sync.Mutex
		// hidden is true when the user keeps the apps at home.
		hidden   atomic.Bool
		noAnswer bool
	}

	// appPort is where an app answers.
	appPort struct {
		// address is the only address of the server that has the port; empty means any.
		address string
		// direct are the addresses of the app on the networks it shares with Nestor, which no firewall of the server closes.
		direct []string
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
	// besideNestor is added to the ports 80 and 443 of the apps, which Nestor itself holds on the private address. The
	// interface adds it too.
	besideNestor = 10_000
	// privateHeader tells the interface that it is open on the private address, where every app answers over HTTPS.
	privateHeader = "X-Nestor-Private-Address"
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
	app, found := ports[port]
	if !found && (port == besideNestor+80 || port == besideNestor+443) {
		port -= besideNestor
		app, found = ports[port]
	}
	if !found {
		return nil, tailnet.ErrNoApp
	}
	return a.connect(ctx, app, port)
}

// ports lists the TCP ports of the running apps.
func (a *serverApps) ports(ctx context.Context) (map[uint16]appPort, error) {
	containers, err := a.docker.ListContainers(ctx, false)
	if err != nil {
		return nil, err
	}
	_, networks := a.server(ctx)
	ports := map[uint16]appPort{}
	for _, c := range containers {
		if c.State != mobyContainer.StateRunning || labels.IsArcaneContainer(c.Labels) {
			continue
		}
		if c.HostConfig.NetworkMode == "host" {
			for _, app := range hostApps {
				if app.image.MatchString(c.Image) {
					ports[app.port] = appPort{}
				}
			}
			continue
		}
		for _, port := range c.Ports {
			if port.Type != "tcp" || port.PublicPort == 0 || port.IP.IsLoopback() {
				continue
			}
			app := appPort{direct: directAddresses(c.NetworkSettings, networks, port.PrivatePort)}
			if port.IP.IsValid() && !port.IP.IsUnspecified() {
				app.address = port.IP.String()
			}
			ports[port.PublicPort] = app
		}
	}
	return ports, nil
}

func directAddresses(settings *mobyContainer.NetworkSettingsSummary, networks []string, port uint16) []string {
	if settings == nil {
		return nil
	}
	var addresses []string
	for _, endpoint := range settings.Networks {
		if endpoint != nil && endpoint.IPAddress.IsValid() && slices.Contains(networks, endpoint.NetworkID) {
			addresses = append(addresses, net.JoinHostPort(endpoint.IPAddress.String(), strconv.Itoa(int(port))))
		}
	}
	return addresses
}

func (a *serverApps) connect(ctx context.Context, app appPort, port uint16) (net.Conn, error) {
	var failures []error
	for _, address := range app.direct {
		conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "tcp", address)
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	hosts := []string{app.address}
	if app.address == "" {
		hosts, _ = a.server(ctx)
	}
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

// server lists the addresses of the server, seen from Nestor's container: the gateways of its networks, then the names
// Docker Desktop and Podman give it. It lists the networks of that container too.
func (a *serverApps) server(ctx context.Context) (hosts, networks []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.hosts) == 0 || time.Since(a.hostsAt) >= hostsTTL {
		var err error
		if a.hosts, a.networks, err = a.find(ctx); err != nil {
			slog.WarnContext(ctx, "Failed to find the address of the server from Nestor's container", "error", err)
		}
		a.hostsAt = time.Now()
	}
	return slices.Clone(a.hosts), slices.Clone(a.networks)
}

func (a *serverApps) find(ctx context.Context) (hosts, networks []string, err error) {
	if !selfcontainer.RunningInContainer() {
		return []string{"127.0.0.1"}, nil, nil
	}
	names := []string{"host.docker.internal", "host.containers.internal"}
	dockerClient, err := a.docker.GetClient(ctx)
	if err != nil {
		return names, nil, err
	}
	self, err := selfcontainer.InspectCurrentArcaneContainer(ctx, dockerClient)
	if err != nil {
		return names, nil, err
	}
	if self.HostConfig != nil && self.HostConfig.NetworkMode.IsHost() {
		return []string{"127.0.0.1"}, nil, nil
	}
	if self.NetworkSettings == nil {
		return names, nil, nil
	}
	var gateways []string
	for _, endpoint := range self.NetworkSettings.Networks {
		if endpoint == nil {
			continue
		}
		networks = append(networks, endpoint.NetworkID)
		if !endpoint.Gateway.IsValid() {
			continue
		}
		// The gateway of another kind of network is the home router, not the server.
		network, inspectErr := dockerClient.NetworkInspect(ctx, endpoint.NetworkID, mobyClient.NetworkInspectOptions{})
		if inspectErr == nil && network.Network.Driver == "bridge" {
			gateways = append(gateways, endpoint.Gateway.String())
		}
	}
	slices.Sort(gateways)
	return append(gateways, names...), networks, nil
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
	for port, app := range ports {
		if tried == checkedPorts {
			break
		}
		tried++
		go func() {
			conn, dialErr := a.connect(checkCtx, app, port)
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
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(privateHeader, "1")
			web.Handler.ServeHTTP(w, r)
		}),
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
