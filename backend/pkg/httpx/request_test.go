package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsWebSocketUpgradeRequest(t *testing.T) {
	tests := []struct {
		name       string
		connection string
		upgrade    string
		want       bool
	}{
		{"websocket upgrade", "Upgrade", "websocket", true},
		{"case insensitive with token list", "keep-alive, UPGRADE", "WebSocket", true},
		{"plain request", "", "", false},
		{"upgrade to h2c", "Upgrade", "h2c", false},
		{"only upgrade header from reverse proxy", "", "websocket", false},
		{"only connection upgrade from reverse proxy", "upgrade, keep-alive", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", http.NoBody)
			if tt.connection != "" {
				r.Header.Set("Connection", tt.connection)
			}
			if tt.upgrade != "" {
				r.Header.Set("Upgrade", tt.upgrade)
			}
			{
				got := IsWebSocketUpgradeRequest(r)
				assert.Equal(t, tt.want, got,
					"IsWebSocketUpgradeRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateWebSocketOrigin(t *testing.T) {
	check := ValidateWebSocketOrigin("https://nestor.example.com")

	req := func(host, origin string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "https://"+host+"/ws", http.NoBody)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}

	assert.True(t, check(req("nestor.example.com", "https://nestor.example.com")))
	assert.False(t, check(req("nestor.example.com", "http://nestor.example.com")), "scheme mismatch must fail")
	assert.False(t, check(req("127.0.0.1:3552", "https://127.attacker.tld")), "127.* domain must not match localhost")
	assert.False(t, check(req("nestor.example.com", "null")), "Origin: null must fail")
	assert.True(t, check(req("127.0.0.1:3552", "http://localhost:3552")))

	schemeless := ValidateWebSocketOrigin("nestor.example.com")
	assert.False(t, schemeless(req("nestor.example.com", "null")), "schemeless APP_URL must not match Origin: null")
	assert.True(t, schemeless(req("nestor.example.com", "https://nestor.example.com")))
}

func TestGetClientBaseURLPrefersConfiguredAppURL(t *testing.T) {
	got := GetClientBaseURL("https://evil.example", "evil.example", "http", "evil.example", "https://nestor.example.com")
	assert.Equal(t, "https://nestor.example.com", got)

	local := GetClientBaseURL("http://192.168.1.50:3552", "", "", "192.168.1.50:3552", "http://localhost:3552")
	assert.Equal(t, "http://192.168.1.50:3552", local)
}
