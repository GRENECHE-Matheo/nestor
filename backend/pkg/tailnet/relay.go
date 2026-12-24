package tailnet

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"getarcane.dev/arcane/v3/pkg/cookie"
)

type (
	getCertificate func(*tls.ClientHelloInfo) (*tls.Certificate, error)

	// appRelay passes what arrives on the ports of the private address to the apps of the server. A browser that asks
	// for HTTPS gets the certificate of the private address, whatever the app speaks; the rest goes through untouched.
	appRelay struct {
		dial      func(ctx context.Context, port uint16) (net.Conn, error)
		host      func() string
		config    *tls.Config
		web       *http.Server
		listener  *handedListener
		transport *http.Transport
		secure    sync.Map // port of an app -> secureAnswer
		open      sync.Map // *appConn -> nothing
	}

	// appConn is a connection to an app, which closeApps can end.
	appConn struct {
		net.Conn
		relay *appRelay
	}

	secureAnswer struct {
		until  time.Time
		secure bool
	}

	// clientHello is what a client says before its connection is encrypted.
	clientHello struct {
		name      string
		protocols []string
	}

	// handedListener gives an HTTP server the connections that were already accepted.
	handedListener struct {
		connections chan net.Conn
		closed      chan struct{}
		once        sync.Once
	}

	// startedConn is a connection that waits for the first byte of the other side.
	startedConn struct {
		net.Conn
		reader  *bufio.Reader
		started chan struct{}
		first   byte
	}

	helloConn struct {
		net.Conn
		io.Reader
	}
)

const (
	headerTimeout = 10 * time.Second
	dialTimeout   = 10 * time.Second
	// silentClient is how long a client may stay silent before the app is reached: some protocols let the server talk
	// first.
	silentClient = 250 * time.Millisecond
	// secureTTL is how long Nestor remembers whether an app itself speaks HTTPS.
	secureTTL = 10 * time.Minute
	// unsureTTL is shorter, for an app that answered neither way: it may be starting.
	unsureTTL   = 2 * time.Second
	webProtocol = "http/1.1"
	// maxHello is the biggest first record of a TLS connection, with its header.
	maxHello     = 5 + 1<<14 + 256
	tlsHandshake = 0x16
)

var errHelloRead = errors.New("the server name is known")

func newAppRelay(dial func(context.Context, uint16) (net.Conn, error), certificate getCertificate, host func() string) *appRelay {
	relay := &appRelay{
		host:     host,
		config:   &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{webProtocol}, GetCertificate: certificate},
		listener: &handedListener{connections: make(chan net.Conn), closed: make(chan struct{})},
	}
	relay.dial = func(ctx context.Context, port uint16) (net.Conn, error) {
		conn, err := dial(ctx, port)
		if err != nil {
			return nil, err
		}
		app := &appConn{Conn: conn, relay: relay}
		relay.open.Store(app, nil)
		return app, nil
	}
	dialPort := func(ctx context.Context, _, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return nil, err
		}
		return relay.dial(ctx, uint16(number))
	}
	relay.transport = &http.Transport{
		DialContext: dialPort,
		// The app is on this very server, and its own certificate is almost always home-made.
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, // #nosec G402
		TLSHandshakeTimeout: dialTimeout,
		IdleConnTimeout:     90 * time.Second,
		MaxIdleConnsPerHost: 16,
		DisableCompression:  true,
	}
	relay.web = &http.Server{Handler: relay.proxy(), ReadHeaderTimeout: headerTimeout, IdleTimeout: 2 * time.Minute}
	go func() { _ = relay.web.Serve(relay.listener) }()
	return relay
}

func (a *appRelay) close() error {
	a.closeApps()
	return a.web.Close()
}

// closeApps ends every connection to an app, even those a page keeps open.
func (a *appRelay) closeApps() {
	a.open.Range(func(conn, _ any) bool {
		if app, ok := conn.(*appConn); ok {
			_ = app.Close()
		}
		return true
	})
}

