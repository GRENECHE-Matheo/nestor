package httpx

import (
	"cmp"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type (
	HeaderSetter interface {
		SetHeader(key, value string)
	}
)

func SetJSONStreamHeaders(headers HeaderSetter) {
	headers.SetHeader("Content-Type", "application/x-json-stream")
	SetStreamHeaders(headers)
}

func SetStreamHeaders(headers HeaderSetter) {
	headers.SetHeader("Cache-Control", "no-store, no-cache, must-revalidate")
	headers.SetHeader("Connection", "keep-alive")
	headers.SetHeader("X-Accel-Buffering", "no")
}

func parseConfiguredAppURL(appURL string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(appURL)
	if trimmed == "" {
		return nil, false
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, false
	}
	return parsed, true
}

func canonicalHostPort(scheme, host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	switch strings.ToLower(scheme) {
	case "http":
		return strings.TrimSuffix(h, ":80")
	case "https":
		return strings.TrimSuffix(h, ":443")
	default:
		return h
	}
}

func ValidateWebSocketOrigin(appURL string) func(r *http.Request) bool {
	appURLParsed, hasAppURL := parseConfiguredAppURL(appURL)

	return func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			return true
		}

		originURL, err := url.Parse(origin)
		if err != nil || originURL.Host == "" || (originURL.Scheme != "http" && originURL.Scheme != "https") {
			return false
		}

		originScheme := strings.ToLower(originURL.Scheme)
		originHost := canonicalHostPort(originScheme, originURL.Host)

		if hasAppURL {
			appScheme := strings.ToLower(appURLParsed.Scheme)
			appHost := canonicalHostPort(appScheme, appURLParsed.Host)
			if originScheme == appScheme && originHost == appHost {
				return true
			}
		}

		if r.Host != "" {
			reqScheme := "http"
			if r.TLS != nil || (hasAppURL && strings.EqualFold(appURLParsed.Scheme, "https") && !isLocalhost(r.Host)) {
				reqScheme = "https"
			}
			if originScheme == reqScheme && originHost == canonicalHostPort(reqScheme, r.Host) {
				return true
			}
		}

		return isLocalhost(originURL.Host) && isLocalhost(r.Host)
	}
}

func IsWebSocketUpgradeRequest(r *http.Request) bool {
	connection := strings.ToLower(r.Header.Get("Connection"))
	upgrade := strings.ToLower(r.Header.Get("Upgrade"))

	switch {
	case !strings.Contains(connection, "upgrade"):
		return false
	case upgrade != "websocket":
		return false
	default:
		return true
	}
}

func isLocalhost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return false
	}
	hostOnly := trimmed
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		hostOnly = h
	}
	hostOnly = strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(hostOnly), "]"), "[")
	if hostOnly == "localhost" {
		return true
	}
	ip := net.ParseIP(hostOnly)
	return ip != nil && ip.IsLoopback()
}

func GetIntQueryParam(r *http.Request, name string, required bool) (int, error) {
	q := r.URL.Query()
	if !q.Has(name) || q.Get(name) == "" {
		if required {
			return 0, fmt.Errorf("missing numeric query parameter %s", name)
		}
		return 0, nil
	}
	n, err := strconv.Atoi(q.Get(name))
	if err != nil {
		return 0, fmt.Errorf("invalid numeric query parameter %s: %w", name, err)
	}
	return n, nil
}

func GetClientBaseURL(origin, forwardedHost, forwardedProto, host, appURL string) string {
	// When an explicit non-localhost APP_URL is configured (internet-facing deployment), trust it as the canonical base
	// URL so spoofed Origin/X-Forwarded-Host headers cannot poison OIDC redirect_uri values.
	if appParsed, ok := parseConfiguredAppURL(appURL); ok && !isLocalhost(appParsed.Host) {
		return strings.TrimSuffix(appParsed.Scheme+"://"+appParsed.Host, "/")
	}

	if origin != "" {
		if parsed, err := url.Parse(origin); err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host
		}
	}

	scheme := "http"
	if u, ok := parseConfiguredAppURL(appURL); ok {
		scheme = u.Scheme
	}

	if forwardedProto == "http" || forwardedProto == "https" {
		scheme = forwardedProto
	}

	if forwardedHost != "" && !strings.ContainsAny(forwardedHost, "/\\@ \t\r\n") {
		return fmt.Sprintf("%s://%s", scheme, forwardedHost)
	}

	if host != "" && !strings.ContainsAny(host, "/\\@ \t\r\n") {
		return fmt.Sprintf("%s://%s", scheme, host)
	}

	return strings.TrimSuffix(cmp.Or(appURL, "http://localhost:3552"), "/")
}
