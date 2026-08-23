package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewEmptyReturnsNil(t *testing.T) {
	if New("") != nil {
		t.Fatal("expected nil for empty url")
	}
}

func TestNotifyDeliversPayload(t *testing.T) {
	var got TerminalEvent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	w := New(srv.URL)
	ev := TerminalEvent{RequestID: "r1", Status: "RESOLVED", Timestamp: "t"}
	if err := w.Notify(context.Background(), ev); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if got.RequestID != "r1" || got.Status != "RESOLVED" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestNotifyNon2xxIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	w := New(srv.URL)
	if err := w.Notify(context.Background(), TerminalEvent{RequestID: "r1"}); err == nil {
		t.Fatal("expected error for non-2xx response")
	}
}
