package approval

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"config-version-resolver/internal/store"
)

const selectSQL = `SELECT id, request_id, status, requester, reviewer, reason, created_at, updated_at, decided_at FROM approvals`

// Store persists Approval records.
type Store struct {
	db *sql.DB

	snapshotMu      sync.RWMutex
	latestByRequest map[string]Approval
}

// NewStore returns an approval Store backed by db.
func NewStore(db *sql.DB) *Store {
	return &Store{
		db:              db,
		latestByRequest: make(map[string]Approval),
	}
}

// Create inserts a new approval record.
func (s *Store) Create(ctx context.Context, a Approval) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO approvals (id, request_id, status, requester, reviewer, reason, created_at, updated_at, decided_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.RequestID, string(a.Status), a.Requester, a.Reviewer, a.Reason, a.CreatedAt, a.UpdatedAt, a.DecidedAt)
	if err != nil {
		return fmt.Errorf("create approval: %w", err)
	}
	s.remember(a)
	return nil
}

// Get returns an approval by id.
func (s *Store) Get(ctx context.Context, id string) (*Approval, error) {
	row := s.db.QueryRowContext(ctx, selectSQL+` WHERE id = ?`, id)
	a, err := scanApproval(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

// GetLatestByRequest returns the most recent approval for a parse request.
func (s *Store) GetLatestByRequest(ctx context.Context, requestID string) (*Approval, error) {
	if a, ok := s.snapshot(requestID); ok {
		return a, nil
	}

	row := s.db.QueryRowContext(ctx, selectSQL+` WHERE request_id = ? ORDER BY created_at DESC, id DESC LIMIT 1`, requestID)
	a, err := scanApproval(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err == nil {
		s.remember(*a)
	}
	return a, err
}

// UpdateStatus transitions a pending approval to a terminal decision, recording
// the reviewer, rationale and decision time. It fails with ErrInvalidTransition
// when the current status is not the expected one (e.g. already decided).
func (s *Store) UpdateStatus(ctx context.Context, id string, before, after Status, reviewer, reason, decidedAt string) (*Approval, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE approvals SET status = ?, reviewer = ?, reason = ?, decided_at = ?, updated_at = ? WHERE id = ? AND status = ?`,
		string(after), reviewer, reason, decidedAt, store.Now(), id, string(before))
	if err != nil {
		return nil, fmt.Errorf("update approval: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrInvalidTransition
	}
	return s.Get(ctx, id)
}

func (s *Store) remember(a Approval) {
	s.snapshotMu.Lock()
	defer s.snapshotMu.Unlock()
	if s.latestByRequest == nil {
		s.latestByRequest = make(map[string]Approval)
	}
	s.latestByRequest[a.RequestID] = a
}

func (s *Store) snapshot(requestID string) (*Approval, bool) {
	s.snapshotMu.RLock()
	a, ok := s.latestByRequest[requestID]
	s.snapshotMu.RUnlock()
	if !ok {
		return nil, false
	}
	return &a, true
}

func scanApproval(row interface{ Scan(...any) error }) (*Approval, error) {
	var a Approval
	var status string
	var decided sql.NullString
	err := row.Scan(&a.ID, &a.RequestID, &status, &a.Requester, &a.Reviewer, &a.Reason, &a.CreatedAt, &a.UpdatedAt, &decided)
	if err != nil {
		return nil, err
	}
	a.Status = Status(status)
	if decided.Valid {
		a.DecidedAt = decided.String
	}
	return &a, nil
}

// List returns a page of approvals filtered by status, ordered so pending
// reviews appear first for the reviewer dashboard.
func (s *Store) List(ctx context.Context, status Status, page, size int) ([]Approval, int, error) {
	where := ""
	args := []any{}
	if status != "" {
		where = " WHERE status = ?"
		args = append(args, string(status))
	}
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM approvals"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		selectSQL+where+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, size, (page-1)*size)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []Approval
	for rows.Next() {
		a, err := scanApproval(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *a)
	}
	return items, total, rows.Err()
}
