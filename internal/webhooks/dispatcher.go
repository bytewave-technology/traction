package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// Dispatcher sends asynchronous HMAC-signed webhooks (JSON, Slack, Discord) for flags, experiments, errors, and surveys.
type Dispatcher struct {
	obs    store.ObservabilityStore
	client *http.Client
}

func NewDispatcher(obs store.ObservabilityStore) *Dispatcher {
	return &Dispatcher{
		obs:    obs,
		client: &http.Client{Timeout: 8 * time.Second},
	}
}

func (d *Dispatcher) Emit(projectID, eventType, title string, payload map[string]any) {
	if d.obs == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		hooks, err := d.obs.ListWebhooks(ctx, projectID)
		if err != nil {
			return
		}
		for _, h := range hooks {
			if !h.Enabled || !matchesEvent(h.Events, eventType) {
				continue
			}
			d.Deliver(ctx, h, eventType, title, payload)
		}
	}()
}

func (d *Dispatcher) Deliver(ctx context.Context, h store.Webhook, eventType, title string, payload map[string]any) (int, error) {
	var body []byte
	var err error
	switch strings.ToLower(h.Format) {
	case "slack":
		msg := map[string]any{
			"text": fmt.Sprintf("*[Traction — %s]* %s", eventType, title),
		}
		body, err = json.Marshal(msg)
	case "discord":
		msg := map[string]any{
			"content": fmt.Sprintf("**[Traction — %s]** %s", eventType, title),
		}
		body, err = json.Marshal(msg)
	default:
		msg := map[string]any{
			"event":     eventType,
			"title":     title,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"data":      payload,
		}
		body, err = json.Marshal(msg)
	}
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		_ = d.obs.RecordWebhookDelivery(ctx, h.ID, 0, err.Error(), time.Now().UTC())
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Traction-Event", eventType)
	if h.Secret != "" {
		mac := hmac.New(sha256.New, []byte(h.Secret))
		_, _ = mac.Write(body)
		req.Header.Set("X-Traction-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}

	resp, err := d.client.Do(req)
	now := time.Now().UTC()
	if err != nil {
		slog.Warn("webhook delivery failed", "hook", h.ID, "err", err)
		_ = d.obs.RecordWebhookDelivery(ctx, h.ID, 0, err.Error(), now)
		return 0, err
	}
	defer resp.Body.Close()
	lastErr := ""
	if resp.StatusCode >= 400 {
		lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	_ = d.obs.RecordWebhookDelivery(ctx, h.ID, resp.StatusCode, lastErr, now)
	return resp.StatusCode, nil
}

func matchesEvent(subs []string, eventType string) bool {
	if len(subs) == 0 {
		return true
	}
	for _, s := range subs {
		s = strings.TrimSpace(s)
		if s == "*" || s == eventType {
			return true
		}
		if strings.HasSuffix(s, ".*") && strings.HasPrefix(eventType, strings.TrimSuffix(s, "*")) {
			return true
		}
	}
	return false
}
