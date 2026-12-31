package remote

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// pageTimeout bounds the wait for the first words of a page.
const pageTimeout = 5 * time.Second

// Answers tells whether a page answers on a port that an app publishes at home. What the page says does not matter: many ask for
// an account first.
func (s *RemoteService) Answers(ctx context.Context, port int) bool {
	ports, err := s.server.ports(ctx)
	if err != nil || port <= 0 || port > 65535 {
		return false
	}
	app, found := ports[uint16(port)]
	if !found {
		return false
	}
	client := &http.Client{
		Timeout: pageTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return s.server.connect(ctx, app, uint16(port))
			},
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // Apps sign their first certificate themselves, and nothing is read.
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, scheme := range []string{"http", "https"} {
		address := url.URL{Scheme: scheme, Host: net.JoinHostPort("localhost", strconv.Itoa(port)), Path: "/"}
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), http.NoBody)
		if requestErr != nil {
			return false
		}
		if response, answerErr := client.Do(request); answerErr == nil {
			_ = response.Body.Close()
			return true
		}
	}
	return false
}
