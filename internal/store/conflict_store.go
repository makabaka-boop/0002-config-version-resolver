package store

import (
	"context"
	"database/sql"

	"config-version-resolver/internal/model"
)

// ConflictStore reads ConflictDetail records.
type ConflictStore struct {
	db *sql.DB
}

// NewConflictStore returns a ConflictStore backed by db.
func NewConflictStore(db *sql.DB) *ConflictStore {
	return &ConflictStore{db: db}
}

// ListByRequest returns all conflict details for a request in deterministic order.
func (s *ConflictStore) ListByRequest(ctx context.Context, requestID string) ([]model.ConflictDetail, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, request_id, subject_package, target_package, constraint_a, constraint_b, detail
		 FROM conflict_details WHERE request_id = ? ORDER BY target_package ASC, subject_package ASC, constraint_a ASC, constraint_b ASC`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var conflicts []model.ConflictDetail
	for rows.Next() {
		var c model.ConflictDetail
		if err := rows.Scan(&c.ID, &c.RequestID, &c.SubjectPackage, &c.TargetPackage, &c.ConstraintA, &c.ConstraintB, &c.Detail); err != nil {
			return nil, err
		}
		conflicts = append(conflicts, c)
	}
	return conflicts, rows.Err()
}
