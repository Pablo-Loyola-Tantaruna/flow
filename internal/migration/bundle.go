package migration

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jacazul-ai/flow/internal/task"
)

// Snapshot is the legacy state one migration reads.
type Snapshot struct {
	ProjectID string
	Tasks     []LegacyTask
	// Sessions is the optional legacy focus and handoff state.
	Sessions []LegacySession
	// Map holds the optional explicit mappings of legacy prefixes.
	Map LegacyMap
}

// BuildBundle maps a snapshot to native records. A record it cannot map
// completely becomes an issue of the bundle; only a snapshot without a usable
// identity is an error.
func BuildBundle(snapshot Snapshot) (task.ImportBundle, error) {
	projectID := strings.TrimSpace(snapshot.ProjectID)
	if projectID == "" {
		return task.ImportBundle{}, errors.New("project ID is required")
	}
	references, err := indexTasks(snapshot.Tasks)
	if err != nil {
		return task.ImportBundle{}, err
	}

	builder := bundleBuilder{
		legacyMap:     snapshot.Map,
		bundle:        task.ImportBundle{ProjectID: projectID},
		initiativeIDs: make(map[string]string),
	}
	builder.addInitiatives(snapshot.Tasks)
	for _, current := range snapshot.Tasks {
		builder.addTask(current)
	}
	builder.addDependencies(snapshot.Tasks, references)
	if err := builder.addSessions(snapshot.Sessions); err != nil {
		return task.ImportBundle{}, err
	}
	return builder.bundle, nil
}

// taskReferences resolves the ways a legacy task names another one.
type taskReferences struct {
	byReference map[string]string
	byUUID      map[string]struct{}
}

func indexTasks(source []LegacyTask) (taskReferences, error) {
	references := taskReferences{
		byReference: make(map[string]string, len(source)*2),
		byUUID:      make(map[string]struct{}, len(source)),
	}
	for _, current := range source {
		uuid := strings.TrimSpace(current.UUID)
		if uuid == "" {
			return taskReferences{}, errors.New("source task UUID cannot be empty")
		}
		if _, exists := references.byUUID[uuid]; exists {
			return taskReferences{}, fmt.Errorf("duplicate source task UUID %q", uuid)
		}
		references.byUUID[uuid] = struct{}{}
		references.byReference[uuid] = uuid
		if current.ID <= 0 {
			continue
		}
		key := strconv.FormatInt(current.ID, 10)
		if previous, exists := references.byReference[key]; exists && previous != uuid {
			return taskReferences{}, fmt.Errorf("duplicate source task numeric ID %s", key)
		}
		references.byReference[key] = uuid
	}
	return references, nil
}

// bundleBuilder collects the native records and the issues found on the way.
type bundleBuilder struct {
	legacyMap     LegacyMap
	bundle        task.ImportBundle
	initiativeIDs map[string]string
}

func (b *bundleBuilder) warn(format string, args ...any) {
	b.addIssue(task.IssueWarning, format, args...)
}

func (b *bundleBuilder) fail(format string, args ...any) {
	b.addIssue(task.IssueError, format, args...)
}

func (b *bundleBuilder) addIssue(severity string, format string, args ...any) {
	b.bundle.Issues = append(b.bundle.Issues, task.MigrationIssue{Severity: severity, Message: fmt.Sprintf(format, args...)})
}

// timestamp normalizes one source time. A bad value is an issue and reads as
// empty, so the caller applies the same default as for a missing one.
func (b *bundleBuilder) timestamp(taskID string, field string, value string) string {
	normalized, err := normalizeTimestamp(value)
	if err != nil {
		b.fail("task %s %s: %v", taskID, field, err)
	}
	return normalized
}

func (b *bundleBuilder) date(taskID string, field string, value string) string {
	normalized, err := normalizeDate(value)
	if err != nil {
		b.fail("task %s %s: %v", taskID, field, err)
	}
	return normalized
}

// addInitiatives derives the initiatives from the task projects, in order of
// first use. One is completed when all its tasks are, and in backlog when an
// open one has a task marked so.
func (b *bundleBuilder) addInitiatives(source []LegacyTask) {
	type taskState struct{ open, backlog bool }
	names := make([]string, 0)
	states := make(map[string]taskState)
	for _, current := range source {
		name, _ := sourceInitiative(current.Project)
		state, exists := states[name]
		if !exists {
			names = append(names, name)
		}
		state.open = state.open || (current.Status != "completed" && current.Status != "deleted")
		state.backlog = state.backlog || current.Backlog == 1
		states[name] = state
	}
	for _, name := range names {
		status := task.InitiativeCompleted
		if states[name].open {
			status = task.InitiativeActive
			if states[name].backlog {
				status = task.InitiativeBacklog
			}
		}
		id := deterministicID(b.bundle.ProjectID, name)
		b.initiativeIDs[name] = id
		b.bundle.Initiatives = append(b.bundle.Initiatives, task.ImportedInitiative{
			ID:        id,
			ProjectID: b.bundle.ProjectID,
			Name:      name,
			Status:    status,
			CreatedAt: migrationTimestamp(),
			UpdatedAt: migrationTimestamp(),
		})
	}
}

