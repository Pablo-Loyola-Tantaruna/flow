package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"
)

// A program that embeds flow may use goose for its own database. The two sets
// of migrations must not meet in the process-wide goose registry.
func TestMigrationsStayOutOfTheGlobalGooseRegistry(t *testing.T) {
	ctx := context.Background()
	probe := openLifecycleTestDB(t, filepath.Join(t.TempDir(), "host.sqlite3"))
	defer probe.Close()
	if provider, err := goose.NewProvider(goose.DialectSQLite3, probe, fstest.MapFS{}); !errors.Is(err, goose.ErrNoMigrations) {
		count := 0
		if provider != nil {
			count = len(provider.ListSources())
		}
		t.Fatalf("host provider sees %d migrations (err = %v), want none from flow", count, err)
	}

	hostRan := false
	goose.AddNamedMigrationContext("00042_host.go", func(context.Context, *sql.Tx) error {
		hostRan = true
		return nil
	}, nil)
	t.Cleanup(goose.ResetGlobalMigrations)

	path := filepath.Join(t.TempDir(), "flow.sqlite3")
	for range 2 {
		store, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("open database beside a host migration: %v", err)
		}
		if err := store.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}
	}
	if hostRan {
		t.Fatal("a host migration ran inside the flow database")
	}
	db := openLifecycleTestDB(t, path)
	defer db.Close()
	var version int
	if err := db.QueryRow("SELECT MAX(version_id) FROM goose_db_version WHERE is_applied = 1").Scan(&version); err != nil {
		t.Fatalf("read Goose ledger: %v", err)
	}
	if version != 19 {
		t.Fatalf("schema version = %d, want 19", version)
	}
}
