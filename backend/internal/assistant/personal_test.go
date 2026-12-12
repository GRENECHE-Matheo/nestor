package assistant

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"getarcane.dev/types/v3"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPersonalProviders(t *testing.T) {
	for _, tc := range []struct{ mode, host, path, answer string }{
		{"openai", "api.openai.com", "/v1/responses", `{"output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"Bonjour"}]}]}`},
		{"anthropic", "api.anthropic.com", "/v1/messages", `{"content":[{"type":"text","text":"Bonjour"}]}`},
		{"gemini", "generativelanguage.googleapis.com", "/v1beta/openai/chat/completions", `{"choices":[{"message":{"content":"Bonjour"}}]}`},
		{"mistral", "api.mistral.ai", "/v1/chat/completions", `{"choices":[{"message":{"content":"Bonjour"}}]}`},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			s := newService()
			const sample = "placeholder"
			s.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
				require.Equal(t, tc.host, req.URL.Host)
				require.Equal(t, "https", req.URL.Scheme)
				require.Empty(t, req.URL.RawQuery)
				if tc.mode == "anthropic" {
					require.Equal(t, sample, req.Header.Get("x-api-key"))
					require.NotEmpty(t, req.Header.Get("anthropic-version"))
				} else {
					require.Equal(t, "Bearer "+sample, req.Header.Get("Authorization"))
				}
				out := tc.answer
				if req.Method == http.MethodGet {
					require.True(t, strings.HasSuffix(req.URL.Path, "/models"))
					out = `{"data":[{"id":"older","created":100},{"id":"models/demo-new","created":150},
                    {"id":"retired","deprecated":true},{"id":"demo-new"},{"id":"gpt-image-2"},
                    {"id":"unsupported","capabilities":{"completion_chat":false}},{"id":"placeholder"}]}`
				} else {
					require.Equal(t, tc.path, req.URL.Path)
					body, err := io.ReadAll(req.Body)
					require.NoError(t, err)
					require.NotContains(t, string(body), sample)
					var data map[string]any
					require.NoError(t, json.Unmarshal(body, &data))
					require.Equal(t, "demo-new", data["model"])
					if tc.mode == "openai" {
						require.Equal(t, false, data["store"])
						require.NotEmpty(t, data["input"])
					} else {
						require.NotEmpty(t, data["messages"])
					}
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(out))}, nil
			})
			ids, err := s.models(t.Context(), types.AssistantCatalog{Mode: tc.mode, PersonalKey: sample})
			require.NoError(t, err)
			require.Equal(t, []string{"demo-new", "older"}, ids)
			reply, err := s.reply(t.Context(), types.AssistantQuestion{Mode: tc.mode, PersonalKey: sample, Model: "demo-new", Question: "Bonjour"})
			require.NoError(t, err)
			require.Equal(t, "Bonjour", reply)
		})
	}
}

func TestPersonalIsolation(t *testing.T) {
	s := newService()
	for _, input := range []types.AssistantQuestion{
		{Mode: "api", PersonalKey: "placeholder"},
		{Mode: "local", PersonalKey: "placeholder"},
		{Mode: "openai", MistralKey: "placeholder"},
		{Mode: "https://example.com", PersonalKey: "placeholder"},
		{Mode: "gemini", PersonalKey: "line\nbreak"},
		{Mode: "anthropic", PersonalKey: "placeholder", Model: "bad model"},
	} {
		_, err := s.destination(input)
		require.Error(t, err)
	}
	legacy, legacyErr := s.destination(types.AssistantQuestion{Mode: "mistral", MistralKey: "placeholder"})
	require.NoError(t, legacyErr)
	require.Equal(t, "https://api.mistral.ai/v1/chat/completions", legacy.endpoint)
	for _, code := range []int{200, 307, 401, 429} {
		calls := 0
		s.client.Transport = roundTrip(func(_ *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{
				StatusCode: code, Header: http.Header{"Location": []string{"https://example.com"}},
				Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"placeholder"}}]}`)),
			}, nil
		})
		answer, err := s.reply(t.Context(), types.AssistantQuestion{Question: "Bonjour", Mode: "mistral", Model: "demo", PersonalKey: "placeholder"})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "placeholder")
		require.Empty(t, answer)
		require.Equal(t, 1, calls)
	}
}
