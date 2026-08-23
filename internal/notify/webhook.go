// Package notify delivers terminal-state notifications to a webhook endpoint so
// downstream automation can react to resolution outcomes without polling.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// TerminalEvent is the payload delivered to subscribers after a parse request
// reaches one of the terminal states (RESOLVED, CONFLICTED or REJECTED).
type TerminalEvent struct {
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
	ErrorCode string `json:"error_code,omitempty"`
	Timestamp string `json:"timestamp"`
}

// Webhook delivers TerminalEvent payloads to a fixed URL.
type Webhook struct {
	URL    string
	client *http.Client
}

// New builds a Webhook for url. It returns nil when url is empty so callers can
// treat the notifier as optional.
func New(url string) *Webhook {
	if url == "" {
		return nil
	}
	return &Webhook{
		URL:    url,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

func encodeEvent(ev TerminalEvent) ([]byte, error) {
	body, err := json.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("marshal event: %w", err)
	}
	return body, nil
}

func (w *Webhook) newRequest(ctx context.Context, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func webhookStatusError(resp *http.Response) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return nil
}

// Notify posts ev to the configured endpoint. Delivery failures are returned to
// the caller so it can decide whether to surface or ignore them; notification
// must never block or fail the parse workflow itself.
func (w *Webhook) Notify(ctx context.Context, ev TerminalEvent) error {
	body, err := encodeEvent(ev)
	if err != nil {
		return err
	}
	req, err := w.newRequest(ctx, body)
	if err != nil {
		return err
	}

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook delivery: %w", err)
	}
	defer resp.Body.Close()
	if err := webhookStatusError(resp); err != nil {
		return err
	}
	return nil
}
