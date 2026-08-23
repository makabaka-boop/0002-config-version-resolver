package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/model"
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

func newTestServerAndService(t *testing.T) (http.Handler, *service.Service) {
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
	return NewRouter(NewHandler(svc)), svc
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

func TestCanceledResultLookupDoesNotReturnResults(t *testing.T) {
	h, svc := newTestServerAndService(t)
	valid := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	id, code := submitAndWait(t, h, valid)
	if code != http.StatusCreated || id == "" {
		t.Fatalf("submit code=%d id=%q", code, id)
	}

	before, err := svc.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("status before lookup: %v", err)
	}
	if before.Status != model.StatusResolved {
		t.Fatalf("status before lookup=%s want RESOLVED", before.Status)
	}

	baseline := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/result", "")
	if baseline.Code != http.StatusOK {
		t.Fatalf("baseline result code=%d body=%s", baseline.Code, baseline.Body.String())
	}
	if !strings.Contains(baseline.Body.String(), `"packageName":"app"`) || !strings.Contains(baseline.Body.String(), `"lockedVersion":"1.0.0"`) {
		t.Fatalf("baseline result missing package/version: %s", baseline.Body.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(http.MethodGet, "/api/v1/parses/"+id+"/result", nil).WithContext(ctx)
	cancel()
	canceled := httptest.NewRecorder()
	h.ServeHTTP(canceled, request)
	if canceled.Code == http.StatusOK {
		t.Fatalf("canceled lookup unexpectedly succeeded: %s", canceled.Body.String())
	}
	canceledBody := strings.ToLower(canceled.Body.String())
	if !strings.Contains(canceledBody, "cancel") && !strings.Contains(canceledBody, "context") {
		t.Fatalf("canceled lookup did not report cancellation: %s", canceled.Body.String())
	}
	if strings.Contains(canceled.Body.String(), `"packageName"`) || strings.Contains(canceled.Body.String(), `"lockedVersion"`) {
		t.Fatalf("canceled lookup returned result body: %s", canceled.Body.String())
	}

	canceledResults, err := svc.GetResult(ctx, id)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("service cancellation error=%v want context.Canceled", err)
	}
	if canceledResults != nil {
		t.Fatalf("service returned results for canceled lookup: %+v", canceledResults)
	}

	after, err := svc.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("status after lookup: %v", err)
	}
	if after.Status != model.StatusResolved {
		t.Fatalf("status after lookup=%s want RESOLVED", after.Status)
	}

	again := do(t, h, http.MethodGet, "/api/v1/parses/"+id+"/result", "")
	if again.Code != http.StatusOK {
		t.Fatalf("subsequent result code=%d body=%s", again.Code, again.Body.String())
	}
	if again.Body.String() != baseline.Body.String() {
		t.Fatalf("subsequent result changed: baseline=%s again=%s", baseline.Body.String(), again.Body.String())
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
