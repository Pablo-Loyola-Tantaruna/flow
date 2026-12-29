package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jacazul-ai/flow/internal/task"
)

// querier is the read side shared by the database and a transaction.
type querier interface {
	queryContext
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// change runs one write in a transaction and keeps all of it or nothing. The
// operation names the change in errors.
func (s *Store) change(ctx context.Context, operation string, write func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s: %w", operation, err)
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", operation, err)
	}
	return nil
}

// changeTask runs one task mutation in a transaction. The task is read inside
// it, and transactions take the write lock when they begin, so change decides
// on the state it is about to replace.
func (s *Store) changeTask(ctx context.Context, taskID string, operation string, change func(tx *sql.Tx, current task.Task) error) error {
	return s.change(ctx, operation, func(tx *sql.Tx) error {
		current, err := getTask(ctx, tx, taskID)
		if err != nil {
			return err
		}
		return change(tx, current)
	})
}
