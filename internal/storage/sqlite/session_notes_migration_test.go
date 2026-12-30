package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
)

// Before v19 a legacy handoff could live in session_notes. The upgrade moves
// every note into session_dumps as the session's legacy dump, keeping its read
// state, and drops the table.
func TestSessionNotesMigrationMovesNotesIntoDumps(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "flow.sqlite3")
	store, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("create database: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	for _, statement := range []string{
		"DELETE FROM goose_db_version WHERE version_id = 19",
		`CREATE TABLE IF NOT EXISTS session_notes (
		    project_id TEXT NOT NULL,
		    session_id TEXT NOT NULL,
		    content TEXT NOT NULL,
		    acknowledged_at TEXT NOT NULL DEFAULT '',
		    updated_at TEXT NOT NULL,
		    PRIMARY KEY (project_id, session_id)
		)`,
		`INSERT INTO sessions (project_id, session_id, task_stack_json, updated_at, scope)
		 VALUES ('project', 'agent', '[]', 'now', 'ind')`,
		`INSERT INTO session_notes (project_id, session_id, content, acknowledged_at, updated_at)
		 VALUES ('project', 'agent', 'Resume the agent work.', '', '2026-10-01T10:00:00Z'),
		        ('project', 'global', 'Already read.', '2026-10-02T10:00:00Z', '2026-10-02T09:00:00Z'),
		        ('other', 'agent', 'Other project note.', '', '2026-10-03T10:00:00Z')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("shape v18 database with %q: %v", statement, err)
		}
	}
	db.Close()

	store = openStore(t, path)
	if version := currentSchemaVersion(t, path); version != 19 {
		t.Fatalf("schema version = %d, want 19", version)
	}
	for _, check := range []struct {
		project, session, scope string
		status                  task.SessionDumpStatus
		content                 string
	}{
		{"project", "agent", task.ScopeIndependent, task.SessionDumpPending, "Resume the agent work."},
		{"project", "global", task.ScopeGlobal, task.SessionDumpRead, "Already read."},
		{"other", "agent", task.ScopeGlobal, task.SessionDumpPending, "Other project note."},
	} {
		dump, found, err := store.GetLatestSessionDump(ctx, check.project, check.session, check.scope)
		if err != nil || !found {
			t.Fatalf("%s/%s dump found=%t err=%v; want the moved note", check.project, check.session, found, err)
		}
		if dump.Status != check.status || string(dump.Content) != check.content {
			t.Fatalf("%s/%s dump = %q %q, want %q %q", check.project, check.session, dump.Status, dump.Content, check.status, check.content)
		}
	}

	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'session_notes'").Scan(&tables); err != nil {
		t.Fatalf("look up session_notes: %v", err)
	}
	if tables != 0 {
		t.Fatal("session_notes table survived the upgrade")
	}
}
