package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"config-version-resolver/internal/model"
)

// RequestStore persists ParseRequest records and their associated results.
type RequestStore struct {
	db *sql.DB
}

// NewRequestStore returns a RequestStore backed by db.
func NewRequestStore(db *sql.DB) *RequestStore {
	return &RequestStore{db: db}
}

// ErrNotFound is returned when a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// Insert creates a new ParseRequest and writes an audit log entry.
func (s *RequestStore) Insert(ctx context.Context, req model.ParseRequest) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO parse_requests (id, input_manifest, input_hash, status, error_code, error_message, created_at, updated_at, resolved_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.InputManifest, req.InputHash, req.Status, req.ErrorCode, req.ErrorMessage, req.CreatedAt, req.UpdatedAt, req.ResolvedAt)
	if err != nil {
		return err
	}
	if err := s.insertAudit(ctx, tx, "parse_request", req.ID, "SUBMIT", "", req.InputManifest, req.CreatedAt); err != nil {
		return err
	}
	return tx.Commit()
}

// FindByHash returns the request with the given input hash, if any.
func (s *RequestStore) FindByHash(ctx context.Context, hash string) (*model.ParseRequest, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, input_manifest, input_hash, status, error_code, error_message, created_at, updated_at, resolved_at
		 FROM parse_requests WHERE input_hash = ?`, hash)
	req, err := scanRequest(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return req, err
}

// UpdateManifest replaces the persisted input manifest for a request.
func (s *RequestStore) UpdateManifest(ctx context.Context, id, manifest string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE parse_requests SET input_manifest = ?, updated_at = ? WHERE id = ?`,
		manifest, Now(), id)
	return err
}

// Get returns the request with the given id.
func (s *RequestStore) Get(ctx context.Context, id string) (*model.ParseRequest, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, input_manifest, input_hash, status, error_code, error_message, created_at, updated_at, resolved_at
		 FROM parse_requests WHERE id = ?`, id)
	req, err := scanRequest(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return req, err
}

// UpdateStatus changes the status (and optionally error fields) of a request
// within a transaction, recording an audit entry for the state change.
func (s *RequestStore) UpdateStatus(ctx context.Context, id string, before, after model.Status, errorCode, errorMessage, resolvedAt *string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`UPDATE parse_requests SET status = ?, error_code = ?, error_message = ?, resolved_at = ?, updated_at = ?
		 WHERE id = ?`,
		after, ptrStr(errorCode), ptrStr(errorMessage), resolvedAt, Now(), id)
	if err != nil {
		return err
	}
	if err := s.insertAudit(ctx, tx, "parse_request", id, "STATUS_CHANGE", string(before), string(after), Now()); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveResolution persists locked results and their audit entries atomically.
func (s *RequestStore) SaveResolution(ctx context.Context, requestID string, results []model.ResolutionResult, resolvedAt string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, r := range results {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO resolution_results (id, request_id, package_name, locked_version, resolved_at)
			 VALUES (?, ?, ?, ?, ?)`,
			r.ID, requestID, r.PackageName, r.LockedVersion, resolvedAt)
		if err != nil {
			return err
		}
	}
	if err := s.insertAudit(ctx, tx, "resolve_result", requestID, "COMMIT_RESULTS", "", fmt.Sprintf("%d results", len(results)), resolvedAt); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveConflicts persists conflict details and their audit entry atomically.
func (s *RequestStore) SaveConflicts(ctx context.Context, requestID string, conflicts []model.ConflictDetail) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, c := range conflicts {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO conflict_details (id, request_id, subject_package, target_package, constraint_a, constraint_b, detail)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.ID, requestID, c.SubjectPackage, c.TargetPackage, c.ConstraintA, c.ConstraintB, c.Detail)
		if err != nil {
			return err
		}
	}
	if err := s.insertAudit(ctx, tx, "conflict", requestID, "COMMIT_CONFLICTS", "", fmt.Sprintf("%d conflicts", len(conflicts)), Now()); err != nil {
		return err
	}
	return tx.Commit()
}

// List returns a page of requests filtered by status.
func (s *RequestStore) List(ctx context.Context, status string, page, size int) ([]model.ParseRequest, int, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	where := ""
	args := []any{}
	if status != "" {
		where = " WHERE status = ?"
		args = append(args, status)
	}
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM parse_requests"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * size
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, input_manifest, input_hash, status, error_code, error_message, created_at, updated_at, resolved_at
		 FROM parse_requests`+where+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, size, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []model.ParseRequest
	for rows.Next() {
		req, err := scanRequestRows(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, req)
	}
	return items, total, rows.Err()
}

func scanRequest(row interface{ Scan(...any) error }) (*model.ParseRequest, error) {
	var req model.ParseRequest
	var resolvedAt sql.NullString
	err := row.Scan(&req.ID, &req.InputManifest, &req.InputHash, &req.Status, &req.ErrorCode, &req.ErrorMessage, &req.CreatedAt, &req.UpdatedAt, &resolvedAt)
	if err != nil {
		return nil, err
	}
	if resolvedAt.Valid {
		req.ResolvedAt = &resolvedAt.String
	}
	return &req, nil
}

func scanRequestRows(rows *sql.Rows) (model.ParseRequest, error) {
	var req model.ParseRequest
	var resolvedAt sql.NullString
	err := rows.Scan(&req.ID, &req.InputManifest, &req.InputHash, &req.Status, &req.ErrorCode, &req.ErrorMessage, &req.CreatedAt, &req.UpdatedAt, &resolvedAt)
	if err != nil {
		return model.ParseRequest{}, err
	}
	if resolvedAt.Valid {
		req.ResolvedAt = &resolvedAt.String
	}
	return req, nil
}

func (s *RequestStore) insertAudit(ctx context.Context, tx *sql.Tx, entityType, entityID, action, before, after, createdAt string) error {
	id := NewID()
	_, err := tx.ExecContext(ctx,
		`INSERT INTO audit_logs (id, entity_type, entity_id, action, before_json, after_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, entityType, entityID, action, before, after, createdAt)
	return err
}
