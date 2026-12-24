// Package tailnet makes Nestor a device of the user's own private network (Tailscale), without any other program. Only
// the devices of that network can reach it: nothing is opened on the Internet.
package tailnet

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/logtail"
	"tailscale.com/tsnet"
)

type (
	State string

	Options struct {
		// Web answers on the private address, over HTTPS.
		Web *http.Server
		// DialApp connects to the app published on a port of the server, or returns ErrNoApp.
		DialApp func(ctx context.Context, port uint16) (net.Conn, error)
		// Dir keeps the identity of the device: without it, someone has to sign in again.
		Dir string
		// Hostname is the name of the device, and the first word of its address.
		Hostname string
	}

	Status struct {
		// Expires is when someone has to sign in again; zero when never.
		Expires time.Time
		State   State
		// ActionURL is the page where the user has something to accept.
		ActionURL string
		// Host is the private name of the device, once it has one.
		Host    string
		Account string
		Problem string
		Devices []Device
		// Linked is true once someone has signed the device in, until Logout.
		Linked bool
	}

	// Device is another device of the same person.
	Device struct {
		LastSeen time.Time
		Name     string
		OS       string
		Online   bool
	}

	Node struct {
		httpsAskedAt  time.Time
		loginWantedAt time.Time
		certifiedAt   time.Time
		server        *tsnet.Server
		client        *local.Client
		apps          *appRelay
		cancel        context.CancelFunc
		done          chan struct{}
		// wake makes the device look at once at what it misses, for someone who waits in front of the page.
		wake     chan struct{}
		options  Options
		httpsURL string
		problem  string
		// certified is the name of the certificate looked at last, at certifiedAt. Only run uses them.
		certified string
		mu        sync.Mutex
		serving   bool
	}
)

const (
	StateStarting    State = "starting"
	StateSignIn      State = "signIn"
	StateApproval    State = "approval"
	StateHTTPS       State = "https"
	StateCertificate State = "certificate"
	StateReady       State = "ready"

	approvalURL = "https://login.tailscale.com/admin/machines"
	dnsURL      = "https://login.tailscale.com/admin/dns"
	// checkInterval is how often a device that is not ready yet looks at what it still misses.
	checkInterval = 2 * time.Second
	// keepInterval is how often a device that answers checks that it still can.
	keepInterval = time.Minute
	// askInterval spaces the questions to the network's operator.
	askInterval = 30 * time.Second
	askTimeout  = 10 * time.Second
	// certificateInterval is how often the certificate is looked at, which renews it in time.
	certificateInterval = time.Hour
	// certificateMargin is what is left of a certificate when its renewal has clearly failed.
	certificateMargin = 3 * 24 * time.Hour
	// goodbyeTimeout is how long the open pages may finish before the device leaves.
	goodbyeTimeout = time.Second
	// linkTimeout bounds the wait for a sign-in link, looked for every linkInterval.
	linkTimeout  = 15 * time.Second
	linkInterval = 200 * time.Millisecond
	// certificateTimeout covers the first certificate, which goes through a DNS record.
	certificateTimeout = 3 * time.Minute
	minDelay           = 15 * time.Second
	maxDelay           = 30 * time.Second
	// maxCertificateDelay is longer, because the certificate authority limits the attempts.
	maxCertificateDelay = 15 * time.Minute
)

var (
	// ErrNoApp is returned for a port that no app of the server publishes.
	ErrNoApp = errors.New("no app on this port")

	errCertificate = errors.New("get the certificate")
	// errRenewal leaves a certificate that still works for a few days.
	errRenewal = fmt.Errorf("%w again", errCertificate)
)

// Start connects the device. It returns before the network answers: Status tells what is left to do.
func Start(ctx context.Context, options Options) (*Node, error) {
	// Nothing about the user's server goes to the logs of the network's operator, nor fills the disk waiting for it.
	envknob.SetNoLogsNoSupport()
	logtail.Disable()

	node := &Node{
		options: options,
		server: &tsnet.Server{
			Dir:      options.Dir,
			Hostname: options.Hostname,
			Logf:     func(string, ...any) {},
			// The sign-in link would be written in Nestor's own logs.
			UserLogf: func(string, ...any) {},
		},
		done: make(chan struct{}),
		wake: make(chan struct{}, 1),
	}
	if err := node.server.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("start the private network: %w", err), ignoreClosed(node.server.Close()))
	}
	client, err := node.server.LocalClient()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("read the private network: %w", err), ignoreClosed(node.server.Close()))
	}
	node.client = client
	node.apps = newAppRelay(options.DialApp, client.GetCertificate, node.host)

	runCtx, cancel := context.WithCancel(ctx)
	node.cancel = cancel
	go node.run(runCtx)
	return node, nil
}

