package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/model"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/store"
	"config-version-resolver/internal/store/sqlite"
)

func newTestService(t *testing.T) (*Service, *sqlite.DB) {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	conn := db.Conn()
	svc := New(
		store.NewRequestStore(conn),
		store.NewResultStore(conn),
		store.NewConflictStore(conn),
		store.NewAuditStore(conn),
		resolver.New(),
		approval.NewStore(conn),
		nil,
	)
	return svc, db
}

func submitValid(t *testing.T, svc *Service) string {
	t.Helper()
	pkgs := []model.Package{
		{Name: "app", Version: "1.0.0", Dependencies: []model.Dependency{{Name: "lib", Constraint: ">=1.2.0,<2.0.0"}}},
		{Name: "lib", Version: "1.5.0"},
	}
	id, status, err := svc.Submit(context.Background(), pkgs)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if status != model.StatusResolved {
		t.Fatalf("status=%s want RESOLVED", status)
	}
	return id
}

func TestSubmitAndQueryResolved(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id := submitValid(t, svc)

	req, err := svc.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if req.Status != model.StatusResolved {
		t.Fatalf("status=%s", req.Status)
	}

	results, err := svc.GetResult(context.Background(), id)
	if err != nil {
		t.Fatalf("GetResult: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results", len(results))
	}
	if results[0].PackageName != "app" || results[1].PackageName != "lib" {
		t.Fatalf("unexpected order: %v", results)
	}

	audit, err := svc.GetAudit(context.Background(), id)
	if err != nil {
		t.Fatalf("GetAudit: %v", err)
	}
	if len(audit) == 0 {
		t.Fatalf("expected audit log entries")
	}
}

func TestSubmitIdempotent(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id1 := submitValid(t, svc)
	id2 := submitValid(t, svc)
	if id1 != id2 {
		t.Fatalf("idempotency failed: %s != %s", id1, id2)
	}
}

func TestSubmitReusedUnsortedManifestIsIdempotent(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	packages := []model.Package{
		{Name: "lib", Version: "1.5.0"},
		{
			Name:    "app",
			Version: "1.0.0",
			Dependencies: []model.Dependency{
				{Name: "zeta", Constraint: ">=1.0.0"},
				{Name: "lib", Constraint: ">=1.0.0"},
			},
		},
		{Name: "zeta", Version: "1.0.0"},
	}
	original := append([]model.Package(nil), packages...)
	original[1].Dependencies = append([]model.Dependency(nil), packages[1].Dependencies...)

	id1, status, err := svc.Submit(context.Background(), packages)
	if err != nil {
		t.Fatalf("first Submit: %v", err)
	}
	if status != model.StatusResolved {
		t.Fatalf("first status=%s want RESOLVED", status)
	}

	currentJSON, err := json.Marshal(packages)
	if err != nil {
		t.Fatalf("marshal reused manifest: %v", err)
	}
	req, err := svc.Get(context.Background(), id1)
	if err != nil {
		t.Fatalf("Get first request: %v", err)
	}
	if req.InputManifest != string(currentJSON) {
		t.Errorf("persisted manifest no longer matches reused input: got %s want %s", req.InputManifest, currentJSON)
	}
	if !reflect.DeepEqual(packages, original) {
		t.Errorf("Submit mutated caller manifest: got %#v want %#v", packages, original)
	}

	id2, status, err := svc.Submit(context.Background(), packages)
	if err != nil {
		t.Fatalf("second Submit: %v", err)
	}
	if status != model.StatusResolved {
		t.Fatalf("second status=%s want RESOLVED", status)
	}
	if id2 != id1 {
		t.Errorf("reused manifest was not idempotent: first id %q, second id %q", id1, id2)
	}
}

func TestSubmitConflicted(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	pkgs := []model.Package{
		{Name: "a", Version: "1.0.0", Dependencies: []model.Dependency{{Name: "c", Constraint: ">=1.0.0,<2.0.0"}}},
		{Name: "b", Version: "1.0.0", Dependencies: []model.Dependency{{Name: "c", Constraint: ">=3.0.0"}}},
		{Name: "c", Version: "1.5.0"},
	}
	id, status, err := svc.Submit(context.Background(), pkgs)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if status != model.StatusConflicted {
		t.Fatalf("status=%s want CONFLICTED", status)
	}
	conflicts, err := svc.GetConflicts(context.Background(), id)
	if err != nil {
		t.Fatalf("GetConflicts: %v", err)
	}
	if len(conflicts) == 0 {
		t.Fatal("expected conflicts")
	}
	if _, err := svc.GetResult(context.Background(), id); err == nil {
		t.Fatal("expected NOT_RESOLVED error")
	}
}

