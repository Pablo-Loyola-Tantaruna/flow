package sqlite

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"
)

func TestLifecycleMigration(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		version int64
	}{
		{name: "fresh"},
		{name: "goose v1", version: 1},
		{name: "goose v2", version: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "flow.sqlite3")
			if tc.version != 0 {
				writeLifecycleMigrationFixture(t, path, tc.version)
			}
			for range 2 {
				store, err := Open(context.Background(), path)
				if err != nil {
					t.Fatalf("open database: %v", err)
				}
				if err := store.Close(); err != nil {
					t.Fatalf("close database: %v", err)
				}
				assertLifecycleSchema(t, path, tc.version)
			}
		})
	}
}

func TestLifecycleMigrationDoesNotAdoptPreGooseV2(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "legacy.sqlite3")
	writeLifecycleMigrationFixture(t, path, 2)
	db := openLifecycleTestDB(t, path)
	if _, err := db.Exec(`DROP TABLE goose_db_version`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(context.Background(), path)
	if err == nil {
		_ = store.Close()
		t.Fatal("opened a pre-Goose database already containing the v2 lifecycle columns")
	}
	if !strings.Contains(err.Error(), "duplicate column name: started_at") {
		t.Fatalf("open error = %v, want the v2 lifecycle column conflict", err)
	}
}

func writeLifecycleMigrationFixture(t *testing.T, path string, version int64) {
	t.Helper()
	initial, err := fs.ReadFile(embeddedMigrations, "migrations/00001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Freeze the schema that the old Go migration produced, independently of
	// the migration being tested. Goose writes its own historical ledger.
	fixture := fstest.MapFS{
		"00001_initial.sql": {Data: initial},
		"00002_historical_lifecycle.sql": {Data: []byte(`-- +goose Up
ALTER TABLE tasks ADD COLUMN started_at TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN completed_at TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN disposition TEXT NOT NULL DEFAULT '';
`)},
	}
	db := openLifecycleTestDB(t, path)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, fixture, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(context.Background(), version); err != nil {
		t.Fatalf("build Goose v%d fixture: %v", version, err)
	}
	for _, stmt := range []string{
		`INSERT INTO initiatives (id, project_id, name, status, created_at, updated_at)
		 VALUES ('ini', 'project', 'lifecycle', 'active', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO tasks (id, initiative_id, description, status, created_at, updated_at)
		 VALUES ('task', 'ini', 'Historical task', 'pending', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed historical task: %v", err)
		}
	}
	if version == 2 {
		if _, err := db.Exec(`UPDATE tasks SET status = 'completed', started_at = '2026-01-01T01:00:00Z',
			completed_at = '2026-01-01T02:00:00Z', disposition = 'discarded' WHERE id = 'task'`); err != nil {
			t.Fatalf("seed historical lifecycle: %v", err)
		}
	}
}

func assertLifecycleSchema(t *testing.T, path string, from int64) {
	t.Helper()
	db := openLifecycleTestDB(t, path)
	defer db.Close()
	for _, name := range []string{"started_at", "completed_at", "disposition"} {
		var typ, defaultValue string
		var notNull int
		err := db.QueryRow(`SELECT type, "notnull", dflt_value FROM pragma_table_info('tasks') WHERE name = ?`, name).
			Scan(&typ, &notNull, &defaultValue)
		if err != nil {
			t.Fatalf("inspect tasks.%s: %v", name, err)
		}
		if typ != "TEXT" || notNull != 1 || defaultValue != "''" {
			t.Fatalf("tasks.%s: got type %q, notnull %d, default %q", name, typ, notNull, defaultValue)
		}
	}
	var current, lifecycleEntries int
	if err := db.QueryRow(`SELECT MAX(version_id), SUM(version_id = 2) FROM goose_db_version WHERE is_applied = 1`).
		Scan(&current, &lifecycleEntries); err != nil {
		t.Fatalf("read Goose ledger: %v", err)
	}
	if current != 19 || lifecycleEntries != 1 {
		t.Fatalf("Goose current version = %d, v2 applied entries = %d; want 19 and 1", current, lifecycleEntries)
	}
	if from == 0 {
		return
	}
	var got, want [3]string
	if from == 2 {
		want = [3]string{"2026-01-01T01:00:00Z", "2026-01-01T02:00:00Z", "discarded"}
	}
	if err := db.QueryRow(`SELECT started_at, completed_at, disposition FROM tasks WHERE id = 'task'`).
		Scan(&got[0], &got[1], &got[2]); err != nil {
		t.Fatalf("read historical task: %v", err)
	}
	if got != want {
		t.Fatalf("historical lifecycle = %q, want %q", got, want)
	}
}

func openLifecycleTestDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	return db
}
