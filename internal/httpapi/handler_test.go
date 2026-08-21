package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/config"
	"config-version-resolver/internal/model"
	"config-version-resolver/internal/notify"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/service"
	"config-version-resolver/internal/store"
	"config-version-resolver/internal/store/sqlite"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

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

func TestWebhook503DoesNotTurnCommittedResolutionIntoSubmitFailure(t *testing.T) {
	ctx := context.Background()
	validBody := `{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}`
	packages := []model.Package{
		{Name: "app", Version: "1.0.0", Dependencies: []model.Dependency{{Name: "lib", Constraint: ">=1.2.0,<2.0.0"}}},
		{Name: "lib", Version: "1.5.0"},
	}

	const webhookURL = "http://webhook.invalid/terminal"
	var deliveries atomic.Int32
	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		deliveries.Add(1)
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Status:     "503 Service Unavailable",
			Header:     make(http.Header),
			Body:       http.NoBody,
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	t.Setenv("WEBHOOK_URL", webhookURL)
	cfg := config.Load()
	notifier := notify.New(cfg.WebhookURL)
	if notifier == nil || notifier.URL != webhookURL {
		t.Fatalf("WEBHOOK_URL loaded notifier=%+v want URL %q", notifier, webhookURL)
	}

	deliveryErr := notifier.Notify(ctx, notify.TerminalEvent{RequestID: "probe", Status: string(model.StatusResolved)})
	var typedDeliveryErr *notify.DeliveryError
	if !errors.As(deliveryErr, &typedDeliveryErr) {
		t.Fatalf("Notify error type=%T want *notify.DeliveryError: %v", deliveryErr, deliveryErr)
	}
	if typedDeliveryErr.URL != webhookURL {
		t.Errorf("DeliveryError.URL=%q want %q", typedDeliveryErr.URL, webhookURL)
	}
	if typedDeliveryErr.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("DeliveryError.StatusCode=%d want %d", typedDeliveryErr.StatusCode, http.StatusServiceUnavailable)
	}
	if typedDeliveryErr.Cause == nil || !strings.Contains(typedDeliveryErr.Cause.Error(), "status 503") {
		t.Errorf("DeliveryError.Cause=%v want status 503 cause", typedDeliveryErr.Cause)
	}
	if msg := typedDeliveryErr.Error(); !strings.Contains(msg, webhookURL) || !strings.Contains(msg, "status 503") {
		t.Errorf("DeliveryError.Error()=%q want URL and status 503", msg)
	}
	t.Logf("Webhook.Notify returned DeliveryError: url=%s status=%d cause=%v", typedDeliveryErr.URL, typedDeliveryErr.StatusCode, typedDeliveryErr.Cause)

	serviceDB, err := sqlite.Open(filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatalf("open service db: %v", err)
	}
	defer serviceDB.Close()
	serviceConn := serviceDB.Conn()
	svc := service.New(
		store.NewRequestStore(serviceConn),
		store.NewResultStore(serviceConn),
		store.NewConflictStore(serviceConn),
		store.NewAuditStore(serviceConn),
		resolver.New(),
		approval.NewStore(serviceConn),
		notifier,
	)

	id, status, submitErr := svc.Submit(ctx, packages)
	if submitErr != nil {
		var propagated *notify.DeliveryError
		if !errors.As(submitErr, &propagated) {
			t.Errorf("Service.Submit error type=%T want notification delivery to be non-fatal: %v", submitErr, submitErr)
		} else {
			t.Logf("Service.notifyTerminal -> Service.finalize -> Service.Submit propagated DeliveryError: url=%s status=%d cause=%v err=%v", propagated.URL, propagated.StatusCode, propagated.Cause, submitErr)
			if propagated.URL != webhookURL || propagated.StatusCode != http.StatusServiceUnavailable || propagated.Cause == nil {
				t.Errorf("propagated DeliveryError=%+v want URL=%q status=503 and cause", propagated, webhookURL)
			}
		}
		t.Errorf("Service.Submit returned err=%v after committing a resolved request; want nil", submitErr)
	}
	if submitErr == nil && (id == "" || status != model.StatusResolved) {
		t.Errorf("Service.Submit id=%q status=%q want non-empty id and RESOLVED", id, status)
	}

	items, total, err := svc.List(ctx, string(model.StatusResolved), 1, 10)
	if err != nil {
		t.Fatalf("list persisted requests: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("persisted RESOLVED requests total=%d len=%d want 1", total, len(items))
	}
	persistedID := items[0].ID
	if items[0].Status != model.StatusResolved || items[0].ResolvedAt == nil {
		t.Errorf("persisted request status=%q resolved_at=%v want RESOLVED with timestamp", items[0].Status, items[0].ResolvedAt)
	}
	if id != "" && id != persistedID {
		t.Errorf("Submit id=%q persisted id=%q", id, persistedID)
	}

	results, err := svc.GetResult(ctx, persistedID)
	if err != nil {
		t.Fatalf("GetResult(%s): %v", persistedID, err)
	}
	if len(results) != 2 || results[0].PackageName != "app" || results[0].LockedVersion != "1.0.0" || results[1].PackageName != "lib" || results[1].LockedVersion != "1.5.0" {
		t.Errorf("persisted resolution results=%+v want app@1.0.0 and lib@1.5.0", results)
	}

	audit, err := svc.GetAudit(ctx, persistedID)
	if err != nil {
		t.Fatalf("GetAudit(%s): %v", persistedID, err)
	}
	foundResolvedTransition := false
	for _, entry := range audit {
		if entry.Action == "STATUS_CHANGE" && entry.BeforeJSON == string(model.StatusResolving) && entry.AfterJSON == string(model.StatusResolved) {
			foundResolvedTransition = true
		}
	}
	if !foundResolvedTransition {
		t.Errorf("request audit=%+v want RESOLVING to RESOLVED status change", audit)
	}
	var resultAuditCount int
	if err := serviceConn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM audit_logs WHERE entity_type = 'resolve_result' AND entity_id = ? AND action = 'COMMIT_RESULTS'`,
		persistedID,
	).Scan(&resultAuditCount); err != nil {
		t.Fatalf("query result audit: %v", err)
	}
	if resultAuditCount != 1 {
		t.Errorf("COMMIT_RESULTS audit count=%d want 1", resultAuditCount)
	}

	deliveriesBeforeRetry := deliveries.Load()
	retryID, retryStatus, retryErr := svc.Submit(ctx, packages)
	if retryErr != nil || retryID != persistedID || retryStatus != model.StatusResolved {
		t.Errorf("Service.Submit retry id=%q status=%q err=%v want id=%q status=RESOLVED nil error", retryID, retryStatus, retryErr, persistedID)
	}
	if got := deliveries.Load(); got != deliveriesBeforeRetry {
		t.Errorf("webhook deliveries after service retry=%d want %d; retry should use persisted request", got, deliveriesBeforeRetry)
	}

	httpDB, err := sqlite.Open(filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatalf("open http db: %v", err)
	}
	defer httpDB.Close()
	httpConn := httpDB.Conn()
	httpService := service.New(
		store.NewRequestStore(httpConn),
		store.NewResultStore(httpConn),
		store.NewConflictStore(httpConn),
		store.NewAuditStore(httpConn),
		resolver.New(),
		approval.NewStore(httpConn),
		notifier,
	)
	h := NewRouter(NewHandler(httpService))

	first := do(t, h, http.MethodPost, "/api/v1/parses", validBody)
	var firstResponse ParseStatusResponse
	_ = json.Unmarshal(first.Body.Bytes(), &firstResponse)
	if first.Code != http.StatusCreated {
		t.Errorf("first POST /api/v1/parses code=%d body=%s want 201", first.Code, first.Body.String())
	}
	if first.Code == http.StatusCreated && (firstResponse.ID == "" || firstResponse.Status != string(model.StatusResolved)) {
		t.Errorf("first submit response=%+v want id and RESOLVED", firstResponse)
	}

	listResponse := do(t, h, http.MethodGet, "/api/v1/parses?status=RESOLVED", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list code=%d body=%s", listResponse.Code, listResponse.Body.String())
	}
	var parsedList ParseListResponse
	if err := json.Unmarshal(listResponse.Body.Bytes(), &parsedList); err != nil {
		t.Fatalf("decode list: %v body=%s", err, listResponse.Body.String())
	}
	if parsedList.Total != 1 || len(parsedList.Items) != 1 {
		t.Fatalf("HTTP persisted RESOLVED list=%+v want one item", parsedList)
	}
	httpID := parsedList.Items[0].ID
	if parsedList.Items[0].Status != string(model.StatusResolved) || parsedList.Items[0].ResolvedAt == nil {
		t.Errorf("HTTP persisted request=%+v want RESOLVED with timestamp", parsedList.Items[0])
	}
	if firstResponse.ID != "" && firstResponse.ID != httpID {
		t.Errorf("first response id=%q persisted id=%q", firstResponse.ID, httpID)
	}

	getResponse := do(t, h, http.MethodGet, "/api/v1/parses/"+httpID, "")
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"status":"RESOLVED"`) {
		t.Errorf("GET by id code=%d body=%s want 200 RESOLVED", getResponse.Code, getResponse.Body.String())
	}
	resultResponse := do(t, h, http.MethodGet, "/api/v1/parses/"+httpID+"/result", "")
	var httpResults []ResolutionResultResponse
	if err := json.Unmarshal(resultResponse.Body.Bytes(), &httpResults); err != nil {
		t.Errorf("decode result response: %v body=%s", err, resultResponse.Body.String())
	}
	if resultResponse.Code != http.StatusOK || len(httpResults) != 2 {
		t.Errorf("GET result code=%d results=%+v want 200 with two results", resultResponse.Code, httpResults)
	}
	auditResponse := do(t, h, http.MethodGet, "/api/v1/parses/"+httpID+"/audit", "")
	var httpAudit []model.AuditLog
	if err := json.Unmarshal(auditResponse.Body.Bytes(), &httpAudit); err != nil {
		t.Errorf("decode audit response: %v body=%s", err, auditResponse.Body.String())
	}
	if auditResponse.Code != http.StatusOK || len(httpAudit) < 3 {
		t.Errorf("GET audit code=%d entries=%+v want 200 with committed request audit", auditResponse.Code, httpAudit)
	}

	deliveriesBeforeHTTPRetry := deliveries.Load()
	retry := do(t, h, http.MethodPost, "/api/v1/parses", validBody)
	var retryResponse ParseStatusResponse
	if err := json.Unmarshal(retry.Body.Bytes(), &retryResponse); err != nil {
		t.Errorf("decode retry response: %v body=%s", err, retry.Body.String())
	}
	if retry.Code != http.StatusCreated || retryResponse.ID != httpID || retryResponse.Status != string(model.StatusResolved) {
		t.Errorf("retry response code=%d body=%s want 201 with existing id=%q and RESOLVED", retry.Code, retry.Body.String(), httpID)
	}
	if got := deliveries.Load(); got != deliveriesBeforeHTTPRetry {
		t.Errorf("webhook deliveries after HTTP retry=%d want %d; retry should use persisted request", got, deliveriesBeforeHTTPRetry)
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