// handle passes one connection of the private network, once it knows who talks first and how.
func (a *appRelay) handle(conn net.Conn) {
	ctx := context.Background() //nolint:forbidigo // A connection of the private network has no request context.
	client := startReading(conn, maxHello)
	var app *startedConn
	select {
	case <-client.started:
	case <-time.After(silentClient):
		if app = a.reach(ctx, client); app == nil {
			return
		}
		select {
		case <-client.started:
		case <-app.started:
		}
	}
	if client.hasStarted() && (app == nil || !app.hasStarted()) && a.isForUs(ctx, client) {
		if app != nil {
			_ = app.Close()
		}
		a.listener.hand(tls.Server(client, a.config))
		return
	}
	if app == nil {
		if app = a.reach(ctx, client); app == nil {
			return
		}
	}
	defer func() { _, _ = client.Close(), app.Close() }()
	var copies sync.WaitGroup
	copies.Go(func() { copyThenClose(app, client) })
	copies.Go(func() { copyThenClose(client, app) })
	copies.Wait()
}

// reach connects to the app a client asks for, or hangs up.
func (a *appRelay) reach(ctx context.Context, client net.Conn) *startedConn {
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	port := portOf(client)
	app, err := a.dial(dialCtx, port)
	if err != nil {
		slog.DebugContext(ctx, "No app answers a connection of the private network", "port", port, "error", err)
		_ = client.Close()
		return nil
	}
	return startReading(app, 1<<12)
}

// isForUs tells whether a client wants a web page of the private address, rather than a name the app knows or another
// protocol, such as mail.
func (a *appRelay) isForUs(ctx context.Context, client *startedConn) bool {
	if client.first != tlsHandshake {
		return false
	}
	hello := readHello(client.reader)
	if hello.name == "" || !strings.EqualFold(hello.name, a.host()) {
		return false
	}
	if len(hello.protocols) > 0 {
		return slices.Contains(hello.protocols, webProtocol)
	}
	// This client is no browser. An app that encrypts by itself understands it better than Nestor does.
	return !a.speaksTLS(ctx, portOf(client))
}

// proxy answers browsers that opened an app over HTTPS.
func (a *appRelay) proxy() http.Handler {
	return &httputil.ReverseProxy{
		Transport:     a.transport,
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			port := requestPort(r.In)
			scheme := "http"
			if a.speaksTLS(r.In.Context(), port) {
				scheme = "https"
			}
			r.SetURL(&url.URL{Scheme: scheme, Host: net.JoinHostPort("app", strconv.Itoa(int(port)))})
			r.Out.Host = r.In.Host
			// No X-Forwarded-For: several apps refuse the requests of a proxy they were not told about.
			r.Out.Header.Set("X-Forwarded-Proto", "https")
			withoutNestorCookies(r.Out)
		},
		ModifyResponse: func(response *http.Response) error {
			keepOnHTTPS(response)
			// An app that thinks it is open over HTTP also writes such links in its pages.
			response.Header.Add("Content-Security-Policy", "upgrade-insecure-requests")
			keepNestorCookies(response)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			status, message := http.StatusBadGateway, "Cette appli ne répond pas. / This app does not answer."
			if errors.Is(err, ErrNoApp) {
				status, message = http.StatusNotFound, "Aucune appli à cette adresse. / No app at this address."
			}
			if !errors.Is(err, context.Canceled) {
				// It may have changed between HTTP and HTTPS.
				a.secure.Delete(requestPort(r))
			}
			slog.DebugContext(r.Context(), "An app did not answer the private network", "port", requestPort(r), "error", err)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, message)
		},
	}
}

// speaksTLS tells whether an app expects HTTPS itself, by trying.
func (a *appRelay) speaksTLS(ctx context.Context, port uint16) bool {
	if known, ok := a.secure.Load(port); ok {
		if answer, valid := known.(secureAnswer); valid && time.Now().Before(answer.until) {
			return answer.secure
		}
	}
	tryCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, err := a.dial(tryCtx, port)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	err = tls.Client(conn, a.transport.TLSClientConfig).HandshakeContext(tryCtx)
	if ctx.Err() != nil {
		return false
	}
	answer := secureAnswer{until: time.Now().Add(secureTTL), secure: err == nil}
	if _, plain := errors.AsType[tls.RecordHeaderError](err); err != nil && !plain {
		answer.until = time.Now().Add(unsureTTL)
	}
	a.secure.Store(port, answer)
	return answer.secure
}

