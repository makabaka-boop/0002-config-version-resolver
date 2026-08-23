// Package sqlite provides the SQLite-backed persistence layer.
package sqlite

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// DB wraps the SQLite connection and provides schema setup.
type DB struct {
	conn *sql.DB
}

// Open opens (or creates) the SQLite database at path and applies the schema.
func Open(path string) (*DB, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec("PRAGMA journal_mode=WAL"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return &DB{conn: conn}, nil
}

// Conn returns the underlying *sql.DB.
func (d *DB) Conn() *sql.DB {
	return d.conn
}

// Close closes the database connection.
func (d *DB) Close() error {
	return d.conn.Close()
}

func migrate(conn *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS parse_requests (
			id TEXT PRIMARY KEY,
			input_manifest TEXT NOT NULL,
			input_hash TEXT NOT NULL,
			status TEXT NOT NULL,
			error_code TEXT NOT NULL DEFAULT '',
			error_message TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			resolved_at TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_parse_requests_hash ON parse_requests(input_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_parse_requests_status ON parse_requests(status)`,
		`CREATE TABLE IF NOT EXISTS resolution_results (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL,
			package_name TEXT NOT NULL,
			locked_version TEXT NOT NULL,
			resolved_at TEXT NOT NULL,
			FOREIGN KEY (request_id) REFERENCES parse_requests(id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_results_request ON resolution_results(request_id)`,
		`CREATE TABLE IF NOT EXISTS conflict_details (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL,
			subject_package TEXT NOT NULL,
			target_package TEXT NOT NULL,
			constraint_a TEXT NOT NULL,
			constraint_b TEXT NOT NULL,
			detail TEXT NOT NULL,
			FOREIGN KEY (request_id) REFERENCES parse_requests(id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_conflicts_request ON conflict_details(request_id)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id TEXT PRIMARY KEY,
			entity_type TEXT NOT NULL,
			entity_id TEXT NOT NULL,
			action TEXT NOT NULL,
			before_json TEXT NOT NULL DEFAULT '',
			after_json TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_logs(entity_type, entity_id)`,
		`CREATE TABLE IF NOT EXISTS approvals (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL,
			status TEXT NOT NULL,
			requester TEXT NOT NULL DEFAULT '',
			reviewer TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			decided_at TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_approvals_request ON approvals(request_id)`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}
