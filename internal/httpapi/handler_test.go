package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/notify"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/service"
	"config-version-resolver/internal/store"
	"config-version-resolver/internal/store/sqlite"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	conn := db.Conn()
	svc := service.New(
		store.NewRequestStore(conn),
		store.NewResultStore(conn),
		store.NewConflictStore(conn),
		store.NewAuditStore(conn),
		resolver.New(),
		approval.NewStore(conn),
		nil,
	)
	return NewRouter(NewHandler(svc))
}

func newWebhookTestServer(t *testing.T) http.Handler {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	conn := db.Conn()
	svc := service.New(
		store.NewRequestStore(conn),
		store.NewResultStore(conn),
		store.NewConflictStore(conn),
		store.NewAuditStore(conn),
		resolver.New(),
		approval.NewStore(conn),
		notify.New("https://webhook.test/terminal"),
	)
	return NewRouter(NewHandler(svc))
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func serveWithoutPanic(h http.Handler, method, path, body string) (w *httptest.ResponseRecorder, panicValue any) {
	w = httptest.NewRecorder()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	defer func() { panicValue = recover() }()
	h.ServeHTTP(w, r)
	return w, nil
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func submitAndWait(t *testing.T, h http.Handler, body string) (string, int) {
	t.Helper()
	w := do(t, h, http.MethodPost, "/api/v1/parses", body)
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	id, _ := resp["id"].(string)
	return id, w.Code
}

func TestHealthz(t *testing.T) {
	h := newTestServer(t)
	w := do(t, h, http.MethodGet, "/healthz", "")
	if w.Code != http.StatusOK {
		t.Fatalf("healthz code=%d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz body=%s", w.Body.String())
	}
}

func TestSubmitInvalidJSON400(t *testing.T) {
	h := newTestServer(t)
	w := do(t, h, http.MethodPost, "/api/v1/parses", "{not json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestSubmitValidThenResult(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, code := submitAndWait(t, h, valid)
	if code != http.StatusCreated {
		t.Fatalf("submit code=%d", code)
	}

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id, "")
	if w.Code != http.StatusOK {
		t.Fatalf("get code=%d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "RESOLVED") {
		t.Fatalf("expected RESOLVED: %s", w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/result", "")
	if w.Code != http.StatusOK {
		t.Fatalf("result code=%d", w.Code)
	}
}

func TestSubmitResolvedWebhookPreservesResponseAndResult(t *testing.T) {
	var event notify.TerminalEvent
	var method, target string
	var requestBody string
	previousTransport := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		method = r.Method
		target = r.URL.String()
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		requestBody = string(data)
		_ = json.Unmarshal(data, &event)
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = previousTransport })

	h := newWebhookTestServer(t)
	body := `{"packages":[{"name":"demo","version":"1.0.0"}]}`
	w, panicValue := serveWithoutPanic(h, http.MethodPost, "/api/v1/parses", body)
	if panicValue != nil {
		t.Fatalf("submit panicked: %v", panicValue)
	}
	if w.Code != http.StatusCreated {
		t.Fatalf("submit code=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode submit response: %v", err)
	}
	if created.ID == "" || created.Status != "RESOLVED" {
		t.Fatalf("unexpected submit response: %s", w.Body.String())
	}

	status := do(t, h, http.MethodGet, "/api/v1/parses/"+created.ID, "")
	if status.Code != http.StatusOK {
		t.Fatalf("status code=%d body=%s", status.Code, status.Body.String())
	}
	var statusBody struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(status.Body.Bytes(), &statusBody); err != nil {
		t.Fatalf("decode status response: %v", err)
	}
	if statusBody.ID != created.ID || statusBody.Status != "RESOLVED" {
		t.Fatalf("unexpected status response: %s", status.Body.String())
	}

	result := do(t, h, http.MethodGet, "/api/v1/parses/"+created.ID+"/result", "")
	if result.Code != http.StatusOK {
		t.Fatalf("result code=%d body=%s", result.Code, result.Body.String())
	}
	var results []struct {
		PackageName   string `json:"package_name"`
		LockedVersion string `json:"locked_version"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &results); err != nil {
		t.Fatalf("decode result response: %v", err)
	}
	if len(results) != 1 || results[0].PackageName != "demo" || results[0].LockedVersion != "1.0.0" {
		t.Fatalf("unexpected result response: %s", result.Body.String())
	}

	if method != http.MethodPost || target != "https://webhook.test/terminal" || requestBody == "" {
		t.Fatalf("webhook was not delivered: method=%q target=%q body=%q", method, target, requestBody)
	}
	if event.RequestID != created.ID || event.Status != "RESOLVED" || event.ErrorCode != "" || event.Timestamp == "" {
		t.Fatalf("unexpected webhook event: %+v", event)
	}
}

func TestNotFound404(t *testing.T) {
	h := newTestServer(t)
	w := do(t, h, http.MethodGet, "/api/v1/parses/does-not-exist", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("code=%d", w.Code)
	}
}

func TestConflictThenConflicts409OnResult(t *testing.T) {
	h := newTestServer(t)
	conflict := `{"packages":[{"name":"a","version":"1.0.0","dependencies":[{"name":"c","constraint":">=1.0.0,<2.0.0"}]},{"name":"b","version":"1.0.0","dependencies":[{"name":"c","constraint":">=3.0.0"}]},{"name":"c","version":"1.5.0"}]}`
	id, _ := submitAndWait(t, h, conflict)

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/result", "")
	if w.Code != http.StatusConflict {
		t.Fatalf("result code=%d want 409", w.Code)
	}

	w = do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/conflicts", "")
	if w.Code != http.StatusOK {
		t.Fatalf("conflicts code=%d", w.Code)
	}
}

func TestLockfileExportAndImport(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, _ := submitAndWait(t, h, valid)

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/lockfile", "")
	if w.Code != http.StatusOK {
		t.Fatalf("export code=%d", w.Code)
	}
	exported := w.Body.String()

	w = do(t, h, http.MethodPost, "/api/v1/parses/"+id+"/lockfile", exported)
	if w.Code != http.StatusOK {
		t.Fatalf("import code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"valid":true`) {
		t.Fatalf("expected valid=true: %s", w.Body.String())
	}
}

func TestGraphEndpoint(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, _ := submitAndWait(t, h, valid)

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/graph", "")
	if w.Code != http.StatusOK {
		t.Fatalf("graph code=%d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"edges"`) {
		t.Fatalf("expected edges: %s", w.Body.String())
	}
}

func TestDiffEndpoint(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id1, _ := submitAndWait(t, h, valid)
	valid2 := `{"packages":[{"name":"app","version":"1.1.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id2, _ := submitAndWait(t, h, valid2)

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id1+"/diff/"+id2, "")
	if w.Code != http.StatusOK {
		t.Fatalf("diff code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"CHANGED"`) {
		t.Fatalf("expected CHANGED: %s", w.Body.String())
	}
}

func TestApprovalEndpoints(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, _ := submitAndWait(t, h, valid)

	w := do(t, h, http.MethodPost, "/api/v1/parses/"+id+"/approval", `{"requester":"who"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create approval code=%d body=%s", w.Code, w.Body.String())
	}
	var approvalResp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &approvalResp)
	aid, _ := approvalResp["id"].(string)
	if aid == "" {
		t.Fatal("expected approval id")
	}

	w = do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/approval", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get approval code=%d", w.Code)
	}

	w = do(t, h, http.MethodPost, "/api/v1/approvals/"+aid+"/approve", `{"reviewer":"rv"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("approve code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"APPROVED"`) {
		t.Fatalf("expected APPROVED: %s", w.Body.String())
	}
}
