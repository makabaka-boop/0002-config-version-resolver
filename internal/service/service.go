// Package service implements the parse business workflow.
package service

import (
	"context"
	"errors"
	"fmt"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/model"
	"config-version-resolver/internal/notify"
	"config-version-resolver/internal/parser"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/semver"
	"config-version-resolver/internal/store"
)

// Service coordinates validation, resolution and persistence.
type Service struct {
	requests  *store.RequestStore
	results   *store.ResultStore
	conflicts *store.ConflictStore
	audit     *store.AuditStore
	resolver  *resolver.Resolver
	approvals *approval.Store
	notifier  *notify.Webhook
}

// New builds a Service. The approvals store and notifier may be nil to disable
// the corresponding post-resolution capability; the notifier is intentionally
// optional so notification never blocks the parse workflow.
func New(requests *store.RequestStore, results *store.ResultStore, conflicts *store.ConflictStore, audit *store.AuditStore, r *resolver.Resolver, approvals *approval.Store, notifier *notify.Webhook) *Service {
	return &Service{requests: requests, results: results, conflicts: conflicts, audit: audit, resolver: r, approvals: approvals, notifier: notifier}
}

// ValidationError is a client-correctable error carrying a stable code.
type ValidationError struct {
	Code    string
	Message string
	Field   string
}

func (e *ValidationError) Error() string { return e.Message }

// Submit validates the manifest, persists it, resolves it and updates status
// within a deterministic workflow.
func (s *Service) Submit(ctx context.Context, packages []model.Package) (string, model.Status, error) {
	norm, err := normalize(packages)
	if err != nil {
		return "", "", err
	}
	hash := hashManifest(norm)

	if existing, err := s.requests.FindByHash(ctx, hash); err == nil {
		return existing.ID, existing.Status, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", "", err
	}

	req := model.ParseRequest{
		ID:            store.NewID(),
		InputManifest: norm,
		InputHash:     hash,
		Status:        model.StatusPending,
		CreatedAt:     store.Now(),
		UpdatedAt:     store.Now(),
	}
	if err := s.requests.Insert(ctx, req); err != nil {
		return "", "", err
	}

	if err := s.validate(packages); err != nil {
		var v *ValidationError
		if ok := asValidation(err, &v); ok {
			s.reject(ctx, req.ID, v)
		} else {
			s.reject(ctx, req.ID, &ValidationError{Code: "INTERNAL_ERROR", Message: err.Error()})
		}
		return req.ID, model.StatusRejected, nil
	}

	s.markResolving(ctx, req.ID)

	out := s.resolver.Resolve(packages)

	// Recompute the persisted manifest after resolution reorders the input slice.
	if canon, cerr := normalize(packages); cerr == nil && canon != req.InputManifest {
		req.InputManifest = canon
		if err := s.requests.UpdateManifest(ctx, req.ID, canon); err != nil {
			return "", "", err
		}
	}

	switch out.Status {
	case model.StatusResolved:
		results := make([]model.ResolutionResult, 0, len(out.Resolved))
		for _, r := range out.Resolved {
			r.ID = store.NewID()
			r.RequestID = req.ID
			r.ResolvedAt = store.Now()
			results = append(results, r)
		}
		if err := s.requests.SaveResolution(ctx, req.ID, results, store.Now()); err != nil {
			return "", "", err
		}
		if err := s.finalize(ctx, req.ID, model.StatusResolved, "", "", true); err != nil {
			return "", "", err
		}
	case model.StatusConflicted:
		conflicts := make([]model.ConflictDetail, 0, len(out.Conflicts))
		for _, c := range out.Conflicts {
			conflicts = append(conflicts, model.ConflictDetail{
				ID:             store.NewID(),
				RequestID:      req.ID,
				SubjectPackage: c.SubjectPackage,
				TargetPackage:  c.TargetPackage,
				ConstraintA:    c.ConstraintA,
				ConstraintB:    c.ConstraintB,
				Detail:         c.Detail,
			})
		}
		if err := s.requests.SaveConflicts(ctx, req.ID, conflicts); err != nil {
			return "", "", err
		}
		if err := s.finalize(ctx, req.ID, model.StatusConflicted, "", "", false); err != nil {
			return "", "", err
		}
	}
	return req.ID, out.Status, nil
}

