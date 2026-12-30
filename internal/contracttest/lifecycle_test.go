package contracttest

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestTaskLifecycleEnforcesOutcomeAndUnblocks(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	planOutput, err := runFlow(t, harness, "plan", "parity", "First", "Second")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, planOutput)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(planOutput, -1)
	if len(matches) != 2 {
		t.Fatalf("plan output = %q, want two task UUIDs", planOutput)
	}
	first, second := matches[0][1], matches[1][1]

	if output, err := runFlow(t, harness, "execute", first); err != nil {
		t.Fatalf("execute first task: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "done", first)
	if err == nil || !strings.Contains(output, "OUTCOME") {
		t.Fatalf("done without outcome = %q, err %v; want OUTCOME gate", output, err)
	}
	if output, err := runFlow(t, harness, "outcome", first, "First is complete"); err != nil {
		t.Fatalf("record first outcome: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "done", first)
	if err != nil || !strings.Contains(output, "Ready task "+second) {
		t.Fatalf("complete first task = %q, err %v; want second ready", output, err)
	}
	if output, err := runFlow(t, harness, "execute", second); err != nil {
		t.Fatalf("execute second task: %v\n%s", err, output)
	}
}

func TestDiscardOutcomeStatesWhatDiscardDoes(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "discard-text", "Drop me")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	if output, err := runFlow(t, harness, "discard", match[1]); err != nil {
		t.Fatalf("discard: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "notes", match[1])
	if err != nil {
		t.Fatalf("notes: %v\n%s", err, output)
	}
	if !strings.Contains(output, "OUTCOME: Task discarded: closed without completion.") {
		t.Fatalf("discard audit = %q, want the closing text", output)
	}
	if strings.Contains(output, "archive") {
		t.Fatalf("discard audit = %q, must not claim an archive move", output)
	}
}

func TestHandoffExecutesAndAnnotates(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "handoff", "First", "Second")
	if err != nil {
		t.Fatalf("create handoff plan: %v\n%s", err, output)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 2 {
		t.Fatalf("handoff plan output = %q, want two task UUIDs", output)
	}
	first, second := matches[0][1], matches[1][1]
	for _, args := range [][]string{
		{"execute", first},
		{"outcome", first, "First complete"},
		{"done", first},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}
	if output, err := runFlow(t, harness, "handoff", second, "Start second"); err != nil {
		t.Fatalf("handoff second task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "notes", second); err != nil || !strings.Contains(output, "HANDOFF: Start second") {
		t.Fatalf("handoff notes = %q, err %v; want HANDOFF annotation", output, err)
	}
	if output, err := runFlow(t, harness, "tree", "handoff"); err != nil || !strings.Contains(output, "[ACTIVE] "+second) {
		t.Fatalf("handoff tree = %q, err %v; want active target", output, err)
	}
}

func TestRepeatedBlockIsAnIdempotentNoOp(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	first := createdTaskIDs(mustFlow(t, harness, "plan", "block-twice", "First"))
	second := createdTaskIDs(mustFlow(t, harness, "plan", "block-twice-other", "Second"))
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("plans = %v %v, want one task each", first, second)
	}
	mustFlow(t, harness, "block", second[0], first[0])

	code, stdout, stderr := run(t, context.Background(), flowEnv(harness), "block", second[0], first[0])
	if code != 0 || stderr != "" {
		t.Fatalf("repeated block = code %d, stdout=%q, stderr=%q; want success", code, stdout, stderr)
	}
	if want := "Task " + second[0] + " already depends on task " + first[0] + "\n"; stdout != want {
		t.Fatalf("repeated block = %q, want %q", stdout, want)
	}
	history := mustFlow(t, harness, "history", "task", second[0])
	if got := strings.Count(history, "block"); got != 1 {
		t.Fatalf("history after repeated block = %q, want one block event", history)
	}
}

func TestDependencyCommandsPreserveReadySelection(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "dependencies", "First", "Second")
	if err != nil {
		t.Fatalf("create dependency plan: %v\n%s", err, output)
	}
	ids := createdTaskIDs(output)
	if len(ids) != 2 {
		t.Fatalf("plan output = %q, want two task IDs", output)
	}

	if output, err := runFlow(t, harness, "unblock", ids[1], ids[0]); err != nil {
		t.Fatalf("remove dependency: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "next", "dependencies")
	if err != nil {
		t.Fatalf("list unblocked tasks: %v\n%s", err, output)
	}
	if !strings.Contains(output, "First") || !strings.Contains(output, "Second") {
		t.Fatalf("unblocked next output = %q, want both tasks", output)
	}

	if output, err := runFlow(t, harness, "block", ids[1], ids[0]); err != nil {
		t.Fatalf("add dependency: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "next", "dependencies")
	if err != nil {
		t.Fatalf("list blocked tasks: %v\n%s", err, output)
	}
	if !strings.Contains(output, "First") || strings.Contains(output, "Second") {
		t.Fatalf("blocked next output = %q, want only First", output)
	}
}
