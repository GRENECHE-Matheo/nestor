package assistant

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"getarcane.dev/types/v3"
)

type (
	provider struct{ endpoint, model, key, host, mode string }
	service  struct {
		client    *http.Client
		providers map[string]provider
		busy      chan struct{}
	}
	message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	completion struct {
		Model       string    `json:"model"`
		Messages    []message `json:"messages"`
		MaxTokens   int       `json:"max_tokens"`
		Temperature float64   `json:"temperature"`
	}
	result struct {
		Content []block `json:"content"`
		Output  []struct {
			Type    string  `json:"type"`
			Content []block `json:"content"`
		} `json:"output"`
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
)

const persona = "Tu es Nestor, la loutre qui aide à gérer les serveurs dans l’application Nestor. " +
	"Tu réponds dans la langue du message, en une ou deux phrases naturelles. En français, vouvoie la personne. " +
	"Sois complice, curieux, un peu taquin. Garde les blagues pour les moments légers. En cas de panne, sois calme et précis. " +
	"Change de sujet et de chute à chaque blague. Tu ne connais ni l’état des serveurs ni les réglages. " +
	"Ne prétends jamais avoir vérifié ou modifié quoi que ce soit. Aucun code, commande ou lien. /no_think"

// Only the operator can configure destinations. Personal keys never use these endpoints.
func configuredProvider(mode string) provider {
	prefix := "NESTOR_CHAT_" + strings.ToUpper(mode) + "_"
	endpoint := strings.TrimSpace(os.Getenv(prefix + "URL"))
	model := strings.TrimSpace(os.Getenv(prefix + "MODEL"))
	key := strings.TrimSpace(os.Getenv(prefix + "KEY"))
	u, err := url.Parse(endpoint)
	if err != nil || model == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return provider{}
	}
	if mode == "local" {
		if u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") {
			return provider{}
		}
	} else if u.Scheme != "https" || key == "" {
		return provider{}
	}
	return provider{endpoint: endpoint, host: u.Host, model: model, key: key}
}

func newService() *service {
	return &service{
		providers: map[string]provider{"local": configuredProvider("local"), "api": configuredProvider("api")},
		busy:      make(chan struct{}, 1),
		client:    &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
	}
}

func (s *service) options() types.AssistantOptions {
	return types.AssistantOptions{Personal: true, Mistral: true, Local: s.providers["local"].endpoint != "", Provider: s.providers["api"].host}
}

func (s *service) reply(ctx context.Context, input types.AssistantQuestion) (string, error) {
	target, err := s.destination(input)
	if err != nil {
		return "", err
	}
	if target.endpoint == "" || strings.TrimSpace(input.Question) == "" || len(input.Previous) > 10 {
		return "", errors.New("chat unavailable")
	}
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	default:
		return "", errors.New("chat busy")
	}
	messages := []message{{Role: "system", Content: persona}}
	for _, turn := range input.Previous {
		messages = append(messages, message{Role: "user", Content: turn.Question}, message{Role: "assistant", Content: turn.Reply})
	}
	messages = append(messages, message{Role: "user", Content: input.Question})
	body, err := json.Marshal(target.payload(messages))
	if err != nil {
		return "", fmt.Errorf("encode question: %w", err)
	}
	return s.send(ctx, target, body)
}

func (s *service) send(ctx context.Context, target provider, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", errors.New("invalid provider")
	}
	req.Header.Set("Content-Type", "application/json")
	data, err := s.fetch(req, target, 65536)
	if err != nil {
		return "", err
	}
	var output result
	if json.Unmarshal(data, &output) != nil {
		return "", errors.New("invalid chat response")
	}
	reply := strings.TrimSpace(output.text())
	if reply == "" || (target.key != "" && strings.Contains(reply, target.key)) || utf8.RuneCountInString(reply) > 600 || strings.Contains(reply, "<think>") {
		return "", errors.New("invalid chat reply")
	}
	return reply, nil
}

func (s *service) fetch(req *http.Request, target provider, limit int64) ([]byte, error) {
	target.authorize(req)
	response, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New("chat service unreachable")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("chat service unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("invalid provider response")
	}
	return data, nil
}