func (s *Service) validate(packages []model.Package) error {
	if len(packages) == 0 {
		return &ValidationError{Code: "EMPTY_MANIFEST", Message: "manifest has no packages"}
	}
	seen := map[string]bool{}
	for _, p := range packages {
		if !model.ValidPackageName(p.Name) {
			return &ValidationError{Code: "INVALID_PACKAGE_NAME", Message: fmt.Sprintf("invalid package name %q", p.Name), Field: p.Name}
		}
		if seen[p.Name] {
			return &ValidationError{Code: "DUPLICATE_PACKAGE", Message: fmt.Sprintf("duplicate package %q", p.Name), Field: p.Name}
		}
		seen[p.Name] = true
		if !semver.IsValid(p.Version) {
			return &ValidationError{Code: "INVALID_VERSION", Message: fmt.Sprintf("invalid version %q for %q", p.Version, p.Name), Field: p.Name + ".version"}
		}
		for _, d := range p.Dependencies {
			if !model.ValidPackageName(d.Name) {
				return &ValidationError{Code: "INVALID_PACKAGE_NAME", Message: fmt.Sprintf("invalid dependency name %q", d.Name), Field: p.Name + ".dependencies"}
			}
			if _, err := parser.ParseConstraint(d.Constraint); err != nil {
				return &ValidationError{Code: "INVALID_CONSTRAINT", Message: fmt.Sprintf("invalid constraint %q: %v", d.Constraint, err), Field: p.Name + ".dependencies"}
			}
		}
	}
	return nil
}

func (s *Service) reject(ctx context.Context, id string, v *ValidationError) {
	_ = s.finalize(ctx, id, model.StatusRejected, v.Code, v.Message, false)
}

func (s *Service) markResolving(ctx context.Context, id string) {
	_ = s.requests.UpdateStatus(ctx, id, model.StatusPending, model.StatusResolving, nil, nil, nil)
}

func (s *Service) finalize(ctx context.Context, id string, status model.Status, code, msg string, resolved bool) error {
	var ec, em *string
	if code != "" {
		ec = &code
	}
	if msg != "" {
		em = &msg
	}
	var resolvedAt *string
	if resolved {
		t := store.Now()
		resolvedAt = &t
	}
	prev := model.StatusResolving
	if status == model.StatusRejected {
		prev = model.StatusPending
	}
	if err := s.requests.UpdateStatus(ctx, id, prev, status, ec, em, resolvedAt); err != nil {
		return err
	}
	s.notifyTerminal(ctx, id, status, ec)
	return nil
}

// Get returns a request's current status.
func (s *Service) Get(ctx context.Context, id string) (*model.ParseRequest, error) {
	return s.requests.Get(ctx, id)
}

// GetResult returns locked results, but only if the request is RESOLVED.
func (s *Service) GetResult(ctx context.Context, id string) ([]model.ResolutionResult, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusResolved {
		return nil, ErrNotResolved
	}
	return s.results.ListByRequest(ctx, id)
}

// GetConflicts returns conflict details, but only if the request is CONFLICTED.
func (s *Service) GetConflicts(ctx context.Context, id string) ([]model.ConflictDetail, error) {
	req, err := s.requests.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Status != model.StatusConflicted {
		return nil, ErrNoConflict
	}
	return s.conflicts.ListByRequest(ctx, id)
}

// List returns a page of requests filtered by status.
func (s *Service) List(ctx context.Context, status string, page, size int) ([]model.ParseRequest, int, error) {
	return s.requests.List(ctx, status, page, size)
}

// GetAudit returns the audit trail for a request.
func (s *Service) GetAudit(ctx context.Context, id string) ([]model.AuditLog, error) {
	if _, err := s.requests.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.audit.ListByEntity(ctx, "parse_request", id)
}

var (
	// ErrNotResolved is returned when a result is requested for a non-resolved request.
	ErrNotResolved = errors.New("not resolved")
	// ErrNoConflict is returned when conflicts are requested for a non-conflicted request.
	ErrNoConflict = errors.New("no conflict")
)
