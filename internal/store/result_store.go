package store

import (
	"context"
	"database/sql"

	"config-version-resolver/internal/model"
)

// ResultStore reads ResolutionResult records.
type ResultStore struct {
	db *sql.DB
}

// NewResultStore returns a ResultStore backed by db.
func NewResultStore(db *sql.DB) *ResultStore {
	return &ResultStore{db: db}
}

// ListByRequest returns all locked results for a request in deterministic order.
func (s *ResultStore) ListByRequest(ctx context.Context, requestID string) ([]model.ResolutionResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, request_id, package_name, locked_version, resolved_at
		 FROM resolution_results WHERE request_id = ? ORDER BY package_name ASC, locked_version DESC`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []model.ResolutionResult
	for rows.Next() {
		var r model.ResolutionResult
		if err := rows.Scan(&r.ID, &r.RequestID, &r.PackageName, &r.LockedVersion, &r.ResolvedAt); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// AppendComparable appends package/version pairs for a request to dst in
// deterministic order.
func (s *ResultStore) AppendComparable(ctx context.Context, requestID string, dst []model.ComparableResult) ([]model.ComparableResult, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT package_name, locked_version
		 FROM resolution_results WHERE request_id = ? ORDER BY package_name ASC, locked_version DESC`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var result model.ComparableResult
		if err := rows.Scan(&result.PackageName, &result.LockedVersion); err != nil {
			return nil, err
		}
		dst = append(dst, result)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return dst, nil
}