func (c *appConn) Close() error {
	c.relay.open.Delete(c)
	return c.Conn.Close()
}

func (c *appConn) CloseWrite() error { return closeWrite(c.Conn) }

func (l *handedListener) hand(conn net.Conn) {
	select {
	case l.connections <- conn:
	case <-l.closed:
		_ = conn.Close()
	}
}

func (l *handedListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.connections:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *handedListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *handedListener) Addr() net.Addr { return &net.TCPAddr{} }

func startReading(conn net.Conn, size int) *startedConn {
	c := &startedConn{Conn: conn, reader: bufio.NewReaderSize(conn, size), started: make(chan struct{})}
	go func() {
		defer close(c.started)
		if start, err := c.reader.Peek(1); err == nil {
			c.first = start[0]
		}
	}()
	return c
}

func (c *startedConn) hasStarted() bool {
	select {
	case <-c.started:
		return true
	default:
		return false
	}
}

func (c *startedConn) Read(p []byte) (int, error) {
	<-c.started
	return c.reader.Read(p)
}

// CloseWrite tells the other side that nothing more comes, while its answer can still arrive.
func (c *startedConn) CloseWrite() error { return closeWrite(c.Conn) }

func (c helloConn) Read(p []byte) (int, error) { return c.Reader.Read(p) }

func (c helloConn) Write(p []byte) (int, error) { return len(p), nil }

// readHello reads what a TLS client asks for, and leaves the connection as it was.
func readHello(reader *bufio.Reader) clientHello {
	header, err := reader.Peek(5)
	if err != nil {
		return clientHello{}
	}
	record, err := reader.Peek(min(5+int(header[3])<<8+int(header[4]), maxHello))
	if err != nil {
		return clientHello{}
	}
	var asked clientHello
	_ = tls.Server(helloConn{Reader: bytes.NewReader(record)}, &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			asked = clientHello{name: hello.ServerName, protocols: hello.SupportedProtos}
			return nil, errHelloRead
		},
	}).Handshake()
	return asked
}

func copyThenClose(to, from net.Conn) {
	_, _ = io.Copy(to, from)
	if closeWrite(to) != nil {
		_ = to.Close()
	}
}

func closeWrite(conn net.Conn) error {
	half, ok := conn.(interface{ CloseWrite() error })
	if !ok {
		return errors.ErrUnsupported
	}
	return half.CloseWrite()
}

func portOf(conn net.Conn) uint16 {
	if address, ok := conn.LocalAddr().(*net.TCPAddr); ok {
		return uint16(address.Port) //nolint:gosec // A TCP port.
	}
	return 0
}

func requestPort(r *http.Request) uint16 {
	if address, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
		return uint16(address.Port) //nolint:gosec // A TCP port.
	}
	return 0
}

// withoutNestorCookies keeps Nestor's session away from the apps: a browser sends the cookies of a name to all its
// ports.
func withoutNestorCookies(r *http.Request) {
	lines := r.Header.Values("Cookie")
	r.Header.Del("Cookie")
	for _, line := range lines {
		kept := slices.DeleteFunc(strings.Split(line, ";"), isNestorCookie)
		if len(kept) > 0 {
			r.Header.Add("Cookie", strings.TrimSpace(strings.Join(kept, ";")))
		}
	}
}

func isNestorCookie(pair string) bool {
	name, _, _ := strings.Cut(pair, "=")
	return cookie.IsSecureSession(strings.TrimSpace(name))
}

// keepNestorCookies refuses that an app replaces Nestor's session.
func keepNestorCookies(response *http.Response) {
	lines := response.Header.Values("Set-Cookie")
	response.Header.Del("Set-Cookie")
	for _, line := range lines {
		if !isNestorCookie(line) {
			response.Header.Add("Set-Cookie", line)
		}
	}
}

// keepOnHTTPS corrects the redirects of an app that thinks it is open over HTTP.
func keepOnHTTPS(response *http.Response) {
	location := response.Header.Get("Location")
	if rest, found := strings.CutPrefix(location, "http://"+response.Request.Host); found {
		response.Header.Set("Location", "https://"+response.Request.Host+rest)
	}
}
