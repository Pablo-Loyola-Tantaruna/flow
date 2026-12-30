package task

import (
	"strings"
	"testing"
)

func validBundle() ImportBundle {
	return ImportBundle{
		ProjectID:   "p",
		Initiatives: []ImportedInitiative{{ID: "i", ProjectID: "p", Name: "ini"}},
		Tasks: []ImportedTask{
			{ID: "a", InitiativeID: "i", Description: "A", Priority: "M"},
			{ID: "b", InitiativeID: "i", Description: "B", Priority: "M"},
		},
		Dependencies: []ImportedDependency{{TaskID: "b", DependsOnID: "a"}},
		Annotations:  []ImportedAnnotation{{TaskID: "a", Kind: "NOTE", Body: "x", CreatedAt: "t"}},
		History: []HistoryEvent{{
			TaskID: "a", InitiativeID: "i", Source: "s", SourceEventID: "e", EventType: "create", OccurredAt: "t",
		}},
		Sessions: []ImportedSession{{State: FocusState{
			ProjectID: "p", SessionID: "s", InitiativeID: "i", FocusedTaskID: "a",
			TaskStack: []FocusEntry{{TaskID: "b", InitiativeID: "i"}},
		}}},
		SessionNotes: []ImportedSessionNote{{ProjectID: "p", SessionID: "s", Content: "c", UpdatedAt: "t"}},
		Issues:       []MigrationIssue{{Severity: IssueWarning, Message: "m"}},
	}
}

func TestImportBundleValidate(t *testing.T) {
	t.Parallel()

	if err := validBundle().Validate(); err != nil {
		t.Fatalf("valid bundle: %v", err)
	}
	for _, tc := range []struct {
		name  string
		spoil func(*ImportBundle)
		want  string
	}{
		{"no project", func(b *ImportBundle) { b.ProjectID = " " }, "project ID is required"},
		{"foreign initiative", func(b *ImportBundle) { b.Initiatives[0].ProjectID = "other" }, "invalid imported initiative"},
		{"duplicate initiative", func(b *ImportBundle) { b.Initiatives = append(b.Initiatives, b.Initiatives[0]) }, "duplicate imported initiative"},
		{"empty task", func(b *ImportBundle) { b.Tasks[0].Description = "" }, "requires ID, initiative, and description"},
		{"task initiative", func(b *ImportBundle) { b.Tasks[0].InitiativeID = "x" }, "references unknown initiative"},
		{"duplicate task", func(b *ImportBundle) { b.Tasks[1].ID = "a" }, "duplicate imported task"},
		{"bucket", func(b *ImportBundle) { b.Tasks[0].Bucket = "attic" }, `task "a": `},
		{"mode", func(b *ImportBundle) { b.Tasks[0].Mode = 999 }, "invalid mode"},
		{"priority", func(b *ImportBundle) { b.Tasks[0].Priority = "X" }, "invalid priority"},
		{"self dependency", func(b *ImportBundle) { b.Dependencies[0].DependsOnID = "b" }, "depends on itself"},
		{"dependency task", func(b *ImportBundle) { b.Dependencies[0].TaskID = "x" }, "dependency task"},
		{"dependency target", func(b *ImportBundle) { b.Dependencies[0].DependsOnID = "x" }, "dependency target"},
		{"annotation task", func(b *ImportBundle) { b.Annotations[0].TaskID = "x" }, "annotation task"},
		{"annotation body", func(b *ImportBundle) { b.Annotations[0].Body = "" }, "is incomplete"},
		{"history owner", func(b *ImportBundle) { b.History[0].TaskID, b.History[0].InitiativeID = "", "" }, "requires task or initiative ID"},
		{"history task", func(b *ImportBundle) { b.History[0].TaskID = "x" }, "history event task"},
		{"history initiative", func(b *ImportBundle) { b.History[0].InitiativeID = "x" }, "history event initiative"},
		{"history source", func(b *ImportBundle) { b.History[0].Source = "" }, "is incomplete"},
		{"foreign session", func(b *ImportBundle) { b.Sessions[0].State.ProjectID = "other" }, "crosses import project boundary"},
		{"session initiative", func(b *ImportBundle) { b.Sessions[0].State.InitiativeID = "x" }, "references unknown initiative"},
		{"session task", func(b *ImportBundle) { b.Sessions[0].State.FocusedTaskID = "x" }, "references unknown task"},
		{"session stack", func(b *ImportBundle) { b.Sessions[0].State.TaskStack[0].TaskID = "x" }, "stack references unknown task"},
		{"foreign note", func(b *ImportBundle) { b.SessionNotes[0].ProjectID = "other" }, "session note"},
		{"severity", func(b *ImportBundle) { b.Issues[0].Severity = "INFO" }, "invalid severity"},
		{"issue message", func(b *ImportBundle) { b.Issues[0].Message = " " }, "message cannot be empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle := validBundle()
			tc.spoil(&bundle)
			if err := bundle.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want an error with %q", err, tc.want)
			}
		})
	}
}