func TestSubmitInvalidVersionRejected(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	pkgs := []model.Package{{Name: "a", Version: "1.0"}}
	id, status, err := svc.Submit(context.Background(), pkgs)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if status != model.StatusRejected {
		t.Fatalf("status=%s want REJECTED", status)
	}
	req, _ := svc.Get(context.Background(), id)
	if req.ErrorCode == "" {
		t.Fatal("expected error code on rejected request")
	}
}

func TestEmptyManifestRejected(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	_, status, err := svc.Submit(context.Background(), nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if status != model.StatusRejected {
		t.Fatalf("status=%s want REJECTED", status)
	}
}

func TestListHistory(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	submitValid(t, svc)
	items, total, err := svc.List(context.Background(), string(model.StatusResolved), 1, 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total < 1 || len(items) < 1 {
		t.Fatalf("expected history items")
	}
}

func TestExportAndValidateLockfile(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id := submitValid(t, svc)
	data, err := svc.ExportLockfile(context.Background(), id)
	if err != nil {
		t.Fatalf("ExportLockfile: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty lockfile")
	}
	matched, err := svc.ValidateLockfile(context.Background(), id, data)
	if err != nil {
		t.Fatalf("ValidateLockfile: %v", err)
	}
	if !matched {
		t.Fatal("expected lockfile to match its own results")
	}
}

func TestGetGraph(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id := submitValid(t, svc)
	g, err := svc.GetGraph(context.Background(), id)
	if err != nil {
		t.Fatalf("GetGraph: %v", err)
	}
	if len(g.Nodes) != 2 || len(g.Edges) != 1 {
		t.Fatalf("unexpected graph: nodes=%d edges=%d", len(g.Nodes), len(g.Edges))
	}
}

func TestDiffTwoResolved(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id1 := submitValid(t, svc)
	pkgs2 := []model.Package{
		{Name: "app", Version: "1.1.0", Dependencies: []model.Dependency{{Name: "lib", Constraint: ">=1.2.0,<2.0.0"}}},
		{Name: "lib", Version: "1.5.0"},
	}
	id2, status, err := svc.Submit(context.Background(), pkgs2)
	if err != nil || status != model.StatusResolved {
		t.Fatalf("submit2: %v %s", err, status)
	}
	changes, err := svc.Diff(context.Background(), id1, id2)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(changes) != 1 || changes[0].PackageName != "app" || changes[0].Kind != "CHANGED" {
		t.Fatalf("unexpected diff: %+v", changes)
	}
}

func TestApprovalWorkflow(t *testing.T) {
	svc, db := newTestService(t)
	defer db.Close()

	id := submitValid(t, svc)
	a, err := svc.CreateApproval(context.Background(), id, "requester")
	if err != nil {
		t.Fatalf("CreateApproval: %v", err)
	}
	if a.Status != approval.StatusPending {
		t.Fatalf("status=%s want PENDING", a.Status)
	}
	got, err := svc.GetApproval(context.Background(), id)
	if err != nil {
		t.Fatalf("GetApproval: %v", err)
	}
	if got.ID != a.ID {
		t.Fatalf("latest approval id mismatch")
	}
	decided, err := svc.DecideApproval(context.Background(), a.ID, true, "reviewer", "")
	if err != nil {
		t.Fatalf("DecideApproval: %v", err)
	}
	if decided.Status != approval.StatusApproved {
		t.Fatalf("status=%s want APPROVED", decided.Status)
	}
	if _, err := svc.DecideApproval(context.Background(), a.ID, false, "reviewer", ""); err == nil {
		t.Fatal("expected invalid transition on already-decided approval")
	}

	items, total, err := svc.ListApprovals(context.Background(), approval.StatusApproved, 1, 10)
	if err != nil {
		t.Fatalf("ListApprovals: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != a.ID {
		t.Fatalf("unexpected list: total=%d len=%d", total, len(items))
	}
}