// addTask maps one task with its annotations and history.
func (b *bundleBuilder) addTask(source LegacyTask) {
	initiative, bucket := sourceInitiative(source.Project)
	imported := task.ImportedTask{
		ID:             source.UUID,
		InitiativeID:   b.initiativeIDs[initiative],
		Bucket:         bucket,
		ExternalTicket: strings.TrimSpace(source.ExternalTicket),
		Urgency:        source.Urgency,
	}

	imported.CreatedAt = b.timestamp(source.UUID, "entry", source.Entry)
	if imported.CreatedAt == "" {
		imported.CreatedAt = migrationTimestamp()
	}
	imported.UpdatedAt = b.timestamp(source.UUID, "modified", source.Modified)
	if imported.UpdatedAt == "" {
		imported.UpdatedAt = imported.CreatedAt
	}

	var warning, fullTitle string
	imported.Description, imported.Mode, warning, fullTitle = migrateDescription(source.Description, b.legacyMap)
	if warning != "" {
		b.warn("task %s: %s", source.UUID, warning)
	}
	if fullTitle != "" {
		imported.Metadata = task.TaskMetadata{Description: fullTitle, Fixmes: []string{"FIXME: <truncated:50>"}}
	}

	imported.DueAt = b.date(source.UUID, "due", source.Due)
	imported.WaitUntil = b.date(source.UUID, "wait", source.Wait)
	imported.StartedAt = b.timestamp(source.UUID, "start", source.Start)
	imported.CompletedAt = b.timestamp(source.UUID, "end", source.End)

	tags, discarded := migrateTags(source.Tags)
	imported.Tags = tags
	imported.Status = b.status(source, imported.StartedAt != "")
	if discarded || strings.EqualFold(source.Status, "deleted") {
		imported.Status = task.Completed
		imported.Disposition = "discarded"
	}
	imported.Priority = b.priority(source)

	outcome := b.addAnnotations(source, imported.CreatedAt)
	imported.Outcome = strings.TrimSpace(source.Outcome)
	if imported.Outcome == "" {
		imported.Outcome = outcome
	}
	b.addHistory(source, imported)
	b.bundle.Tasks = append(b.bundle.Tasks, imported)
}

func (b *bundleBuilder) status(source LegacyTask, started bool) task.Status {
	switch strings.ToLower(strings.TrimSpace(source.Status)) {
	case "completed", "deleted":
		return task.Completed
	case "pending", "waiting", "recurring":
		if started {
			return task.Active
		}
	default:
		b.warn("task %s: unknown status %q mapped to pending", source.UUID, source.Status)
	}
	return task.Pending
}

func (b *bundleBuilder) priority(source LegacyTask) string {
	switch priority := strings.ToUpper(strings.TrimSpace(source.Priority)); priority {
	case "L", "M", "H":
		return priority
	case "":
	default:
		b.warn("task %s: unknown priority %q defaulted to M", source.UUID, source.Priority)
	}
	return "M"
}

// addAnnotations maps the annotations of a task and returns the first OUTCOME.
func (b *bundleBuilder) addAnnotations(source LegacyTask, taskCreatedAt string) string {
	outcome := ""
	for _, annotation := range source.Annotations {
		kind, body, warning := migrateAnnotation(annotation.Description, b.legacyMap)
		if warning != "" {
			b.warn("task %s: %s", source.UUID, warning)
		}
		createdAt := b.timestamp(source.UUID, "annotation", annotation.Entry)
		if createdAt == "" {
			createdAt = taskCreatedAt
		}
		b.bundle.Annotations = append(b.bundle.Annotations, task.ImportedAnnotation{
			TaskID:    source.UUID,
			Kind:      kind,
			Body:      body,
			CreatedAt: createdAt,
		})
		if kind == "OUTCOME" && outcome == "" {
			outcome = body
		}
	}
	return outcome
}

func (b *bundleBuilder) addHistory(source LegacyTask, imported task.ImportedTask) {
	for _, event := range source.History {
		if strings.TrimSpace(event.SourceEventID) == "" || strings.TrimSpace(event.EventType) == "" {
			b.fail("task %s history event is missing source ID or type", source.UUID)
			continue
		}
		occurredAt := b.timestamp(source.UUID, "history", event.OccurredAt)
		if occurredAt == "" {
			occurredAt = imported.CreatedAt
		}
		b.bundle.History = append(b.bundle.History, task.HistoryEvent{
			TaskID:        source.UUID,
			InitiativeID:  imported.InitiativeID,
			Source:        "taskchampion",
			SourceEventID: strings.TrimSpace(event.SourceEventID),
			Sequence:      event.Sequence,
			EventType:     strings.ToLower(strings.TrimSpace(event.EventType)),
			Property:      strings.TrimSpace(event.Property),
			OldValue:      event.OldValue,
			NewValue:      event.NewValue,
			OccurredAt:    occurredAt,
			Actor:         strings.TrimSpace(event.Actor),
			SessionID:     strings.TrimSpace(event.SessionID),
		})
	}
}

