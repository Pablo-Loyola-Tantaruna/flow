package testharness

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jacazul-ai/flow/internal/storage/sqlite"
)

// DowngradeSchema creates a database at path and takes it back to schema v14,
// the state an older release left behind.
func DowngradeSchema(t *testing.T, path string) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("create schema database: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close schema database: %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE session_notes (
		    project_id TEXT NOT NULL,
		    session_id TEXT NOT NULL,
		    content TEXT NOT NULL,
		    acknowledged_at TEXT NOT NULL DEFAULT '',
		    updated_at TEXT NOT NULL,
		    PRIMARY KEY (project_id, session_id)
		)`,
		"DELETE FROM goose_db_version WHERE version_id = 19",
		"ALTER TABLE session_dumps DROP COLUMN origin",
		"DELETE FROM goose_db_version WHERE version_id = 18",
		"DROP INDEX session_dumps_lookup_idx",
		"ALTER TABLE session_dumps DROP COLUMN scope",
		"ALTER TABLE sessions DROP COLUMN scope",
		"DELETE FROM goose_db_version WHERE version_id = 17",
		"DROP TABLE migration_origins",
		"DELETE FROM goose_db_version WHERE version_id = 16",
		"DROP TABLE session_dumps",
		"ALTER TABLE sessions DROP COLUMN purged_at",
		"ALTER TABLE sessions DROP COLUMN state",
		"DELETE FROM goose_db_version WHERE version_id = 15",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("downgrade schema with %q: %v", statement, err)
		}
	}
}

// SetSchemaVersion creates a database at path and records version as its
// newest applied migration.
func SetSchemaVersion(t *testing.T, path string, version int) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("create schema database: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close schema database: %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open schema database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO goose_db_version (version_id, is_applied, tstamp) VALUES (?, 1, CURRENT_TIMESTAMP)", version); err != nil {
		t.Fatalf("set schema version: %v", err)
	}
}