// Close leaves the network until the next Start. The device stays known. A library that takes longer than ctx, which
// happens in the middle of a certificate, finishes on its own.
func (n *Node) Close(ctx context.Context) error {
	n.cancel()
	closed := make(chan error, 1)
	go func() {
		<-n.done
		pagesCtx, cancel := context.WithTimeout(ctx, goodbyeTimeout)
		defer cancel()
		if err := n.options.Web.Shutdown(pagesCtx); err != nil {
			// Pages that stay open keep a connection: they do not hold Nestor back.
			_ = n.options.Web.Close()
		}
		closed <- errors.Join(n.apps.close(), ignoreClosed(n.server.Close()))
	}()
	select {
	case err := <-closed:
		return err
	case <-ctx.Done():
		return fmt.Errorf("close the private network: %w", ctx.Err())
	}
}

// CloseApps ends the connections to the apps that are open now.
func (n *Node) CloseApps() { n.apps.closeApps() }

// Logout makes the network forget the device's sign-in. Close it next.
func (n *Node) Logout(ctx context.Context) error {
	return n.client.Logout(ctx)
}

// Renew asks for a new sign-in link, and waits for it; the device keeps working until someone uses it.
func (n *Node) Renew(ctx context.Context) error {
	if err := n.client.StartLoginInteractive(ctx); err != nil {
		return err
	}
	waitCtx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	for {
		status, err := n.client.StatusWithoutPeers(waitCtx)
		if err != nil {
			return err
		}
		if status.AuthURL != "" {
			return nil
		}
		select {
		case <-waitCtx.Done():
			return waitCtx.Err()
		case <-time.After(linkInterval):
		}
	}
}

func (n *Node) Status(ctx context.Context) (Status, error) {
	raw, err := n.client.Status(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("read the private network: %w", err)
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	status := Status{State: StateStarting, ActionURL: raw.AuthURL, Host: hostOf(raw), Problem: n.problem, Linked: raw.HaveNodeKey}
	switch raw.BackendState {
	case ipn.NeedsLogin.String():
		if raw.AuthURL != "" {
			status.State = StateSignIn
			break
		}
		select {
		case n.wake <- struct{}{}:
		default:
		}
	case ipn.NeedsMachineAuth.String():
		status.State = StateApproval
		status.ActionURL = approvalURL
	case ipn.Running.String():
		status.State = n.runningState(raw)
		if status.State == StateHTTPS {
			status.ActionURL = n.httpsURL
		}
	}
	if status.State == StateStarting && status.Problem == "" {
		status.Problem = strings.Join(raw.Health, "\n")
	}
	if raw.Self == nil {
		return status, nil
	}
	status.Account = raw.User[raw.Self.UserID].LoginName
	if raw.Self.KeyExpiry != nil {
		status.Expires = *raw.Self.KeyExpiry
	}
	status.Devices = devicesOf(raw)
	return status, nil
}

func (n *Node) runningState(raw *ipnstate.Status) State {
	switch {
	case len(raw.CertDomains) == 0 && n.httpsURL == "":
		// The link to show is on its way.
		return StateStarting
	case len(raw.CertDomains) == 0:
		return StateHTTPS
	case n.serving:
		return StateReady
	default:
		return StateCertificate
	}
}

// run does all that needs nobody: it asks for the links to show, gets the certificate and answers on the private address.
func (n *Node) run(ctx context.Context) {
	defer close(n.done)
	var delay time.Duration
	wait := checkInterval
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.wake:
		case <-time.After(wait):
		}
		err := n.advance(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			longest := maxDelay
			if errors.Is(err, errCertificate) {
				longest = maxCertificateDelay
			}
			delay = min(max(2*delay, minDelay), longest)
			wait = delay
			slog.WarnContext(ctx, "The private address is not ready", "error", err, "retryIn", delay)
			n.report(err.Error())
			continue
		}
		delay = 0
		wait = checkInterval
		if n.report("") {
			wait = keepInterval
		}
	}
}

func (n *Node) advance(ctx context.Context) error {
	status, err := n.client.StatusWithoutPeers(ctx)
	if err != nil {
		return err
	}
	if status.BackendState == ipn.NeedsLogin.String() && status.AuthURL == "" {
		return n.askForSignIn(ctx)
	}
	if status.BackendState != ipn.Running.String() {
		return nil
	}
	if len(status.CertDomains) == 0 {
		return n.askForHTTPS(ctx)
	}
	certificateErr := n.certify(ctx, status.CertDomains[0])
	if certificateErr != nil && !errors.Is(certificateErr, errRenewal) {
		return certificateErr
	}
	return errors.Join(n.serve(ctx), certificateErr)
}