func (b *bundleBuilder) addDependencies(source []LegacyTask, references taskReferences) {
	seen := make(map[task.ImportedDependency]struct{})
	for _, current := range source {
		names, err := dependencyReferences(current.Depends)
		if err != nil {
			b.fail("task %s dependencies: %v", current.UUID, err)
			continue
		}
		for _, name := range names {
			dependsOnID, err := references.resolve(name)
			if err != nil {
				b.fail("task %s dependency %q: %v", current.UUID, name, err)
				continue
			}
			if dependsOnID == current.UUID {
				b.fail("task %s depends on itself", current.UUID)
				continue
			}
			dependency := task.ImportedDependency{TaskID: current.UUID, DependsOnID: dependsOnID}
			if _, exists := seen[dependency]; exists {
				continue
			}
			seen[dependency] = struct{}{}
			b.bundle.Dependencies = append(b.bundle.Dependencies, dependency)
		}
	}
}

func (r taskReferences) resolve(reference string) (string, error) {
	if uuid, ok := r.byReference[reference]; ok {
		return uuid, nil
	}
	matches := make([]string, 0, 1)
	for uuid := range r.byUUID {
		if strings.HasPrefix(uuid, reference) {
			matches = append(matches, uuid)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("ambiguous source reference")
	}
	return "", fmt.Errorf("unresolved source reference")
}

// addSessions maps the legacy focus and handoff note of each session.
func (b *bundleBuilder) addSessions(sessions []LegacySession) error {
	taskIDs := make(map[string]string, len(b.bundle.Tasks))
	for _, current := range b.bundle.Tasks {
		taskIDs[current.ID] = current.ID
	}
	for _, source := range sessions {
		sessionID := strings.TrimSpace(source.SessionID)
		if sessionID == "" {
			return fmt.Errorf("legacy session ID cannot be empty")
		}
		b.bundle.Sessions = append(b.bundle.Sessions, task.ImportedSession{
			State:     b.focusState(sessionID, source.Focus, taskIDs),
			UpdatedAt: source.NoteUpdatedAt,
		})
		if source.NoteContent == "" {
			continue
		}
		updatedAt := source.NoteUpdatedAt
		if updatedAt == "" {
			updatedAt = migrationTimestamp()
		}
		b.bundle.SessionNotes = append(b.bundle.SessionNotes, task.ImportedSessionNote{
			ProjectID:      b.bundle.ProjectID,
			SessionID:      sessionID,
			Content:        source.NoteContent,
			AcknowledgedAt: source.NoteAcknowledged,
			UpdatedAt:      updatedAt,
		})
	}
	return nil
}

func (b *bundleBuilder) focusState(sessionID string, focus LegacyFocusState, taskIDs map[string]string) task.FocusState {
	plan := strings.TrimSpace(focus.FocusedPlan)
	if plan == "" {
		plan = strings.TrimSpace(focus.FocusedIni)
	}
	initiativeID := b.initiativeIDs[plan]
	if plan != "" && initiativeID == "" {
		b.warn("session %s: focused initiative %q not found", sessionID, plan)
	}
	focusedTask, warning := resolveTaskReference(focus.FocusedTaskUUID, taskIDs)
	if warning != "" {
		b.warn("session %s: %s", sessionID, warning)
	}
	state := task.FocusState{
		ProjectID:       b.bundle.ProjectID,
		SessionID:       sessionID,
		InitiativeID:    initiativeID,
		FocusedTaskID:   focusedTask,
		TaskStack:       []task.FocusEntry{},
		PlansOfInterest: append([]string(nil), focus.PlansOfInterest...),
	}
	if len(state.PlansOfInterest) == 0 {
		state.PlansOfInterest = append(state.PlansOfInterest, focus.InisOfInterest...)
	}
	for _, entry := range focus.TaskTrack {
		taskID, warning := resolveTaskReference(entry.UUID, taskIDs)
		if warning != "" {
			b.warn("session %s: %s", sessionID, warning)
			continue
		}
		plan := strings.TrimSpace(entry.Plan)
		if plan == "" {
			plan = strings.TrimSpace(entry.Ini)
		}
		state.TaskStack = append(state.TaskStack, task.FocusEntry{TaskID: taskID, InitiativeID: b.initiativeIDs[plan]})
	}
	return state
}
