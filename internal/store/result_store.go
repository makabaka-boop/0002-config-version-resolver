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
	queryCtx := ctx
	query := `SELECT id, request_id, package_name, locked_version, resolved_at
		FROM resolution_results WHERE request_id = ? ORDER BY package_name ASC, locked_version DESC`
	rows, err := s.db.QueryContext(queryCtx, query, requestID)
	if err != nil {
		return nil, err
	}
	return scanResolutionResults(rows)
}

func scanResolutionResults(rows *sql.Rows) ([]model.ResolutionResult, error) {
	defer rows.Close()

	var results []model.ResolutionResult
	for rows.Next() {
		var result model.ResolutionResult
		if err := rows.Scan(&result.ID, &result.RequestID, &result.PackageName, &result.LockedVersion, &result.ResolvedAt); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, rows.Err()
}
