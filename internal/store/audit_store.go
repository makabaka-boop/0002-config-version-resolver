package store

import (
	"context"
	"database/sql"

	"config-version-resolver/internal/model"
)

// AuditStore reads AuditLog records.
type AuditStore struct {
	db *sql.DB
}

// NewAuditStore returns an AuditStore backed by db.
func NewAuditStore(db *sql.DB) *AuditStore {
	return &AuditStore{db: db}
}

// ListByEntity returns audit entries for an entity in insertion order.
func (s *AuditStore) ListByEntity(ctx context.Context, entityType, entityID string) ([]model.AuditLog, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, entity_type, entity_id, action, before_json, after_json, created_at
		 FROM audit_logs WHERE entity_type = ? AND entity_id = ? ORDER BY created_at ASC, id ASC`, entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []model.AuditLog
	for rows.Next() {
		var l model.AuditLog
		if err := rows.Scan(&l.ID, &l.EntityType, &l.EntityID, &l.Action, &l.BeforeJSON, &l.AfterJSON, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
