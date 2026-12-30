package contracttest

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestNextRanksReadyTasksByDerivedUrgency(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "parity", "Plain"); err != nil {
		t.Fatalf("create plain task: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "parity", "Due|tag|yesterday"); err != nil {
		t.Fatalf("create due task: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next", "parity")
	if err != nil {
		t.Fatalf("next: %v\n%s", err, output)
	}
	dueIndex := strings.Index(output, "Due")
	plainIndex := strings.Index(output, "Plain")
	if dueIndex < 0 || plainIndex < 0 || dueIndex > plainIndex {
		t.Fatalf("next = %q, want due task before plain task", output)
	}
}

func TestUrgencyInheritsHighestDownstreamScore(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	planOutput, err := runFlow(t, harness, "plan", "chain", "Root", "Downstream|tag|yesterday")
	if err != nil {
		t.Fatalf("create chain: %v\n%s", err, planOutput)
	}

	output, err := runFlow(t, harness, "next", "chain", "--format", "json")
	if err != nil {
		t.Fatalf("next chain: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Urgency float64 `json:"urgency"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode next report: %v\n%s", err, output)
	}
	if len(report.Records) != 1 {
		t.Fatalf("next chain records = %d, want one ready root", len(report.Records))
	}
	if report.Records[0].Urgency <= 12.0 {
		t.Fatalf("root urgency = %.1f, want inherited downstream urgency", report.Records[0].Urgency)
	}
}

func TestOverdueIndependentTaskBeatsUnmarkedLongChain(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "chain", "Root", "Step 2", "Step 3", "Step 4"); err != nil {
		t.Fatalf("create chain: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "plan", "independent", "Overdue|tag|2020-01-01"); err != nil {
		t.Fatalf("create overdue task: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next")
	if err != nil {
		t.Fatalf("next: %v\n%s", err, output)
	}
	overdueIndex := strings.Index(output, "Overdue")
	rootIndex := strings.Index(output, "Root")
	if overdueIndex < 0 || rootIndex < 0 || overdueIndex > rootIndex {
		t.Fatalf("next = %q, want overdue task before long chain root", output)
	}
}

func TestUrgentUsesPriorityInsteadOfWritingDerivedUrgency(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	planOutput, err := runFlow(t, harness, "plan", "parity", "Plain")
	if err != nil {
		t.Fatalf("create task: %v\n%s", err, planOutput)
	}
	match := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindStringSubmatch(planOutput)
	if len(match) != 2 {
		t.Fatalf("plan output = %q, want task UUID", planOutput)
	}
	if output, err := runFlow(t, harness, "urgent", match[1]); err != nil {
		t.Fatalf("urgent: %v\n%s", err, output)
	}

	output, err := runFlow(t, harness, "next", "parity", "--format", "json")
	if err != nil {
		t.Fatalf("next urgent: %v\n%s", err, output)
	}
	var report struct {
		Records []struct {
			Priority string  `json:"priority"`
			Urgency  float64 `json:"urgency"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("decode urgent report: %v\n%s", err, output)
	}
	if len(report.Records) != 1 {
		t.Fatalf("urgent records = %d, want one task", len(report.Records))
	}
	if report.Records[0].Priority != "H" {
		t.Fatalf("urgent priority = %q, want H", report.Records[0].Priority)
	}
	if report.Records[0].Urgency >= 10.0 {
		t.Fatalf("urgent urgency = %.1f, want derived score instead of raw 15", report.Records[0].Urgency)
	}
}

func TestNextUsesReadyTasksWithinInitiative(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "plan", "parity", "First", "Second")
	if err != nil {
		t.Fatalf("create parity plan: %v\n%s", err, output)
	}
	ids := createdTaskIDs(output)
	if len(ids) != 2 {
		t.Fatalf("plan output = %q, want two task IDs", output)
	}

	output, err = runFlow(t, harness, "next", "parity")
	if err != nil {
		t.Fatalf("find first ready task: %v\n%s", err, output)
	}
	if !strings.Contains(output, "First") || strings.Contains(output, "Second") {
		t.Fatalf("first next output = %q, want only First", output)
	}

	for _, args := range [][]string{
		{"execute", ids[0]},
		{"outcome", ids[0], "First is complete"},
		{"done", ids[0]},
	} {
		if output, err := runFlow(t, harness, args...); err != nil {
			t.Fatalf("run %v: %v\n%s", args, err, output)
		}
	}

	output, err = runFlow(t, harness, "next", "parity")
	if err != nil {
		t.Fatalf("find second ready task: %v\n%s", err, output)
	}
	if !strings.Contains(output, "Second") {
		t.Fatalf("second next output = %q, want Second", output)
	}
}
