package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/service"
	"config-version-resolver/internal/store"
	"config-version-resolver/internal/store/sqlite"
)

func newApprovalTransitionTestServer(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "approval-transition.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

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

func TestDuplicateApprovalDecisionsReturnTransitionConflict(t *testing.T) {
	tests := []struct {
		name         string
		approve      bool
		pathSuffix   string
		targetStatus approval.Status
	}{
		{name: "approve after approve", approve: true, pathSuffix: "/approve", targetStatus: approval.StatusApproved},
		{name: "reject after approve", approve: false, pathSuffix: "/reject", targetStatus: approval.StatusRejected},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, svc := newApprovalTransitionTestServer(t)
			manifest := `{"packages":[{"name":"app","version":"1.0.0"}]}`
			requestID, status := submitAndWait(t, h, manifest)
			if status != http.StatusCreated {
				t.Fatalf("submit status=%d want=%d", status, http.StatusCreated)
			}

			created := do(t, h, http.MethodPost, "/api/v1/parses/"+requestID+"/approval", `{"requester":"release"}`)
			if created.Code != http.StatusCreated {
				t.Fatalf("create approval status=%d body=%s", created.Code, created.Body.String())
			}
			var pending approval.Approval
			if err := json.Unmarshal(created.Body.Bytes(), &pending); err != nil {
				t.Fatalf("decode created approval: %v", err)
			}

			first := do(t, h, http.MethodPost, "/api/v1/approvals/"+pending.ID+"/approve", `{"reviewer":"first-reviewer"}`)
			if first.Code != http.StatusOK {
				t.Fatalf("first approve status=%d body=%s", first.Code, first.Body.String())
			}
			var approved approval.Approval
			if err := json.Unmarshal(first.Body.Bytes(), &approved); err != nil {
				t.Fatalf("decode first approval decision: %v", err)
			}
			if approved.Status != approval.StatusApproved {
				t.Fatalf("first decision status=%s want=%s", approved.Status, approval.StatusApproved)
			}

			_, err := svc.DecideApproval(context.Background(), pending.ID, tt.approve, "second-reviewer", "duplicate decision")
			if err == nil {
				t.Error("duplicate service decision returned no error")
				return
			}
			t.Logf("duplicate decision error: %T: %v", err, err)

			var workflowErr *service.ApprovalWorkflowError
			if !errors.As(err, &workflowErr) {
				t.Errorf("error type=%T want *service.ApprovalWorkflowError", err)
			} else {
				if workflowErr.ApprovalID != pending.ID || workflowErr.Operation != "decide" {
					t.Errorf("ApprovalWorkflowError={ApprovalID:%q Operation:%q} want={ApprovalID:%q Operation:%q}", workflowErr.ApprovalID, workflowErr.Operation, pending.ID, "decide")
				}

				decisionErr, ok := workflowErr.Cause.(*approval.DecisionError)
				if !ok {
					t.Errorf("ApprovalWorkflowError.Cause type=%T want *approval.DecisionError", workflowErr.Cause)
				} else {
					t.Logf("stored decision error: %T: %v", decisionErr, decisionErr)
					if decisionErr.ApprovalID != pending.ID || decisionErr.Before != approval.StatusPending || decisionErr.After != tt.targetStatus {
						t.Errorf("DecisionError={ApprovalID:%q Before:%s After:%s} want={ApprovalID:%q Before:%s After:%s}", decisionErr.ApprovalID, decisionErr.Before, decisionErr.After, pending.ID, approval.StatusPending, tt.targetStatus)
					}
					if !errors.Is(decisionErr, approval.ErrInvalidTransition) {
						t.Errorf("errors.Is(*approval.DecisionError, approval.ErrInvalidTransition)=false; error=%v", decisionErr)
					}
				}
			}

			if !errors.Is(err, approval.ErrInvalidTransition) {
				t.Errorf("errors.Is(%T, approval.ErrInvalidTransition)=false; error=%v", err, err)
			}
			classified := classifyApprovalError(err)
			if classified.status != http.StatusConflict || classified.code != "APPROVAL_TRANSITION" || classified.message != "approval cannot be decided in its current state" {
				t.Errorf("classifyApprovalError=%+v want status=%d code=%q message=%q", classified, http.StatusConflict, "APPROVAL_TRANSITION", "approval cannot be decided in its current state")
			}

			second := do(t, h, http.MethodPost, "/api/v1/approvals/"+pending.ID+tt.pathSuffix, `{"reviewer":"second-reviewer","reason":"duplicate decision"}`)
			var response ErrorBody
			if decodeErr := json.Unmarshal(second.Body.Bytes(), &response); decodeErr != nil {
				t.Fatalf("decode duplicate decision response: %v; body=%s", decodeErr, second.Body.String())
			}
			t.Logf("duplicate %s response: status=%d code=%s message=%s", tt.pathSuffix, second.Code, response.Code, response.Message)
			if second.Code != http.StatusConflict {
				t.Errorf("duplicate %s status=%d want=%d", tt.pathSuffix, second.Code, http.StatusConflict)
			}
			if response.Code != "APPROVAL_TRANSITION" || response.Message != "approval cannot be decided in its current state" {
				t.Errorf("duplicate %s error={code:%q message:%q} want={code:%q message:%q}", tt.pathSuffix, response.Code, response.Message, "APPROVAL_TRANSITION", "approval cannot be decided in its current state")
			}
		})
	}
}
