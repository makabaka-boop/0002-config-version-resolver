package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/diff"
	"config-version-resolver/internal/graph"
	"config-version-resolver/internal/lockfile"
	"config-version-resolver/internal/model"
	"config-version-resolver/internal/notify"
	"config-version-resolver/internal/store"
)

// decodeManifest reconstructs the package slice from a persisted canonical
// manifest so read-side features (graph, diff) can inspect dependency edges.
func decodeManifest(raw string) ([]model.Package, error) {
	var pkgs []model.Package
	if err := json.Unmarshal([]byte(raw), &pkgs); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	return pkgs, nil
}

// ExportLockfile renders the deterministic lock file for a RESOLVED request.
func (s *Service) ExportLockfile(ctx context.Context, id string) ([]byte, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, ErrNotResolved
	}
	results, err := s.results.ListByRequest(ctx, id)
	if err != nil {
		return nil, err
	}
	return lockfile.Write(results, id, store.Now())
}

// ValidateLockfile parses raw lock file bytes and reports whether they match the
// stored locked results for a RESOLVED request. Malformed input is rejected via
// lockfile.ErrInvalidFormat; a well-formed but non-matching file yields false.
func (s *Service) ValidateLockfile(ctx context.Context, id string, data []byte) (bool, error) {
	lf, err := lockfile.Parse(data)
	if err != nil {
		return false, formatLockfileError(err)
	}
	req, err := s.resolvedLockfileRequest(ctx, id)
	if err != nil {
		return false, err
	}
	results, err := s.lockfileResults(ctx, req.ID)
	if err != nil {
		return false, err
	}
	return lf.Matches(results), nil
}

// resolvedLockfileRequest verifies that an import targets a request whose
// resolution is complete before any persisted result rows are read.
func (s *Service) resolvedLockfileRequest(ctx context.Context, id string) (*model.ParseRequest, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, ErrNotResolved
	}
	return req, nil
}

// lockfileResults centralizes the result lookup used by lockfile validation.
func (s *Service) lockfileResults(ctx context.Context, id string) ([]model.ResolutionResult, error) {
	results, err := s.results.ListByRequest(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load lockfile results: %w", err)
	}
	return results, nil
}

// formatLockfileError adds service context to parser failures before they
// reach the HTTP boundary.
func formatLockfileError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("validate lockfile: %v", err)
}

// GetGraph builds the dependency graph for a RESOLVED request.
func (s *Service) GetGraph(ctx context.Context, id string) (*graph.Graph, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, ErrNotResolved
	}
	pkgs, err := decodeManifest(req.InputManifest)
	if err != nil {
		return nil, err
	}
	results, err := s.results.ListByRequest(ctx, id)
	if err != nil {
		return nil, err
	}
	g := graph.Build(pkgs, results)
	return &g, nil
}

// Diff compares the locked results of two RESOLVED requests, returning the
// deterministic package-level change set.
func (s *Service) Diff(ctx context.Context, leftID, rightID string) ([]diff.Change, error) {
	before, err := s.lockedResults(ctx, leftID)
	if err != nil {
		return nil, err
	}
	after, err := s.lockedResults(ctx, rightID)
	if err != nil {
		return nil, err
	}
	return diff.Diff(before, after), nil
}

// lockedResults returns the locked results for a request, failing with a wrapped
// ErrNotResolved when the request is not RESOLVED.
func (s *Service) lockedResults(ctx context.Context, id string) ([]model.ResolutionResult, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, fmt.Errorf("%w: request %s is %s", ErrNotResolved, id, req.Status)
	}
	return s.results.ListByRequest(ctx, id)
}

// CreateApproval opens an approval review for a RESOLVED request.
func (s *Service) CreateApproval(ctx context.Context, requestID, requester string) (*approval.Approval, error) {
	req, err := s.requests.Get(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, ErrNotResolved
	}
	now := store.Now()
	a := approval.Approval{
		ID:        store.NewID(),
		RequestID: requestID,
		Status:    approval.StatusPending,
		Requester: requester,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.approvals.Create(ctx, a); err != nil {
		return nil, err
	}
	return &a, nil
}

// GetApproval returns the latest review for a request.
func (s *Service) GetApproval(ctx context.Context, requestID string) (*approval.Approval, error) {
	if _, err := s.requests.Get(ctx, requestID); err != nil {
		return nil, err
	}
	return s.approvals.GetLatestByRequest(ctx, requestID)
}

// ListApprovals returns a page of approvals filtered by status, for the
// reviewer dashboard.
func (s *Service) ListApprovals(ctx context.Context, status approval.Status, page, size int) ([]approval.Approval, int, error) {
	return s.approvals.List(ctx, status, page, size)
}

// DecideApproval approves or rejects a pending review, recording the reviewer
// and rationale. Non-pending reviews cannot be re-decided.
func (s *Service) DecideApproval(ctx context.Context, approvalID string, approve bool, reviewer, reason string) (*approval.Approval, error) {
	cur, err := s.approvals.Get(ctx, approvalID)
	if err != nil {
		return nil, err
	}
	if cur.Status != approval.StatusPending {
		return nil, approval.ErrInvalidTransition
	}
	target := approval.StatusRejected
	if approve {
		target = approval.StatusApproved
	}
	return s.approvals.UpdateStatus(ctx, approvalID, cur.Status, target, reviewer, reason, store.Now())
}

// notifyTerminal posts a webhook after a request reaches a terminal state. The
// notifier is optional; delivery failures are logged and never propagate, so a
// broken webhook cannot corrupt an otherwise successful resolution.
func (s *Service) notifyTerminal(ctx context.Context, id string, status model.Status, code *string) {
	if s.notifier == nil || !status.IsTerminal() {
		return
	}
	ev := notify.TerminalEvent{
		RequestID: id,
		Status:    string(status),
		Timestamp: store.Now(),
	}
	if code != nil {
		ev.ErrorCode = *code
	}
	if err := s.notifier.Notify(ctx, ev); err != nil {
		log.Printf("notify webhook: %v", err)
	}
}
