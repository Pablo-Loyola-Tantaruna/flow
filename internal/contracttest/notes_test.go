package contracttest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestExternalTicketInheritanceContracts(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "ticket", "Root", "Child")
	if err != nil {
		t.Fatalf("create ticket plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 2 {
		t.Fatalf("ticket plan output = %q, want two task UUIDs", output)
	}
	root, child := matches[0][1], matches[1][1]

	if output, err := runFlow(t, harness, "ticket", root, "#PARENT-123"); err != nil {
		t.Fatalf("set parent ticket: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "task", child); err != nil {
		t.Fatalf("focus child task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "ticket")
	for _, expected := range []string{
		"[#PARENT-123] Root",
		"[#PARENT-123] Child",
		"Inherited ticket detected (#PARENT-123)",
	} {
		if err != nil || !strings.Contains(output, expected) {
			t.Fatalf("inherited ticket status = %q, err %v; want %q", output, err, expected)
		}
	}
	if output, err := runFlow(t, harness, "commit"); err != nil || !strings.Contains(output, "Refs: #PARENT-123") {
		t.Fatalf("inherited ticket commit = %q, err %v; want parent reference", output, err)
	}

	if output, err := runFlow(t, harness, "ticket", child, "#CHILD-456"); err != nil {
		t.Fatalf("set child ticket: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "ticket", "--force")
	if err != nil || !strings.Contains(output, "[#CHILD-456] Child") {
		t.Fatalf("direct ticket status = %q, err %v; want child ticket", output, err)
	}
}

func TestNoteAndContextContracts(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "context", "Root", "Middle", "Leaf")
	if err != nil {
		t.Fatalf("create context plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 3 {
		t.Fatalf("context plan output = %q, want three task UUIDs", output)
	}
	root, middle, leaf := matches[0][1], matches[1][1], matches[2][1]

	if output, err := runFlow(t, harness, "note", root, "decision", "Root decision"); err != nil {
		t.Fatalf("add decision note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", middle, "research", "Middle research"); err != nil {
		t.Fatalf("add research note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", root, "question", "Why root?"); err != nil {
		t.Fatalf("add question note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", root, "hypothesis", "Root may explain it"); err != nil {
		t.Fatalf("add hypothesis note: %v\n%s", err, output)
	}

	notes, err := runFlow(t, harness, "notes", root)
	if err != nil || !strings.Contains(notes, "DECISION: Root decision") {
		t.Fatalf("notes output = %q, err %v; want decision annotation", notes, err)
	}
	timestampMatch := regexp.MustCompile(`\[([^]]+)\] DECISION: Root decision`).FindStringSubmatch(notes)
	if len(timestampMatch) != 2 {
		t.Fatalf("notes output = %q, want timestamped decision", notes)
	}

	contextOutput, err := runFlow(t, harness, "context", leaf)
	if err != nil || !strings.Contains(contextOutput, "Root") {
		t.Fatalf("context output = %q, err %v; want target context", contextOutput, err)
	}
	if output, err := runFlow(t, harness, "focus", "task", leaf); err != nil {
		t.Fatalf("focus leaf task: %v\n%s", err, output)
	}
	statusOutput, err := runFlow(t, harness, "status", "context")
	for _, expected := range []string{
		"INHERITED CONTEXT",
		"DECISION: Root decision",
		"RESEARCH: Middle research",
		"QUESTION: Why root?",
		"HYPOTHESIS: Root may explain it",
	} {
		if err != nil || !strings.Contains(statusOutput, expected) {
			t.Fatalf("status output = %q, err %v; want %q", statusOutput, err, expected)
		}
	}

	if output, err := runFlow(t, harness, "note", root, "delete", timestampMatch[1]); err != nil {
		t.Fatalf("delete annotation: %v\n%s", err, output)
	}
	remaining, err := runFlow(t, harness, "notes", root)
	if err != nil || strings.Contains(remaining, "Root decision") {
		t.Fatalf("remaining notes = %q, err %v; deleted annotation remains", remaining, err)
	}

	if output, err := runFlow(t, harness, "note", leaf, "note", "Direct context"); err != nil {
		t.Fatalf("add direct note: %v\n%s", err, output)
	}
	contextOutput, err = runFlow(t, harness, "context", leaf)
	if err != nil || !strings.Contains(contextOutput, "NOTE: Direct context") {
		t.Fatalf("direct context output = %q, err %v; want direct note", contextOutput, err)
	}
}

func TestNotesAllowCompletedTasksAndRejectInvalidKinds(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "completed-notes", "Task")
	if err != nil {
		t.Fatalf("create completed-notes plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]

	if output, err := runFlow(t, harness, "note", taskID, "invalid", "Message"); err == nil || !strings.Contains(output, "ACTION: Use one of the allowed semantic types") {
		t.Fatalf("invalid note output = %q, err %v; want actionable error", output, err)
	}
	if output, err := runFlow(t, harness, "execute", taskID); err != nil {
		t.Fatalf("execute task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "outcome", taskID, "Completed"); err != nil {
		t.Fatalf("record outcome: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "done", taskID); err != nil {
		t.Fatalf("complete task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "note", "Post-completion note"); err != nil {
		t.Fatalf("add post-completion note: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "notes", taskID); err != nil || !strings.Contains(output, "NOTE: Post-completion note") {
		t.Fatalf("completed task notes = %q, err %v; want note", output, err)
	}
	if output, err := runFlow(t, harness, "ticket", taskID, "#LATE-1"); err == nil || !strings.Contains(output, "already COMPLETED") {
		t.Fatalf("completed task ticket = %q, err %v; want lifecycle protection", output, err)
	}
}
