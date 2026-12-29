package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

type queryContext interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func listTaskTags(ctx context.Context, queryer queryContext, taskIDs []string) (map[string][]string, error) {
	tagsByTask := make(map[string][]string, len(taskIDs))
	if len(taskIDs) == 0 {
		return tagsByTask, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(taskIDs)), ",")
	args := make([]any, len(taskIDs))
	for index, taskID := range taskIDs {
		args[index] = taskID
	}
	rows, err := queryer.QueryContext(ctx, `
		SELECT task_id, tag
		FROM task_tags
		WHERE task_id IN (`+placeholders+`)
		ORDER BY task_id, tag
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("list task tags: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var taskID, tag string
		if err := rows.Scan(&taskID, &tag); err != nil {
			return nil, fmt.Errorf("scan task tag: %w", err)
		}
		tagsByTask[taskID] = append(tagsByTask[taskID], tag)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task tags: %w", err)
	}
	return tagsByTask, nil
}

func replaceTaskTags(ctx context.Context, tx *sql.Tx, taskID string, tags []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_tags WHERE task_id = ?`, taskID); err != nil {
		return fmt.Errorf("clear tags for task %s: %w", taskID, err)
	}
	for _, tag := range task.NormalizeTags(tags) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO task_tags (task_id, tag)
			VALUES (?, ?)
		`, taskID, tag); err != nil {
			return fmt.Errorf("insert tag %q for task %s: %w", tag, taskID, err)
		}
	}
	return nil
}

// updateTaskTags adds and removes stored tags on one task.
func updateTaskTags(ctx context.Context, tx *sql.Tx, taskID string, add []string, remove []string) error {
	add = task.NormalizeTags(add)
	remove = task.NormalizeTags(remove)
	for _, tag := range remove {
		if slices.Contains(add, tag) {
			return fmt.Errorf("tag %q cannot be added and removed in one operation", tag)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM task_tags WHERE task_id = ? AND tag = ?`, taskID, tag); err != nil {
			return fmt.Errorf("remove task tag %q: %w", tag, err)
		}
	}
	for _, tag := range add {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO task_tags (task_id, tag) VALUES (?, ?)`, taskID, tag); err != nil {
			return fmt.Errorf("add task tag %q: %w", tag, err)
		}
	}
	return nil
}

func validateStoredTags(tags []string) error {
	for _, raw := range tags {
		if strings.TrimSpace(raw) == "" {
			return errors.New("task tag cannot be empty")
		}
	}
	return nil
}
