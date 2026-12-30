package contracttest

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestPlanStateIsIsolatedByProject(t *testing.T) {
	t.Parallel()

	first := testharness.NewHarness(t, "project-alpha", "session-alpha")
	second := testharness.NewHarness(t, "project-beta", "session-beta")

	firstOutput, err := runFlow(t, first, "plan", "alpha", "Alpha task")
	if err != nil {
		t.Fatalf("create alpha plan: %v\n%s", err, firstOutput)
	}
	if !strings.Contains(firstOutput, "Alpha task") {
		t.Fatalf("alpha output = %q, want task description", firstOutput)
	}

	secondOutput, err := runFlow(t, second, "plan", "beta", "Beta task")
	if err != nil {
		t.Fatalf("create beta plan: %v\n%s", err, secondOutput)
	}
	if !strings.Contains(secondOutput, "Beta task") || strings.Contains(secondOutput, "Alpha task") {
		t.Fatalf("beta output crossed project boundary: %q", secondOutput)
	}

	firstOutput, err = runFlow(t, first, "status")
	if err != nil {
		t.Fatalf("read alpha status: %v\n%s", err, firstOutput)
	}
	if !strings.Contains(firstOutput, "Alpha task") || strings.Contains(firstOutput, "Beta task") {
		t.Fatalf("alpha output crossed project boundary: %q", firstOutput)
	}
}

