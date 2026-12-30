package contracttest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestDashboardShowsBlockedWorkAndBacklogLifecycle(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "dashboard", "First", "Second")
	if err != nil {
		t.Fatalf("create dashboard plan: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "ponder")
	if err != nil || !strings.Contains(output, "dashboard | Active: 0 | Ready: 1 | Total: 2") {
		t.Fatalf("ponder = %q, err %v; want the blocked task outside the ready count", output, err)
	}
	output, err = runFlow(t, harness, "tree", "dashboard")
	if err != nil || !strings.Contains(output, "READY") || !strings.Contains(output, "BLOCKED") {
		t.Fatalf("tree = %q, err %v; want dependency markers", output, err)
	}
	if output, err := runFlow(t, harness, "backlog", "dashboard"); err != nil {
		t.Fatalf("backlog dashboard: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "plans")
	if err != nil || strings.Contains(output, "dashboard") {
		t.Fatalf("plans after backlog = %q, err %v; want hidden initiative", output, err)
	}
	output, err = runFlow(t, harness, "plans", "--with-backlog")
	if err != nil || !strings.Contains(output, "dashboard") {
		t.Fatalf("plans with backlog = %q, err %v; want initiative", output, err)
	}
}

func TestActiveBlockedAndOverdueViews(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "views", "Active", "Blocked", "Overdue|testing|2000-01-01")
	if err != nil {
		t.Fatalf("create views plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 3 {
		t.Fatalf("views plan output = %q, want three task UUIDs", output)
	}
	if output, err := runFlow(t, harness, "execute", matches[0][1]); err != nil {
		t.Fatalf("execute active task: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "active")
	if err != nil || !strings.Contains(output, "Active") || strings.Contains(output, "Blocked") {
		t.Fatalf("active view = %q, err %v; want only active task", output, err)
	}
	output, err = runFlow(t, harness, "blocked")
	if err != nil || !strings.Contains(output, "Blocked") || !strings.Contains(output, "Overdue") {
		t.Fatalf("blocked view = %q, err %v; want blocked tasks", output, err)
	}
	output, err = runFlow(t, harness, "overdue")
	if err != nil || !strings.Contains(output, "Overdue") || strings.Contains(output, "Blocked") {
		t.Fatalf("overdue view = %q, err %v; want only overdue task", output, err)
	}
}

func TestDashboardIncludesSessionAndRecentlyClosedContext(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "dashboard", "Active")
	if err != nil {
		t.Fatalf("create dashboard plan: %v\n%s", err, output)
	}
	activeIDs := createdTaskIDs(output)
	if len(activeIDs) != 1 {
		t.Fatalf("dashboard plan output = %q, want one task ID", output)
	}
	for _, args := range [][]string{
		{"focus", "task", activeIDs[0]},
		{"focus", "interest", "add", "dashboard"},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}

	output, err = runFlow(t, harness, "ponder", "--force")
	if err != nil {
		t.Fatalf("render active dashboard: %v\n%s", err, output)
	}
	for _, expected := range []string{
		"SESSION CONTEXT",
		"Interests: dashboard",
		"[PULSE SUMMARY]",
		"[TASK LANDSCAPE]",
		"[TACTICAL READOUT]",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("dashboard output = %q, want %s", output, expected)
		}
	}

	output, err = runFlow(t, harness, "plan", "closed", "Closed task")
	if err != nil {
		t.Fatalf("create closed plan: %v\n%s", err, output)
	}
	closedIDs := createdTaskIDs(output)
	if len(closedIDs) != 1 {
		t.Fatalf("closed plan output = %q, want one task ID", output)
	}
	for _, args := range [][]string{
		{"execute", closedIDs[0]},
		{"outcome", closedIDs[0], "Closed outcome"},
		{"done", closedIDs[0]},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}

	output, err = runFlow(t, harness, "ponder", "--force")
	if err != nil {
		t.Fatalf("render dashboard history: %v\n%s", err, output)
	}
	for _, expected := range []string{"[RECENTLY CLOSED]", "closed", "Closed outcome"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("history output = %q, want %s", output, expected)
		}
	}
}

func TestPonderTableOutputMatchesReferenceColumns(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	if output, err := runFlow(t, harness, "plan", "table-plan", "Task"); err != nil {
		t.Fatalf("create table plan: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "ponder", "--table", "--force")
	if err != nil {
		t.Fatalf("render table dashboard: %v\n%s", err, output)
	}
	if !strings.Contains(output, "| ST | UUID | MODE | PLAN | TAGS | DESCRIPTION | URG |") {
		t.Fatalf("table dashboard = %q, want reference columns", output)
	}
}
