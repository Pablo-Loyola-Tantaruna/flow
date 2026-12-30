package contracttest

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// These contracts pin lifecycle commands that worked before they had a test
// through flow.Run. Each one also proves that the command leaves the same
// initiative of another project untouched.

// pinnedTask is the part of a structured task record the pins read.
type pinnedTask struct {
	ID          string `json:"id"`
	ShortID     string `json:"short_id"`
	Initiative  string `json:"initiative"`
	Bucket      string `json:"bucket"`
	Status      string `json:"status"`
	Disposition string `json:"disposition"`
	Mode        string `json:"mode"`
	Priority    string `json:"priority"`
	DueAt       string `json:"due_at"`
}

// pinFixture creates one single-task initiative in two projects and returns
// the alpha harness, the beta harness and the short ID of each task.
func pinFixture(t *testing.T, initiative string) (*testharness.Harness, *testharness.Harness, string, string) {
	t.Helper()
	alpha := testharness.NewHarness(t, "project-alpha", "session")
	beta := *alpha
	beta.ProjectID = "project-beta"
	alphaIDs := createdTaskIDs(mustFlow(t, alpha, "plan", initiative, "DESIGN|Pinned task"))
	betaIDs := createdTaskIDs(mustFlow(t, &beta, "plan", initiative, "DESIGN|Pinned task"))
	if len(alphaIDs) != 1 || len(betaIDs) != 1 {
		t.Fatalf("pin fixture tasks = %v %v, want one per project", alphaIDs, betaIDs)
	}
	return alpha, &beta, alphaIDs[0], betaIDs[0]
}

