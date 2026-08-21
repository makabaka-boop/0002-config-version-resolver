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

// DeliveryError describes a failed attempt to deliver a terminal event.
// StatusCode is zero when no HTTP response was received.
type DeliveryError struct {
	URL        string
	StatusCode int
	Cause      error
}

func (e *DeliveryError) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("webhook %s returned status %d: %v", e.URL, e.StatusCode, e.Cause)
	}
	return fmt.Sprintf("webhook %s delivery failed: %v", e.URL, e.Cause)
}

func (e *DeliveryError) Unwrap() error { return e.Cause }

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

// Notify posts ev to the configured endpoint. Every failure carries the target
// URL and response status so callers can classify notification outcomes.
func (w *Webhook) Notify(ctx context.Context, ev TerminalEvent) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return &DeliveryError{URL: w.URL, Cause: fmt.Errorf("marshal event: %w", err)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return &DeliveryError{URL: w.URL, Cause: fmt.Errorf("build webhook request: %w", err)}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := w.client.Do(req)
	if err != nil {
		return &DeliveryError{URL: w.URL, Cause: fmt.Errorf("webhook delivery: %w", err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &DeliveryError{
			URL:        w.URL,
			StatusCode: resp.StatusCode,
			Cause:      fmt.Errorf("webhook returned status %d", resp.StatusCode),
		}
	}
	return nil
}
