package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddNamedMigrationContext("00019_session_notes_to_dumps.go", upSessionNotesToDumps, downSessionNotesToDumps)
}

// legacySessionNote is one row of the retired session_notes table.
type legacySessionNote struct {
	projectID      string
	sessionID      string
	content        string
	acknowledgedAt string
	updatedAt      string
}

// upSessionNotesToDumps moves every session_notes row into session_dumps as
// its session's legacy dump, then drops the table: the dump history is the
// only handoff model from v19 on. It is a Go migration because a dump body is
// gzip-compressed and carries its SHA-256.
func upSessionNotesToDumps(ctx context.Context, tx *sql.Tx) error {
	notes, err := readLegacySessionNotes(ctx, tx)
	if err != nil {
		return err
	}
	for _, note := range notes {
		if err := insertLegacySessionDump(ctx, tx, note.projectID, note.sessionID, note.content, note.acknowledgedAt, note.updatedAt); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS session_notes"); err != nil {
		return fmt.Errorf("drop session_notes: %w", err)
	}
	return nil
}

// readLegacySessionNotes loads the rows before any insert runs on the same
// transaction.
func readLegacySessionNotes(ctx context.Context, tx *sql.Tx) ([]legacySessionNote, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT project_id, session_id, content, acknowledged_at, updated_at
		FROM session_notes
		ORDER BY project_id, session_id
	`)
	if err != nil {
		return nil, fmt.Errorf("read session_notes: %w", err)
	}
	defer rows.Close()
	var notes []legacySessionNote
	for rows.Next() {
		var note legacySessionNote
		if err := rows.Scan(&note.projectID, &note.sessionID, &note.content, &note.acknowledgedAt, &note.updatedAt); err != nil {
			return nil, fmt.Errorf("scan session note: %w", err)
		}
		notes = append(notes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read session_notes: %w", err)
	}
	return notes, nil
}

// downSessionNotesToDumps restores an empty session_notes table; the moved
// notes stay in session_dumps.
func downSessionNotesToDumps(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS session_notes (
		    project_id TEXT NOT NULL,
		    session_id TEXT NOT NULL,
		    content TEXT NOT NULL,
		    acknowledged_at TEXT NOT NULL DEFAULT '',
		    updated_at TEXT NOT NULL,
		    PRIMARY KEY (project_id, session_id)
		)
	`); err != nil {
		return fmt.Errorf("restore session_notes: %w", err)
	}
	return nil
}
