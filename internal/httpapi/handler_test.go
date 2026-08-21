package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"config-version-resolver/internal/approval"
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

func TestLockfileImportWithUnexpiredDeadlineReturnsValid(t *testing.T) {
	h := newTestServer(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, code := submitAndWait(t, h, valid)
	if code != http.StatusCreated {
		t.Fatalf("submit code=%d", code)
	}

	export := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/lockfile", "")
	if export.Code != http.StatusOK {
		t.Fatalf("export code=%d body=%s", export.Code, export.Body.String())
	}

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Minute))
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/parses/"+id+"/lockfile", strings.NewReader(export.Body.String())).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code == http.StatusNotFound {
		var errBody ErrorBody
		if err := json.Unmarshal(w.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode NOT_FOUND response: %v; body=%s", err, w.Body.String())
		}
		if errBody.Code != "NOT_FOUND" {
			t.Fatalf("status=%d want code NOT_FOUND, body=%s", w.Code, w.Body.String())
		}
	}
	if w.Code != http.StatusOK {
		t.Fatalf("import with unexpired deadline code=%d body=%s", w.Code, w.Body.String())
	}

	var result struct {
		Valid bool `json:"valid"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import response: %v; body=%s", err, w.Body.String())
	}
	if !result.Valid {
		t.Fatalf("import response valid=%t, body=%s", result.Valid, w.Body.String())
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
