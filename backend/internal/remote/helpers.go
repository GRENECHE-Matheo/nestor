package remote

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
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
		// placeUntil is when the place has to be looked at again.
		placeUntil time.Time
		checkedAt  time.Time
		docker     *dockerInternal.DockerClientService
		place      place
		mu         sync.Mutex
		// hidden is true when the user keeps the apps at home.
		hidden   atomic.Bool
		noAnswer bool
	}

	// place is where Nestor runs.
	place struct {
		// hosts are the addresses of the server, seen from Nestor's container.
		hosts []string
		// networks are the Docker networks of that container.
		networks []string
		// inside are the addresses that exist only inside the server, between its containers.
		inside []netip.Prefix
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
	placeTTL    = 5 * time.Minute
	// placeRetry comes sooner, after Docker did not answer.
	placeRetry   = 15 * time.Second
	placeTimeout = 10 * time.Second
	checkTTL     = 2 * time.Minute
	// checkedPorts is how many ports are tried before Nestor says that it reaches no app.
	checkedPorts = 6
	// besideNestor is added to the ports 80 and 443 of the apps, which Nestor itself holds on the private address. The
	// interface adds it too. Browsers refuse to open 10080.
	besideNestor = 20_000
	// privateHeader tells the interface that it is open on the private address, where every app answers over HTTPS.
	privateHeader = "X-Nestor-Private-Address"
)

// hostApps are the apps that use the network of the server directly, so that Docker does not know their port. The home
// page gives them the same ports.
var hostApps = []hostApp{
	{image: regexp.MustCompile(`(?i)(?:^|/)home-assistant(?:[:@]|$)`), port: 8123},
	{image: regexp.MustCompile(`(?i)(?:^|/)(?:plex|pms-docker)(?:[:@]|$)`), port: 32400},
}

// dial connects to the app published on a port. A port that only the server itself or its containers can open stays there.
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
	here := a.whereabouts(ctx)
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
			app := appPort{direct: directAddresses(c.NetworkSettings, here.networks, port.PrivatePort)}
			if port.IP.IsValid() && !port.IP.IsUnspecified() {
				if !here.opensAtHome(port.IP) {
					continue
				}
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
		hosts = a.whereabouts(ctx).hosts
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

// opensAtHome tells whether the home network reaches an address of the server. Unknown means no.
func (p place) opensAtHome(address netip.Addr) bool {
	return len(p.inside) > 0 && !slices.ContainsFunc(p.inside, func(prefix netip.Prefix) bool { return prefix.Contains(address.Unmap()) })
}

// whereabouts looks at Docker from time to time, and keeps what it knows while Docker does not answer.
func (a *serverApps) whereabouts(ctx context.Context) place {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Now().Before(a.placeUntil) {
		return a.place
	}
	// The answer serves everyone: it does not depend on the one who asked first.
	findCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), placeTimeout)
	defer cancel()
	found, err := a.find(findCtx)
	if err != nil {
		slog.WarnContext(ctx, "Failed to find the address of the server from Nestor's container", "error", err)
		a.placeUntil = time.Now().Add(placeRetry)
		if len(a.place.hosts) == 0 {
			a.place = found
		}
		return a.place
	}
	a.place, a.placeUntil = found, time.Now().Add(placeTTL)
	return a.place
}

// find lists the addresses of the server: the gateways of the networks of Nestor's container, then the names Docker
// Desktop and Podman give it.
func (a *serverApps) find(ctx context.Context) (place, error) {
	contained := selfcontainer.RunningInContainer()
	found := place{hosts: []string{"127.0.0.1"}}
	if contained {
		found.hosts = []string{"host.docker.internal", "host.containers.internal"}
	}
	dockerClient, err := a.docker.GetClient(ctx)
	if err != nil {
		return found, err
	}
	// Without this list, the apps on Nestor's own networks still answer.
	known, listErr := dockerClient.NetworkList(ctx, mobyClient.NetworkListOptions{})
	bridges := map[string]bool{}
	for _, network := range known.Items {
		// The addresses of another kind of network are those of the home network.
		if network.Driver != "bridge" {
			continue
		}
		bridges[network.ID] = true
		for _, addresses := range network.IPAM.Config {
			if addresses.Subnet.IsValid() {
				found.inside = append(found.inside, addresses.Subnet)
			}
		}
	}
	if !contained {
		return found, listErr
	}
	self, err := selfcontainer.InspectCurrentArcaneContainer(ctx, dockerClient)
	if err != nil {
		return found, errors.Join(listErr, err)
	}
	if self.HostConfig != nil && self.HostConfig.NetworkMode.IsHost() {
		found.hosts = []string{"127.0.0.1"}
		return found, listErr
	}
	if self.NetworkSettings == nil {
		return found, listErr
	}
	var gateways []string
	for _, endpoint := range self.NetworkSettings.Networks {
		if endpoint == nil {
			continue
		}
		found.networks = append(found.networks, endpoint.NetworkID)
		if endpoint.Gateway.IsValid() && bridges[endpoint.NetworkID] {
			gateways = append(gateways, endpoint.Gateway.String())
		}
	}
	slices.Sort(gateways)
	found.hosts = append(gateways, found.hosts...)
	return found, listErr
}

// prefer tries first the address that answered last.
func (a *serverApps) prefer(host string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index := slices.Index(a.place.hosts, host); index > 0 {
		others := slices.Delete(slices.Clone(a.place.hosts), index, index+1)
		a.place.hosts = slices.Insert(others, 0, host)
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
	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dialTimeout)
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
