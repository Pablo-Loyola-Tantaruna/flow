package contracttest

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func countSessionRows(t *testing.T, path string, table string, sessionID string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE session_id = ?", sessionID).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestFocusBackKeepsSessionDumps(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "focus-back", "First")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, output)
	}
	taskID := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(taskID) != 2 {
		t.Fatalf("plan output = %q, want a task UUID", output)
	}
	if output, err := runFlow(t, harness, "focus", "ind", "task", taskID[1]); err != nil {
		t.Fatalf("focus ind task: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "dump")
	if err != nil {
		t.Fatalf("session dump: %v\n%s", err, output)
	}
	dumpID := regexp.MustCompile(`Session dump draft ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(dumpID) != 2 {
		t.Fatalf("session dump = %q, want draft UUID", output)
	}
	if output, err := runFlow(t, harness, "session", "finalize", dumpID[1], "--actions", "Resume the first task"); err != nil {
		t.Fatalf("finalize dump: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "back"); err != nil || !strings.Contains(output, "Switched back to global focus") {
		t.Fatalf("focus back = %q, err %v; want global fallback", output, err)
	}

	if got := countSessionRows(t, harness.DatabasePath, "session_dumps", "session"); got != 1 {
		t.Fatalf("session dumps after focus back = %d, want the dump kept", got)
	}
	if got := sessionScope(t, harness, "session"); got != "global" {
		t.Fatalf("session scope after focus back = %q, want the session tracked in the global focus", got)
	}
	if got := focusedTask(t, harness); got != "none" {
		t.Fatalf("session focus after focus back = %s, want the empty global focus", got)
	}
	if got := countSessionRows(t, harness.DatabasePath, "cache_entries", "session"); got != 0 {
		t.Fatalf("session cache rows after focus back = %d, want the derived cache cleared", got)
	}
	// The dump belongs to the session's independent scope: back in the global
	// focus it is out of reach, and a new independent focus delivers it again.
	output, err = runFlow(t, harness, "session", "resume")
	if err != nil || strings.Contains(output, "Resume the first task") {
		t.Fatalf("session resume after focus back = %q, err %v; want the global scope", output, err)
	}
	if output, err := runFlow(t, harness, "focus", "ind", "task", taskID[1]); err != nil {
		t.Fatalf("focus ind task again: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "session", "resume")
	if err != nil || !strings.Contains(output, "SESSION HANDOFF") || !strings.Contains(output, "Resume the first task") {
		t.Fatalf("session resume after focus ind = %q, err %v; want the pending dump", output, err)
	}
}