// certify gets the certificate, and renews it in time when nobody opens the address.
func (n *Node) certify(ctx context.Context, domain string) error {
	if n.certified == domain && time.Since(n.certifiedAt) < certificateInterval {
		return nil
	}
	certificateCtx, cancel := context.WithTimeout(ctx, certificateTimeout)
	defer cancel()
	chain, key, err := n.client.CertPair(certificateCtx, domain)
	if err != nil {
		return fmt.Errorf("%w: %w", errCertificate, err)
	}
	pair, err := tls.X509KeyPair(chain, key)
	if err != nil {
		return fmt.Errorf("%w: %w", errCertificate, err)
	}
	// A renewal that fails gives the previous certificate, without an error.
	if left := time.Until(pair.Leaf.NotAfter); left < certificateMargin {
		return fmt.Errorf("%w: the current one ends on %s", errRenewal, pair.Leaf.NotAfter.Format(time.DateOnly))
	}
	n.certified, n.certifiedAt = domain, time.Now()
	return nil
}

// askForSignIn asks for a link when none came by itself, which happens once a sign-in has expired.
func (n *Node) askForSignIn(ctx context.Context) error {
	n.mu.Lock()
	due := !n.loginWantedAt.IsZero() && time.Since(n.loginWantedAt) > askInterval
	if due || n.loginWantedAt.IsZero() {
		n.loginWantedAt = time.Now()
	}
	n.mu.Unlock()
	if !due {
		return nil
	}
	return n.client.StartLoginInteractive(ctx)
}

// askForHTTPS finds the page where the user turns HTTPS on for their network.
func (n *Node) askForHTTPS(ctx context.Context) error {
	n.mu.Lock()
	due := n.httpsURL == "" || time.Since(n.httpsAskedAt) >= askInterval
	n.mu.Unlock()
	if !due {
		return nil
	}
	askCtx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	page := dnsURL
	answer, err := n.client.QueryFeature(askCtx, "serve")
	if err != nil {
		err = fmt.Errorf("ask for HTTPS: %w", err)
	} else {
		page = cmp.Or(answer.URL, dnsURL)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.httpsURL, n.httpsAskedAt = page, time.Now()
	return err
}

func (n *Node) serve(ctx context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.serving {
		return nil
	}
	secure, err := n.server.Listen("tcp", ":443")
	if err != nil {
		return fmt.Errorf("listen on the private address: %w", err)
	}
	plain, err := n.server.Listen("tcp", ":80")
	if err != nil {
		return errors.Join(fmt.Errorf("listen on the private address: %w", err), secure.Close())
	}
	n.server.RegisterFallbackTCPHandler(func(_, _ netip.AddrPort) (func(net.Conn), bool) { return n.apps.handle, true })

	config := &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}, GetCertificate: n.client.GetCertificate}
	go func() { logServeError(ctx, n.options.Web.Serve(tls.NewListener(secure, config))) }()
	go func() {
		redirect := &http.Server{Handler: http.HandlerFunc(n.redirect), ReadHeaderTimeout: headerTimeout}
		logServeError(ctx, redirect.Serve(plain))
	}()
	n.serving = true
	slog.InfoContext(ctx, "Nestor answers on its private address")
	return nil
}

func (n *Node) redirect(w http.ResponseWriter, r *http.Request) {
	host := n.host()
	if host == "" {
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
}

func (n *Node) host() string {
	domains := n.server.CertDomains()
	if len(domains) == 0 {
		return ""
	}
	return domains[0]
}

// report keeps what went wrong, and tells whether the private address answers.
func (n *Node) report(problem string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.problem = problem
	return n.serving
}

func hostOf(status *ipnstate.Status) string {
	if len(status.CertDomains) > 0 {
		return status.CertDomains[0]
	}
	if status.Self == nil {
		return ""
	}
	return strings.TrimSuffix(status.Self.DNSName, ".")
}

// devicesOf lists the other devices of the person who signed the server in, those seen last first.
func devicesOf(status *ipnstate.Status) []Device {
	var devices []Device
	for _, peer := range status.Peer {
		if peer.UserID != status.Self.UserID || peer.ShareeNode || (peer.Tags != nil && peer.Tags.Len() > 0) {
			continue
		}
		name, _, _ := strings.Cut(peer.DNSName, ".")
		//exhaustruct:enforce
		devices = append(devices, Device{Name: name, OS: peer.OS, LastSeen: peer.LastSeen, Online: peer.Online})
	}
	slices.SortFunc(devices, func(a, b Device) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		if order := b.LastSeen.Compare(a.LastSeen); order != 0 {
			return order
		}
		return strings.Compare(a.Name, b.Name)
	})
	return devices
}

func ignoreClosed(err error) error {
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return nil
	}
	return err
}

func logServeError(ctx context.Context, err error) {
	if ignoreClosed(err) != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.ErrorContext(ctx, "The private address stopped answering", "error", err)
	}
}