func TestInitiativeGoalPersistsAndRenders(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "parity", "Task"); err != nil {
		t.Fatalf("create initiative: %v\n%s", err, output)
	}
	goal := "Ship deterministic workflow parity"
	if output, err := runFlow(t, harness, "goal", "parity", goal); err != nil {
		t.Fatalf("set initiative goal: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "plans", "--format", "json", "--force")
	if err != nil {
		t.Fatalf("read initiative goal: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Name string `json:"name"`
			Goal string `json:"goal"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode plans: %v\n%s", err, output)
	}
	if len(report.Records) != 1 || report.Records[0].Name != "parity" || report.Records[0].Goal != goal {
		t.Fatalf("initiative records = %#v, want goal %q", report.Records, goal)
	}
	output, err = runFlow(t, harness, "ponder", "--force")
	if err != nil || !strings.Contains(output, goal) {
		t.Fatalf("ponder = %q, err %v; want initiative goal", output, err)
	}
}

func TestInitiativeGoalsStayProjectIsolated(t *testing.T) {
	t.Parallel()

	first := testharness.NewHarness(t, "project-alpha", "session")
	second := testharness.NewHarness(t, "project-beta", "session")
	for _, harness := range []*testharness.Harness{first, second} {
		if output, err := runFlow(t, harness, "plan", "parity", "Task"); err != nil {
			t.Fatalf("create initiative: %v\n%s", err, output)
		}
	}
	if output, err := runFlow(t, first, "goal", "parity", "Alpha-only goal"); err != nil {
		t.Fatalf("set alpha goal: %v\n%s", err, output)
	}
	output, err := runFlow(t, second, "plans", "--format", "json", "--force")
	if err != nil {
		t.Fatalf("read beta plans: %v\n%s", err, output)
	}
	if strings.Contains(output, "Alpha-only goal") {
		t.Fatalf("beta observed alpha initiative goal: %q", output)
	}
}

func TestInitiativeAndTaskTitleLimits(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	tooLong := strings.Repeat("x", 121)
	output, err := runFlow(t, harness, "plan", "too-long", tooLong)
	if err == nil || !strings.Contains(output, "ACTION:") {
		t.Fatalf("over-limit title output = %q, err %v; want actionable rejection", output, err)
	}

	warningTitle := strings.Repeat("w", 80)
	output, err = runFlow(t, harness, "plan", "warning", warningTitle)
	if err != nil {
		t.Fatalf("warning title rejected: %v\n%s", err, output)
	}
	if !strings.Contains(strings.ToLower(output), "warning") {
		t.Fatalf("warning title output = %q, want warning", output)
	}
}

func TestPlanCreationReturnsShortUUID(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "parity", "A task")
	if err != nil {
		t.Fatalf("create plan: %v\n%s", err, output)
	}
	if !regexp.MustCompile(`Created task [0-9a-f]{8}`).MatchString(output) {
		t.Fatalf("plan output = %q, want short UUID", output)
	}
}

func TestReferenceInitiativeAliasesRemainAvailable(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	for _, alias := range []string{"initiative", "ini"} {
		output, err := runFlow(t, harness, alias, alias+"-plan", "Task")
		if err != nil {
			t.Fatalf("create plan through %s: %v\n%s", alias, err, output)
		}
	}

	output, err := runFlow(t, harness, "inis", "--all")
	if err != nil {
		t.Fatalf("list plans through inis: %v\n%s", err, output)
	}
	for _, plan := range []string{"initiative-plan", "ini-plan"} {
		if !strings.Contains(output, plan) {
			t.Fatalf("inis output = %q, want %s", output, plan)
		}
	}

	output, err = runFlow(t, harness, "initiatives", "--all", "--force")
	if err != nil {
		t.Fatalf("list plans through initiatives: %v\n%s", err, output)
	}
	if !strings.Contains(output, "initiative-plan") || !strings.Contains(output, "ini-plan") {
		t.Fatalf("initiatives output = %q, want both aliases", output)
	}
}

func TestAmendAndRenamePreserveInitiativeMetadata(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "old-initiative", "Original")
	if err != nil {
		t.Fatalf("create metadata plan: %v\n%s", err, output)
	}
	ids := createdTaskIDs(output)
	if len(ids) != 1 {
		t.Fatalf("plan output = %q, want one task ID", output)
	}

	output, err = runFlow(
		t,
		harness,
		"amend",
		ids[0],
		"description=Updated",
		"ticket=#JAF-123",
	)
	if err != nil {
		t.Fatalf("amend task metadata: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "rename", "old-initiative", "new-initiative")
	if err != nil {
		t.Fatalf("rename initiative: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "status", "new-initiative", "--force")
	if err != nil {
		t.Fatalf("read renamed initiative: %v\n%s", err, output)
	}
	for _, expected := range []string{"Updated", "#JAF-123"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("renamed status = %q, want %s", output, expected)
		}
	}
}

func TestRenameRewritesPlansOfInterest(t *testing.T) {
	t.Parallel()

	global := testharness.NewHarness(t, "project", "global-session")
	independent := *global
	independent.SessionID = "ind-session"
	other := *global
	other.ProjectID = "other-project"
	for _, harness := range []*testharness.Harness{global, &other} {
		if output, err := runFlow(t, harness, "plan", "old-plan", "Task"); err != nil {
			t.Fatalf("create old-plan in %s: %v\n%s", harness.ProjectID, err, output)
		}
		if output, err := runFlow(t, harness, "focus", "interest", "add", "old-plan"); err != nil {
			t.Fatalf("add interest in %s: %v\n%s", harness.ProjectID, err, output)
		}
	}
	if output, err := runFlow(t, &independent, "focus", "ind", "plan", "old-plan"); err != nil {
		t.Fatalf("independent focus: %v\n%s", err, output)
	}
	if output, err := runFlow(t, &independent, "focus", "interest", "add", "old-plan"); err != nil {
		t.Fatalf("independent interest: %v\n%s", err, output)
	}

	if output, err := runFlow(t, global, "rename", "old-plan", "new-plan"); err != nil {
		t.Fatalf("rename: %v\n%s", err, output)
	}

	for _, harness := range []*testharness.Harness{global, &independent} {
		output, err := runFlow(t, harness, "focus", "interest", "list")
		if err != nil || !strings.Contains(output, "new-plan") || strings.Contains(output, "old-plan") {
			t.Fatalf("%s interests after rename = %q, err %v; want new-plan only", harness.SessionID, output, err)
		}
	}
	output, err := runFlow(t, &other, "focus", "interest", "list")
	if err != nil || !strings.Contains(output, "old-plan") || strings.Contains(output, "new-plan") {
		t.Fatalf("other project interests = %q, err %v; want its own old-plan untouched", output, err)
	}
}

func TestPlansPreserveFiltersAndListOutput(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	for _, plan := range []string{"open-plan", "closed-plan"} {
		if output, err := runFlow(t, harness, "plan", plan, "Task"); err != nil {
			t.Fatalf("create %s: %v\n%s", plan, err, output)
		}
	}
	planOutput, err := runFlow(t, harness, "plan", "closed-plan-2", "Task")
	if err != nil {
		t.Fatalf("create second closed plan: %v\n%s", err, planOutput)
	}
	ids := createdTaskIDs(planOutput)
	if len(ids) != 1 {
		t.Fatalf("closed plan output = %q, want one task ID", planOutput)
	}
	for _, args := range [][]string{
		{"execute", ids[0]},
		{"outcome", ids[0], "Closed"},
		{"done", ids[0]},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}

	output, err := runFlow(t, harness, "plans", "--force")
	if err != nil {
		t.Fatalf("list active plans: %v\n%s", err, output)
	}
	if !strings.Contains(output, "open-plan") || strings.Contains(output, "closed-plan-2") || strings.Contains(output, "SESSION CONTEXT") {
		t.Fatalf("active plans output = %q, want list-only active output", output)
	}

	output, err = runFlow(t, harness, "plans", "--closed", "--force")
	if err != nil {
		t.Fatalf("list closed plans: %v\n%s", err, output)
	}
	if !strings.Contains(output, "closed-plan-2") || strings.Contains(output, "open-plan") {
		t.Fatalf("closed plans output = %q, want only closed plan", output)
	}

	output, err = runFlow(t, harness, "plans", "--all", "--force")
	if err != nil {
		t.Fatalf("list all plans: %v\n%s", err, output)
	}
	if !strings.Contains(output, "open-plan") || !strings.Contains(output, "closed-plan-2") {
		t.Fatalf("all plans output = %q, want both plans", output)
	}
}

func TestInvalidDueDateNamesEveryAcceptedForm(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	code, _, stderr := run(t, context.Background(), flowEnv(harness), "plan", "bad-due", "EXECUTE|Task|tag|2026-13-45")
	if code == 0 {
		t.Fatal("plan with an invalid due date succeeded")
	}
	for _, want := range []string{"YYYY-MM-DD", "yesterday", "today", "tomorrow", "ACTION:"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("invalid due date stderr = %q, want %q", stderr, want)
		}
	}
}
