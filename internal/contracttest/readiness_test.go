package contracttest

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// These contracts keep every report in agreement about which tasks are ready
// (#42).

type initiativeCounts struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Pending   int    `json:"pending"`
	Active    int    `json:"active"`
	Completed int    `json:"completed"`
	Blocked   int    `json:"blocked"`
}

func listedInitiatives(t *testing.T, harness *testharness.Harness, flags ...string) map[string]initiativeCounts {
	t.Helper()
	args := append([]string{"plans", "--force", "--format", "json"}, flags...)
	var report struct {
		Records []initiativeCounts `json:"records"`
	}
	output := mustFlow(t, harness, args...)
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode plans: %v\n%s", err, output)
	}
	listed := make(map[string]initiativeCounts, len(report.Records))
	for _, current := range report.Records {
		listed[current.Name] = current
	}
	return listed
}

// reportedUrgency reads the urgency of one task from a structured report.
func reportedUrgency(t *testing.T, harness *testharness.Harness, shortID string, args ...string) float64 {
	t.Helper()
	output := mustFlow(t, harness, append(args, "--format", "json")...)
	match := regexp.MustCompile(`"short_id":"` + shortID + `".*?"urgency":([-0-9.]+)`).FindStringSubmatch(output)
	if match == nil {
		t.Fatalf("%v = %q, want the urgency of %s", args, output, shortID)
	}
	urgency, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		t.Fatal(err)
	}
	return urgency
}

func planOne(t *testing.T, harness *testharness.Harness, initiative string, title string) string {
	t.Helper()
	ids := createdTaskIDs(mustFlow(t, harness, "plan", initiative, title))
	if len(ids) != 1 {
		t.Fatalf("plan %s created %v, want one task", initiative, ids)
	}
	return ids[0]
}

func complete(t *testing.T, harness *testharness.Harness, id string) {
	t.Helper()
	mustFlow(t, harness, "outcome", id, "Done")
	mustFlow(t, harness, "done", id)
}

func TestReportsAgreeOnCrossInitiativeReadiness(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	dependency := planOne(t, harness, "base", "Dependency")
	dependent := planOne(t, harness, "main", "Dependent")
	mustFlow(t, harness, "block", dependent, dependency)

	check := func(ready bool) {
		t.Helper()
		marker, blockedCount := "[BLOCKED]", 1
		if ready {
			marker, blockedCount = "[READY]", 0
		}
		if output := mustFlow(t, harness, "next", "main"); strings.Contains(output, dependent) != ready {
			t.Fatalf("next main = %q, want ready %t", output, ready)
		}
		for _, args := range [][]string{{"blocked"}, {"blocked", "main"}} {
			if output := mustFlow(t, harness, args...); strings.Contains(output, dependent) == ready {
				t.Fatalf("%v = %q, want blocked %t", args, output, !ready)
			}
		}
		for _, args := range [][]string{{"tree"}, {"tree", "main"}} {
			if output := mustFlow(t, harness, args...); !strings.Contains(output, marker+" "+dependent) {
				t.Fatalf("%v = %q, want %s", args, output, marker)
			}
		}
		if got := listedInitiatives(t, harness)["main"]; got.Blocked != blockedCount {
			t.Fatalf("plans main = %+v, want blocked %d", got, blockedCount)
		}
	}
	check(false)
	complete(t, harness, dependency)
	check(true)
	mustFlow(t, harness, "focus", "plan", "main")
	want := reportedUrgency(t, harness, dependent, "next", "main")
	for _, args := range [][]string{{"status", "main", "--force"}, {"tree", "main"}, {"onboard"}} {
		if got := reportedUrgency(t, harness, dependent, args...); got != want {
			t.Fatalf("%v urgency = %v, want %v as in next", args, got, want)
		}
	}
	mustFlow(t, harness, "reopen", dependency)
	check(false)
}

func TestWaitingTaskIsNeitherReadyNorBlocked(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	id := planOne(t, harness, "waits", "Waiting task")
	mustFlow(t, harness, "wait", id, "2099-01-01")

	if output := mustFlow(t, harness, "next", "waits"); strings.Contains(output, id) {
		t.Fatalf("next = %q, want no waiting task", output)
	}
	if output := mustFlow(t, harness, "blocked", "waits"); strings.Contains(output, id) {
		t.Fatalf("blocked = %q, want no waiting task", output)
	}
	if output := mustFlow(t, harness, "tree", "waits"); !strings.Contains(output, "[WAITING] "+id) {
		t.Fatalf("tree = %q, want the WAITING marker", output)
	}
	if output := mustFlow(t, harness, "tree", "waits", "--format", "json"); !strings.Contains(output, `"marker":"WAITING"`) {
		t.Fatalf("tree json = %q, want the WAITING marker", output)
	}
	if got := listedInitiatives(t, harness)["waits"]; got.Pending != 1 || got.Blocked != 0 {
		t.Fatalf("plans = %+v, want one pending and none blocked", got)
	}
	if output := mustFlow(t, harness, "ponder", "--force"); !strings.Contains(output, "waits | Active: 0 | Ready: 0 | Total: 1") {
		t.Fatalf("ponder = %q, want no ready task", output)
	}

	// An unfinished dependency is the stronger reason: a date alone does not
	// release the task.
	dependency := planOne(t, harness, "waits", "Dependency")
	mustFlow(t, harness, "block", id, dependency)
	if output := mustFlow(t, harness, "tree", "waits"); !strings.Contains(output, "[BLOCKED] "+id) {
		t.Fatalf("tree = %q, want BLOCKED over WAITING", output)
	}
	complete(t, harness, dependency)

	mustFlow(t, harness, "execute", id)
	if output := mustFlow(t, harness, "tree", "waits"); !strings.Contains(output, "[ACTIVE] "+id) {
		t.Fatalf("tree = %q, want the explicitly started task ACTIVE", output)
	}
}

func TestExecuteStillRefusesBlockedWork(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	ids := createdTaskIDs(mustFlow(t, harness, "plan", "chain", "First", "Second"))
	code, _, stderr := run(t, context.Background(), flowEnv(harness), "execute", ids[1])
	if code == 0 || !strings.Contains(stderr, "is blocked by "+ids[0]) || !strings.Contains(stderr, "ACTION:") {
		t.Fatalf("execute blocked = code %d, stderr %q; want an actionable refusal", code, stderr)
	}
}
