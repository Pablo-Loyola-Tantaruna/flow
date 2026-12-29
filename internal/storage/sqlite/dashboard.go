package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jacazul-ai/flow/internal/task"
)

// ListInitiatives returns dashboard summaries for one project.
func (s *Store) ListInitiatives(ctx context.Context, projectID string, includeBacklog bool, includeCompleted bool) ([]task.InitiativeSummary, error) {
	summaries, _, err := s.ListInitiativesWithTasks(ctx, projectID, includeBacklog, includeCompleted)
	return summaries, err
}

// ListInitiativesWithTasks returns dashboard summaries and the project task
// snapshot used to calculate them. Callers that render more dashboard sections
// can reuse the snapshot instead of listing tasks again.
func (s *Store) ListInitiativesWithTasks(ctx context.Context, projectID string, includeBacklog bool, includeCompleted bool) ([]task.InitiativeSummary, []task.Task, error) {
	initiatives, err := s.listInitiatives(ctx, projectID, includeBacklog, includeCompleted)
	if err != nil {
		return nil, nil, err
	}
	tasks, err := s.ListTasks(ctx, projectID, "")
	if err != nil {
		return nil, nil, err
	}
	return summarizeInitiatives(initiatives, tasks), tasks, nil
}

func (s *Store) listInitiatives(ctx context.Context, projectID string, includeBacklog bool, includeCompleted bool) ([]task.Initiative, error) {
	if projectID == "" {
		return nil, errors.New("project ID is required")
	}
	query := `
		SELECT id, project_id, name, status, external_ticket, metadata_json
		FROM initiatives
		WHERE project_id = ?
	`
	args := []any{projectID}
	if !includeBacklog {
		query += " AND status <> ?"
		args = append(args, task.InitiativeBacklog)
	}
	if !includeCompleted {
		query += " AND status <> ?"
		args = append(args, task.InitiativeCompleted)
	}
	query += " ORDER BY name"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list initiatives: %w", err)
	}
	defer rows.Close()

	var initiatives []task.Initiative
	for rows.Next() {
		var initiative task.Initiative
		var status string
		var metadataJSON string
		if err := rows.Scan(
			&initiative.ID,
			&initiative.ProjectID,
			&initiative.Name,
			&status,
			&initiative.ExternalTicket,
			&metadataJSON,
		); err != nil {
			return nil, fmt.Errorf("scan initiative: %w", err)
		}
		initiative.Status = task.InitiativeStatus(status)
		initiative.Metadata, err = decodeInitiativeMetadata(metadataJSON)
		if err != nil {
			return nil, fmt.Errorf("decode initiative metadata: %w", err)
		}
		initiatives = append(initiatives, initiative)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate initiatives: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close initiative rows: %w", err)
	}
	return initiatives, nil
}

// SetInitiativeStatus pauses an initiative or returns it to its derived status.
func (s *Store) SetInitiativeStatus(ctx context.Context, projectID string, name string, status task.InitiativeStatus) error {
	initiative, err := s.FindInitiative(ctx, projectID, name)
	if err != nil {
		return err
	}
	if status != task.InitiativeActive && status != task.InitiativeBacklog {
		return fmt.Errorf("initiative status %q cannot be set by this command", status)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin initiative status: %w", err)
	}
	defer tx.Rollback()
	if status == task.InitiativeActive {
		// Work may have finished while the initiative was paused.
		status, err = derivedInitiativeStatus(ctx, tx, initiative.ID)
		if err != nil {
			return err
		}
	}
	now := timestamp()
	if _, err := tx.ExecContext(ctx, `
		UPDATE initiatives SET status = ?, updated_at = ? WHERE id = ?
	`, status, now, initiative.ID); err != nil {
		return fmt.Errorf("set initiative status: %w", err)
	}
	if err := appendHistoryEvent(ctx, tx, task.HistoryEvent{
		InitiativeID: initiative.ID,
		EventType:    "update",
		Property:     "status",
		OldValue:     string(initiative.Status),
		NewValue:     string(status),
		OccurredAt:   now,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit initiative status: %w", err)
	}
	return nil
}

func summarizeInitiatives(initiatives []task.Initiative, tasks []task.Task) []task.InitiativeSummary {
	tasksByInitiative := make(map[string][]task.Task, len(initiatives))
	for _, current := range tasks {
		tasksByInitiative[current.InitiativeID] = append(tasksByInitiative[current.InitiativeID], current)
	}

	byID := task.ByID(tasks)
	now := time.Now()
	summaries := make([]task.InitiativeSummary, 0, len(initiatives))
	for _, initiative := range initiatives {
		summary := task.InitiativeSummary{Initiative: initiative}
		for _, current := range tasksByInitiative[initiative.ID] {
			switch current.Status {
			case task.Pending:
				summary.Pending++
				if current.Bucket == task.BucketActive && task.ReadinessOf(current, byID, now) == task.ReadinessBlocked {
					summary.Blocked++
				}
			case task.Active:
				summary.Active++
			case task.Completed:
				summary.Completed++
			}
		}
		summaries = append(summaries, summary)
	}
	return summaries
}

// refreshInitiativeStatus derives the status of an initiative from its tasks,
// inside the transaction that changed them. A backlog initiative stays paused
// until activate, whatever happens to its tasks.
func refreshInitiativeStatus(ctx context.Context, tx *sql.Tx, initiativeID string) error {
	derived, err := derivedInitiativeStatus(ctx, tx, initiativeID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE initiatives SET status = ?, updated_at = ?
		WHERE id = ? AND status NOT IN (?, ?)
	`, derived, timestamp(), initiativeID, derived, task.InitiativeBacklog); err != nil {
		return fmt.Errorf("refresh initiative status: %w", err)
	}
	return nil
}

// derivedInitiativeStatus is completed when the initiative has tasks and all
// of them are completed, and active otherwise.
func derivedInitiativeStatus(ctx context.Context, tx *sql.Tx, initiativeID string) (task.InitiativeStatus, error) {
	var total, completed int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(CASE WHEN status = ? THEN 1 END)
		FROM tasks WHERE initiative_id = ?
	`, task.Completed, initiativeID).Scan(&total, &completed); err != nil {
		return "", fmt.Errorf("count initiative tasks: %w", err)
	}
	if total > 0 && completed == total {
		return task.InitiativeCompleted, nil
	}
	return task.InitiativeActive, nil
}