// pinnedTasks reads an initiative's tasks through structured status.
func pinnedTasks(t *testing.T, harness *testharness.Harness, initiative string) []pinnedTask {
	t.Helper()
	output := mustFlow(t, harness, "status", initiative, "--format", "json", "--force")
	var report struct {
		Records []pinnedTask `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode status of %s: %v\n%s", initiative, err, output)
	}
	return report.Records
}

func onlyPinnedTask(t *testing.T, harness *testharness.Harness, initiative string) pinnedTask {
	t.Helper()
	tasks := pinnedTasks(t, harness, initiative)
	if len(tasks) != 1 {
		t.Fatalf("%s tasks = %+v, want one", initiative, tasks)
	}
	return tasks[0]
}

func TestPlanDefaultsLeaveNoDueDateAndMediumPriority(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output := mustFlow(t, harness, "plan", "cool-down-test", "DESIGN|Cool task")
	ids := createdTaskIDs(output)
	if len(ids) != 1 || output != "Created task "+ids[0]+": [DESIGN] Cool task\n" {
		t.Fatalf("plan output = %q, want one created DESIGN task", output)
	}
	got := onlyPinnedTask(t, harness, "cool-down-test")
	if got.Initiative != "cool-down-test" || got.Mode != "DESIGN" || got.Priority != "M" || got.DueAt != "" {
		t.Fatalf("plan defaults = %+v, want the hyphenated initiative, DESIGN, priority M and no due date", got)
	}
}

func TestReopenReturnsCompletedWorkToPending(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, betaID := pinFixture(t, "reopen-pin")
	for _, harness := range []*testharness.Harness{alpha, beta} {
		id := alphaID
		if harness == beta {
			id = betaID
		}
		mustFlow(t, harness, "outcome", id, "Done")
		mustFlow(t, harness, "done", id)
	}

	if output := mustFlow(t, alpha, "reopen", alphaID); output != "Reopened task "+alphaID+"\n" {
		t.Fatalf("reopen = %q, want the reopened task", output)
	}
	if got := onlyPinnedTask(t, alpha, "reopen-pin"); got.Status != "pending" {
		t.Fatalf("alpha task after reopen = %+v, want pending", got)
	}
	if got := onlyPinnedTask(t, beta, "reopen-pin"); got.Status != "completed" {
		t.Fatalf("beta task after alpha reopen = %+v, want still completed", got)
	}
	code, _, stderr := run(t, context.Background(), flowEnv(alpha), "reopen", alphaID)
	if code == 0 || !strings.Contains(stderr, "is not completed") {
		t.Fatalf("reopen of pending work = code %d, stderr %q; want a refusal", code, stderr)
	}
}

func TestDiscardClosesWithAuditAndRefusesCompletedWork(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, _ := pinFixture(t, "discard-pin")

	if output := mustFlow(t, alpha, "discard", alphaID); output != "Discarded task "+alphaID+"\n" {
		t.Fatalf("discard = %q, want the discarded task", output)
	}
	got := onlyPinnedTask(t, alpha, "discard-pin")
	if got.Status != "completed" || got.Disposition != "discarded" || got.Bucket != "active" {
		t.Fatalf("alpha task after discard = %+v, want completed, discarded, still in the active bucket", got)
	}
	if notes := mustFlow(t, alpha, "notes", alphaID); !strings.Contains(notes, "OUTCOME: Task discarded: closed without completion.") {
		t.Fatalf("notes after discard = %q, want the audit outcome", notes)
	}
	if got := onlyPinnedTask(t, beta, "discard-pin"); got.Status != "pending" || got.Disposition != "" {
		t.Fatalf("beta task after alpha discard = %+v, want still pending", got)
	}
	code, _, stderr := run(t, context.Background(), flowEnv(alpha), "discard", alphaID)
	if code == 0 || !strings.Contains(stderr, "cannot discard") || !strings.Contains(stderr, "ACTION:") {
		t.Fatalf("discard of completed work = code %d, stderr %q; want an actionable refusal", code, stderr)
	}
}

func TestWaitRemovesTaskFromReadySelection(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, betaID := pinFixture(t, "wait-pin")

	if output := mustFlow(t, alpha, "wait", alphaID, "2099-01-01"); output != "Task "+alphaID+" waiting until 2099-01-01\n" {
		t.Fatalf("wait = %q, want the waiting date", output)
	}
	if output := mustFlow(t, alpha, "next", "wait-pin"); !strings.Contains(output, "No tasks ready.") || strings.Contains(output, alphaID) {
		t.Fatalf("alpha next after wait = %q, want no ready task", output)
	}
	if output := mustFlow(t, beta, "next", "wait-pin"); !strings.Contains(output, betaID) {
		t.Fatalf("beta next after alpha wait = %q, want its own ready task", output)
	}
}

func TestBacklogAndActivateToggleDashboardVisibility(t *testing.T) {
	t.Parallel()

	alpha, beta, _, _ := pinFixture(t, "backlog-pin")

	if output := mustFlow(t, alpha, "backlog", "backlog-pin"); output != "Initiative backlog-pin: backlog\n" {
		t.Fatalf("backlog = %q, want the backlog transition", output)
	}
	if output := mustFlow(t, alpha, "plans", "--force"); strings.Contains(output, "backlog-pin") {
		t.Fatalf("plans after backlog = %q, want the initiative hidden", output)
	}
	if output := mustFlow(t, alpha, "plans", "--with-backlog", "--force"); !strings.Contains(output, "backlog-pin") {
		t.Fatalf("plans --with-backlog = %q, want the backlog initiative", output)
	}
	if output := mustFlow(t, beta, "plans", "--force"); !strings.Contains(output, "[ACTIVE] backlog-pin") {
		t.Fatalf("beta plans after alpha backlog = %q, want its initiative still active", output)
	}

	if output := mustFlow(t, alpha, "activate", "backlog-pin"); output != "Initiative backlog-pin: activate\n" {
		t.Fatalf("activate = %q, want the activate transition", output)
	}
	if output := mustFlow(t, alpha, "plans", "--force"); !strings.Contains(output, "[ACTIVE] backlog-pin") {
		t.Fatalf("plans after activate = %q, want the initiative back", output)
	}
}

func TestStatusPendingFlagHidesCompletedTasks(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	ids := createdTaskIDs(mustFlow(t, harness, "plan", "pending-pin", "First", "Second"))
	if len(ids) != 2 {
		t.Fatalf("plan = %v, want two tasks", ids)
	}
	mustFlow(t, harness, "outcome", ids[0], "Done")
	mustFlow(t, harness, "done", ids[0])

	full := mustFlow(t, harness, "status", "pending-pin", "--force")
	if !strings.Contains(full, "COMPLETED:") || !strings.Contains(full, ids[0]) || !strings.Contains(full, ids[1]) {
		t.Fatalf("status = %q, want both the completed and the pending task", full)
	}
	pending := mustFlow(t, harness, "status", "pending-pin", "--pending")
	if strings.Contains(pending, "COMPLETED:") || strings.Contains(pending, ids[0]) || !strings.Contains(pending, ids[1]) {
		t.Fatalf("status --pending = %q, want only the pending task", pending)
	}
}
