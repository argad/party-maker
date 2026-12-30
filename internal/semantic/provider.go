package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Checker используется всеми комнатами одного сервера.
type Checker struct {
	provider, model, key string
	client               *http.Client
}

// New возвращает nil, если проверка моделью отключена.
func New(provider, model, key, proxy string) (*Checker, error) {
	c := &Checker{provider: provider, model: strings.TrimSpace(model), client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	switch provider {
	case "ollama":
		if c.model == "" {
			return nil, nil
		}
	case "openrouter":
		if c.model == "" {
			return nil, fmt.Errorf("openrouter requires -ai-model or PM_AI_MODEL")
		}
		c.key = strings.TrimSpace(key)
		if c.key == "" {
			return nil, fmt.Errorf("openrouter requires OPENROUTER_API_KEY")
		}
		if proxy = strings.TrimSpace(proxy); proxy != "" {
			u, err := url.Parse(proxy)
			if err != nil || u.Hostname() == "" || u.Port() == "" ||
				(u.Scheme != "http" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
				return nil, fmt.Errorf("PM_OPENROUTER_PROXY must be an HTTP or SOCKS5 proxy URL with a port")
			}
			// Прокси принадлежит только этому клиенту. При сбое прямого повтора нет.
			transport := http.DefaultTransport.(*http.Transport).Clone()
			transport.Proxy = func(req *http.Request) (*url.URL, error) {
				if req.URL.Scheme == "https" && req.URL.Host == "openrouter.ai" {
					return u, nil
				}
				return nil, nil
			}
			c.client.Transport = transport
		}
	default:
		return nil, fmt.Errorf("unknown AI provider %q (expected ollama or openrouter)", provider)
	}
	return c, nil
}

func (c *Checker) request(ctx context.Context, instruction, input string, schema map[string]any) (*http.Request, []byte, error) {
	payload := map[string]any{
		"model": c.model, "stream": false,
		"messages": []map[string]string{
			{"role": "system", "content": instruction},
			{"role": "user", "content": input},
		},
	}
	url := "http://127.0.0.1:11434/api/chat"
	if c.provider == "openrouter" {
		url = "https://openrouter.ai/api/v1/chat/completions"
		payload["temperature"] = 0.2
		payload["max_tokens"] = 1536
		payload["provider"] = map[string]bool{"require_parameters": true}
		payload["response_format"] = map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "quiz_verdict", "strict": true, "schema": schema},
		}
	} else {
		payload["think"] = false
		payload["format"] = schema
		payload["options"] = map[string]any{"temperature": 0.2, "seed": 42, "num_predict": 1536, "num_ctx": 4096}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.provider == "openrouter" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	return req, body, nil
}

func (c *Checker) content(output []byte) (string, error) {
	type message struct{ Content string }
	if c.provider == "openrouter" {
		var reply struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      message
			}
		}
		if err := json.Unmarshal(output, &reply); err != nil {
			return "", err
		}
		if len(reply.Choices) == 0 || reply.Choices[0].FinishReason != "stop" {
			return "", fmt.Errorf("openrouter: incomplete response")
		}
		return reply.Choices[0].Message.Content, nil
	}
	var reply struct {
		Done    bool
		Message message
	}
	if err := json.Unmarshal(output, &reply); err != nil {
		return "", err
	}
	if !reply.Done {
		return "", fmt.Errorf("ollama: incomplete response")
	}
	return reply.Message.Content, nil
}
