package assistant

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"getarcane.dev/types/v3"
)

type (
	personalDestination struct {
		Base string `json:"base"`
		Path string `json:"path"`
	}
	block struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	modelEntry struct {
		Capabilities struct {
			Chat *bool `json:"completion_chat"`
		} `json:"capabilities"`
		ID         string `json:"id"`
		CreatedAt  string `json:"created_at"`
		Created    int64  `json:"created"`
		Deprecated bool   `json:"deprecated"`
	}
)

var (
	// The desktop app uses this same list. Model IDs never change the request URL.
	//go:embed providers.json
	providerList []byte
	modelID      = regexp.MustCompile(`^[a-zA-Z0-9._:/-]{1,128}$`)
	otherModels  = regexp.MustCompile(`(?i)embed|image|audio|tts|moderation|whisper|realtime|transcrib|video|sora|dall-e|rerank|ocr|veo-`)
)

func personalProvider(mode, key, model string, list bool) (provider, error) {
	var catalog map[string]personalDestination
	if json.Unmarshal(providerList, &catalog) != nil {
		return provider{}, errors.New("invalid catalog")
	}
	entry, ok := catalog[mode]
	key = strings.TrimSpace(key)
	if !ok || key == "" || len(key) > 512 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return provider{}, errors.New("invalid personal provider")
	}
	if !list && !modelID.MatchString(model) {
		return provider{}, errors.New("invalid model")
	}
	if list {
		entry.Path = "/models"
	}
	return provider{endpoint: entry.Base + entry.Path, key: key, model: model, mode: mode}, nil
}

func (s *service) destination(in types.AssistantQuestion) (provider, error) {
	if in.Mode == "local" || in.Mode == "api" {
		if in.MistralKey != "" || in.PersonalKey != "" || in.Model != "" {
			return provider{}, errors.New("unexpected personal options")
		}
		return s.providers[in.Mode], nil
	}
	if in.MistralKey != "" {
		if in.Mode != "mistral" || in.PersonalKey != "" {
			return provider{}, errors.New("unexpected legacy key")
		}
		in.PersonalKey = in.MistralKey
		if in.Model == "" {
			in.Model = "mistral-small-latest"
		} // Legacy 0.4.12 clients sent no model.
	}
	return personalProvider(in.Mode, in.PersonalKey, in.Model, false)
}

func (p provider) authorize(req *http.Request) {
	if p.mode == "anthropic" {
		req.Header.Set("x-api-key", p.key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if p.key != "" {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
}

func (p provider) payload(msg []message) any {
	switch p.mode {
	case "openai":
		return map[string]any{"model": p.model, "store": false, "instructions": persona, "input": msg[1:], "max_output_tokens": 768}
	case "anthropic":
		return map[string]any{"model": p.model, "system": persona, "messages": msg[1:], "max_tokens": 320}
	case "gemini", "mistral":
		return map[string]any{"model": p.model, "messages": msg, "max_tokens": 512}
	default:
		return completion{Model: p.model, Messages: msg, MaxTokens: 105, Temperature: 0.85}
	}
}

func (r result) text() string {
	if len(r.Choices) > 0 {
		return r.Choices[0].Message.Content
	}
	for _, part := range r.Content {
		if part.Type == "text" {
			return part.Text
		}
	}
	for _, item := range r.Output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "output_text" {
				return part.Text
			}
		}
	}
	return ""
}

func (s *service) models(ctx context.Context, in types.AssistantCatalog) ([]string, error) {
	target, err := personalProvider(in.Mode, in.PersonalKey, "", true)
	if err != nil {
		return nil, err
	}
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	default:
		return nil, errors.New("chat busy")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.endpoint, http.NoBody)
	if err != nil {
		return nil, errors.New("invalid provider")
	}
	data, err := s.fetch(req, target, 1<<20)
	if err != nil {
		return nil, err
	}
	var page struct {
		Data []modelEntry `json:"data"`
	}
	if json.Unmarshal(data, &page) != nil {
		return nil, errors.New("invalid model list")
	}
	slices.SortStableFunc(page.Data, func(a, b modelEntry) int {
		return cmp.Or(cmp.Compare(b.Created, a.Created), cmp.Compare(b.CreatedAt, a.CreatedAt))
	})
	ids := make([]string, 0, len(page.Data))
	seen := make(map[string]bool)
	for _, entry := range page.Data {
		id := strings.TrimPrefix(entry.ID, "models/")
		if entry.Capabilities.Chat != nil && !*entry.Capabilities.Chat {
			continue
		}
		if !entry.Deprecated && !seen[id] && modelID.MatchString(id) && !otherModels.MatchString(id) && !strings.Contains(id, target.key) {
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) >= 500 {
			break
		}
	}
	return ids, nil
}
