package task

import (
	"errors"
	"fmt"
	"strings"
)

// Validate checks everything about the bundle that needs no database: required
// fields, unique IDs, and references that stay inside the bundle and its
// project. A store still checks who owns the rows it is about to replace.
func (b ImportBundle) Validate() error {
	if strings.TrimSpace(b.ProjectID) == "" {
		return errors.New("import project ID is required")
	}
	initiatives, err := b.validateInitiatives()
	if err != nil {
		return err
	}
	tasks, err := b.validateTasks(initiatives)
	if err != nil {
		return err
	}
	if err := b.validateDependencies(tasks); err != nil {
		return err
	}
	if err := b.validateAnnotations(tasks); err != nil {
		return err
	}
	if err := b.validateHistory(initiatives, tasks); err != nil {
		return err
	}
	if err := b.validateSessions(initiatives, tasks); err != nil {
		return err
	}
	return b.validateIssues()
}

// idSet holds the IDs of one record kind.
type idSet map[string]struct{}

func (s idSet) has(id string) bool {
	_, exists := s[id]
	return exists
}

func (b ImportBundle) validateInitiatives() (idSet, error) {
	ids := make(idSet, len(b.Initiatives))
	for _, initiative := range b.Initiatives {
		if initiative.ID == "" || initiative.ProjectID != b.ProjectID || initiative.Name == "" {
			return nil, fmt.Errorf("invalid imported initiative %q", initiative.Name)
		}
		if ids.has(initiative.ID) {
			return nil, fmt.Errorf("duplicate imported initiative %q", initiative.ID)
		}
		ids[initiative.ID] = struct{}{}
	}
	return ids, nil
}

func (b ImportBundle) validateTasks(initiatives idSet) (idSet, error) {
	ids := make(idSet, len(b.Tasks))
	for _, current := range b.Tasks {
		if current.ID == "" || current.InitiativeID == "" || current.Description == "" {
			return nil, errors.New("imported task requires ID, initiative, and description")
		}
		if !initiatives.has(current.InitiativeID) {
			return nil, fmt.Errorf("task %q references unknown initiative %q", current.ID, current.InitiativeID)
		}
		if ids.has(current.ID) {
			return nil, fmt.Errorf("duplicate imported task %q", current.ID)
		}
		if _, err := NormalizeBucket(current.Bucket); err != nil {
			return nil, fmt.Errorf("task %q: %w", current.ID, err)
		}
		if !current.Mode.Valid() {
			return nil, fmt.Errorf("task %q has invalid mode %d", current.ID, current.Mode)
		}
		if current.Priority != "L" && current.Priority != "M" && current.Priority != "H" {
			return nil, fmt.Errorf("task %q has invalid priority %q", current.ID, current.Priority)
		}
		ids[current.ID] = struct{}{}
	}
	return ids, nil
}

func (b ImportBundle) validateDependencies(tasks idSet) error {
	for _, dependency := range b.Dependencies {
		if dependency.TaskID == dependency.DependsOnID {
			return fmt.Errorf("task %q depends on itself", dependency.TaskID)
		}
		if !tasks.has(dependency.TaskID) {
			return fmt.Errorf("dependency task %q is not in the import", dependency.TaskID)
		}
		if !tasks.has(dependency.DependsOnID) {
			return fmt.Errorf("dependency target %q is not in the import", dependency.DependsOnID)
		}
	}
	return nil
}

func (b ImportBundle) validateAnnotations(tasks idSet) error {
	for _, annotation := range b.Annotations {
		if !tasks.has(annotation.TaskID) {
			return fmt.Errorf("annotation task %q is not in the import", annotation.TaskID)
		}
		if annotation.Kind == "" || annotation.Body == "" || annotation.CreatedAt == "" {
			return fmt.Errorf("annotation for task %q is incomplete", annotation.TaskID)
		}
	}
	return nil
}

func (b ImportBundle) validateHistory(initiatives idSet, tasks idSet) error {
	for _, event := range b.History {
		if event.TaskID == "" && event.InitiativeID == "" {
			return errors.New("history event requires task or initiative ID")
		}
		if event.TaskID != "" && !tasks.has(event.TaskID) {
			return fmt.Errorf("history event task %q is not in the import", event.TaskID)
		}
		if event.InitiativeID != "" && !initiatives.has(event.InitiativeID) {
			return fmt.Errorf("history event initiative %q is not in the import", event.InitiativeID)
		}
		if event.Source == "" || event.SourceEventID == "" || event.EventType == "" || event.OccurredAt == "" {
			return fmt.Errorf("history event %q is incomplete", event.ID)
		}
	}
	return nil
}

func (b ImportBundle) validateSessions(initiatives idSet, tasks idSet) error {
	for _, session := range b.Sessions {
		state := session.State
		if state.ProjectID != b.ProjectID || state.SessionID == "" {
			return fmt.Errorf("session %q crosses import project boundary", state.SessionID)
		}
		if state.InitiativeID != "" && !initiatives.has(state.InitiativeID) {
			return fmt.Errorf("session %q references unknown initiative %q", state.SessionID, state.InitiativeID)
		}
		if state.FocusedTaskID != "" && !tasks.has(state.FocusedTaskID) {
			return fmt.Errorf("session %q references unknown task %q", state.SessionID, state.FocusedTaskID)
		}
		for _, entry := range state.TaskStack {
			if !tasks.has(entry.TaskID) {
				return fmt.Errorf("session %q stack references unknown task %q", state.SessionID, entry.TaskID)
			}
		}
	}
	for _, note := range b.SessionNotes {
		if note.ProjectID != b.ProjectID || note.SessionID == "" || note.Content == "" || note.UpdatedAt == "" {
			return fmt.Errorf("session note %q is incomplete or crosses import project boundary", note.SessionID)
		}
	}
	return nil
}

func (b ImportBundle) validateIssues() error {
	for _, issue := range b.Issues {
		if issue.Severity != IssueWarning && issue.Severity != IssueError {
			return fmt.Errorf("migration issue has invalid severity %q", issue.Severity)
		}
		if strings.TrimSpace(issue.Message) == "" {
			return errors.New("migration issue message cannot be empty")
		}
	}
	return nil
}
