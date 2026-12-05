package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// Chat sends one system and user message to the configured local model and
// returns its reply, constrained to the JSON schema. It accepts only the
// loopback Ollama origin that the narrator accepts, never a cloud model.
func Chat(ctx context.Context, cfg Config, system, user string, schema map[string]any, numPredict int) (string, error) {
	cfg = cfg.effective()
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	endpoint, err := loopbackChatURL(cfg.URL)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(map[string]any{
		"model": cfg.Model, "stream": false, "format": schema, "options": options(numPredict), "think": false,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("local model answered HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil {
		return "", err
	}
	if len(data) > 1<<20 {
		return "", fmt.Errorf("local model reply exceeds 1 MiB")
	}
	var envelope struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || !envelope.Done {
		return "", fmt.Errorf("local model reply is incomplete")
	}
	return envelope.Message.Content, nil
}
