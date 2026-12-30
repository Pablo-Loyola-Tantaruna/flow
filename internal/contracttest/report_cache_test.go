package contracttest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestStatusUsesPromptAsAdCacheSignal(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "cache", "First"); err != nil {
		t.Fatalf("create cache plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status"); err != nil {
		t.Fatalf("prime status cache: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "status")
	if err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("cached status = %q, err %v; want Prompt as Ad signal", output, err)
	}
}

func TestTaskWritePreservesOtherInitiativeStatusCache(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "cache-a", "Task A")
	if err != nil {
		t.Fatalf("create cache-a plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("cache-a output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "plan", "cache-b", "Task B"); err != nil {
		t.Fatalf("create cache-b plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-a"); err != nil {
		t.Fatalf("prime cache-a: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-b"); err != nil {
		t.Fatalf("prime cache-b: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "decision", "Only A changed"); err != nil {
		t.Fatalf("annotate cache-a: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-b"); err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("cache-b after cache-a write = %q, err %v; want cached", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-a"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("cache-a after own write = %q, err %v; want refresh", output, err)
	}
}

func TestTaskWriteInvalidatesTagFilteredStatusCache(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "cache-a", "Task A")
	if err != nil {
		t.Fatalf("create cache-a plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("cache-a output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "plan", "cache-b", "Task B"); err != nil {
		t.Fatalf("create cache-b plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "amend", taskID, "+hot"); err != nil {
		t.Fatalf("tag task A: %v\n%s", err, output)
	}
	for _, initiative := range []string{"cache-a", "cache-b"} {
		if output, err := runFlow(t, harness, "status", initiative, "+hot"); err != nil {
			t.Fatalf("prime filtered %s: %v\n%s", initiative, err, output)
		}
	}
	if output, err := runFlow(t, harness, "amend", taskID, "-hot"); err != nil {
		t.Fatalf("untag task A: %v\n%s", err, output)
	}

	output, err = runFlow(t, harness, "status", "cache-a", "+hot")
	if err != nil {
		t.Fatalf("filtered cache-a after write: %v\n%s", err, output)
	}
	if strings.Contains(output, "[cached]") || strings.Contains(output, "Task A") {
		t.Fatalf("filtered cache-a after untagging = %q, want a fresh report without Task A", output)
	}
	output, err = runFlow(t, harness, "status", "cache-b", "+hot")
	if err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("filtered cache-b after cache-a write = %q, err %v; want cached", output, err)
	}
}

func TestLifecycleAndFocusInvalidateStatusCache(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output, err := runFlow(t, harness, "plan", "cache-lifecycle", "Task")
	if err != nil {
		t.Fatalf("create cache-lifecycle plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil {
		t.Fatalf("prime lifecycle cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "execute", taskID); err != nil {
		t.Fatalf("execute cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after execute = %q, err %v; want refreshed cache", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || !strings.Contains(output, "[cached]") {
		t.Fatalf("reprimed lifecycle cache = %q, err %v; want cached status", output, err)
	}
	if output, err := runFlow(t, harness, "outcome", taskID, "Ready"); err != nil {
		t.Fatalf("record cache outcome: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after outcome = %q, err %v; want refreshed cache", output, err)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil {
		t.Fatalf("prime focus cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
		t.Fatalf("focus cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-lifecycle"); err != nil || strings.Contains(output, "[cached]") {
		t.Fatalf("status after focus = %q, err %v; want refreshed cache", output, err)
	}
}

func TestNoteInvalidatesFocusedStatusCache(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "cache-notes", "Task")
	if err != nil {
		t.Fatalf("create cache-notes plan: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", output)
	}
	taskID := match[1]
	if output, err := runFlow(t, harness, "focus", "task", taskID); err != nil {
		t.Fatalf("focus cache task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "status", "cache-notes"); err != nil {
		t.Fatalf("prime status cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "note", taskID, "decision", "Cache changed"); err != nil {
		t.Fatalf("add cache note: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "status", "cache-notes")
	if err != nil || strings.Contains(output, "[cached]") || !strings.Contains(output, "DECISION: Cache changed") {
		t.Fatalf("status after note = %q, err %v; want refreshed context", output, err)
	}
}

func TestPlansCacheInvalidatesAfterInitiativeCreation(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	if output, err := runFlow(t, harness, "plan", "first-plan", "First"); err != nil {
		t.Fatalf("create first plan: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plans"); err != nil {
		t.Fatalf("prime plans cache: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "second-plan", "Second"); err != nil {
		t.Fatalf("create second plan: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "plans")
	if err != nil {
		t.Fatalf("read refreshed plans: %v\n%s", err, output)
	}
	if strings.Contains(output, "[cached]") || !strings.Contains(output, "second-plan") {
		t.Fatalf("plans after creation = %q, want refreshed second plan", output)
	}
}
