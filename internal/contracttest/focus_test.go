package contracttest

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/storage/sqlite"
	"github.com/jacazul-ai/flow/internal/task"
	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestFocusSwitchesTaskStack(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	planOutput, err := runFlow(t, harness, "plan", "focus", "First", "Second")
	if err != nil {
		t.Fatalf("create focus plan: %v\n%s", err, planOutput)
	}
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(planOutput, -1)
	if len(matches) != 2 {
		t.Fatalf("plan output = %q, want two task UUIDs", planOutput)
	}
	first, second := matches[0][1], matches[1][1]

	for _, taskID := range []string{first, second} {
		if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
			t.Fatalf("focus task %s: %v\n%s", taskID, err, output)
		}
	}
	output, err := runFlow(t, harness, "focus", "show")
	if err != nil || !strings.Contains(output, "Task: "+second) {
		t.Fatalf("focus show = %q, err %v; want second task", output, err)
	}
	output, err = runFlow(t, harness, "focus", "pop")
	if err != nil || !strings.Contains(output, first) {
		t.Fatalf("focus pop = %q, err %v; want first task", output, err)
	}
	if output, err := runFlow(t, harness, "focus", "clear"); err != nil {
		t.Fatalf("focus clear: %v\n%s", err, output)
	}
}

func TestFocusInterestAndCacheControlsAreAvailable(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	if output, err := runFlow(t, harness, "plan", "cache", "Task"); err != nil {
		t.Fatalf("create cache plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "plan", "cache"); err != nil {
		t.Fatalf("focus cache plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "interest", "add", "cache"); err != nil {
		t.Fatalf("add plan interest: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "focus", "interest", "list")
	if err != nil {
		t.Fatalf("list plan interests: %v\n%s", err, output)
	}
	if !strings.Contains(output, "cache") {
		t.Fatalf("interest list = %q, want cache initiative", output)
	}

	if output, err := runFlow(t, harness, "status", "cache"); err != nil {
		t.Fatalf("prime status cache: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "cache", "info")
	if err != nil || !strings.Contains(output, "file") {
		t.Fatalf("cache info = %q, err %v; want file count", output, err)
	}

	if output, err := runFlow(t, harness, "cache", "clear", "status"); err != nil {
		t.Fatalf("clear status cache: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "cache")
	if err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after cache clear = %q, err %v; want fresh output", output, err)
	}
}

func TestFocusCompatibilityAliasesAndDefaultShow(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	if output, err := runFlow(t, harness, "plan", "focus-alias", "Task"); err != nil {
		t.Fatalf("create focus alias plan: %v\n%s", err, output)
	}
	for _, args := range [][]string{
		{"focus", "ini", "focus-alias"},
		{"focus", "focus-alias"},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}
	output, err := runFlow(t, harness, "focus")
	if err != nil {
		t.Fatalf("show default focus: %v\n%s", err, output)
	}
	for _, expected := range []string{"FOCUS", "focus-alias", "Task:"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("default focus output = %q, want %s", output, expected)
		}
	}
}

func TestFocusPlanNeverSelectsBlockedTask(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	ctx := context.Background()
	store, err := sqlite.Open(ctx, harness.DatabasePath)
	if err != nil {
		t.Fatalf("open focus safety database: %v", err)
	}
	initiative, err := store.GetOrCreateInitiative(ctx, task.CreateInitiativeInput{
		ProjectID: harness.ProjectID,
		Name:      "focus-safety",
	})
	if err != nil {
		store.Close()
		t.Fatalf("create focus safety initiative: %v", err)
	}
	create := func(description string, dependencies ...string) task.Task {
		t.Helper()
		created, err := store.CreateTask(ctx, task.CreateTaskInput{
			InitiativeID: initiative.ID,
			Description:  description,
			Dependencies: dependencies,
		})
		if err != nil {
			t.Fatalf("create %s: %v", description, err)
		}
		return created
	}
	active := create("Active task")
	blocking := create("Blocking task")
	blocked := create("Blocked task", blocking.ID)
	ready := create("Ready task")
	for _, current := range []task.Task{active, blocking} {
		if err := store.StartTask(ctx, current.ID); err != nil {
			store.Close()
			t.Fatalf("start %s: %v", current.Description, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close focus safety database: %v", err)
	}

	output, err := runFlow(t, harness, "focus", "plan", "focus-safety")
	if err != nil {
		t.Fatalf("focus safety plan: %v\n%s", err, output)
	}
	if !strings.Contains(output, "Next task "+shortIDForTest(ready.ID)) {
		t.Fatalf("focus output = %q, want ready task", output)
	}
	if strings.Contains(output, shortIDForTest(blocked.ID)) {
		t.Fatalf("focus output selected blocked task: %q", output)
	}
}
