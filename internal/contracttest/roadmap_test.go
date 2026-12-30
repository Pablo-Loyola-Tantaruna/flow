package contracttest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestRoadmapInitializationHasDuplicateGuard(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "roadmap", "First"); err != nil {
		t.Fatalf("create roadmap initiative: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "roadmap", "init"); err != nil {
		t.Fatalf("initialize roadmap: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "roadmap", "init")
	if err == nil || !strings.Contains(output, "already initialized") || !strings.Contains(output, "ACTION:") {
		t.Fatalf("duplicate roadmap init = %q, err %v; want actionable guard", output, err)
	}
	output, err = runFlow(t, harness, "roadmap", "show")
	if err != nil || !strings.Contains(output, "ROADMAP") || !strings.Contains(output, "roadmap") {
		t.Fatalf("roadmap show = %q, err %v; want ledger entry", output, err)
	}
}

func TestRoadmapShipChangesPhase(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	if output, err := runFlow(t, harness, "plan", "roadmap", "Task"); err != nil {
		t.Fatalf("create roadmap plan: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "roadmap", "init")
	if err != nil {
		t.Fatalf("initialize roadmap: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "roadmap", "add", "--phase", "next", "--description", "Ship this phase")
	if err != nil {
		t.Fatalf("add roadmap phase: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Roadmap phase added: \[next\] Ship this phase \(([^)]+)\)`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("roadmap add output = %q, want entry ID", output)
	}
	output, err = runFlow(t, harness, "roadmap", "ship", match[1])
	if err != nil || !strings.Contains(output, "Phase shipped: Ship this phase") {
		t.Fatalf("roadmap ship = %q, err %v; want shipped phase", output, err)
	}
	output, err = runFlow(t, harness, "roadmap", "show")
	if err != nil || !strings.Contains(output, "[shipped] Ship this phase") {
		t.Fatalf("roadmap after ship = %q, err %v; want shipped marker", output, err)
	}
}

func TestRoadmapSupportsReferenceAddAndShipAliases(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	if output, err := runFlow(t, harness, "plan", "roadmap-target", "Task"); err != nil {
		t.Fatalf("create roadmap target: %v\n%s", err, output)
	}
	if output, err := runFlow(t, harness, "roadmap", "init"); err != nil {
		t.Fatalf("initialize roadmap: %v\n%s", err, output)
	}
	output, err := runFlow(t, harness, "roadmap", "add", "next", "Positional phase")
	if err != nil {
		t.Fatalf("add positional roadmap phase: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`Roadmap phase added: \[next\] Positional phase \(([^)]+)\)`).FindStringSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("roadmap add output = %q, want entry ID", output)
	}

	output, err = runFlow(t, harness, "ship", match[1])
	if err != nil {
		t.Fatalf("ship roadmap phase through alias: %v\n%s", err, output)
	}
	output, err = runFlow(t, harness, "roadmap", "show")
	if err != nil || !strings.Contains(output, "[shipped] Positional phase") {
		t.Fatalf("roadmap after alias ship = %q, err %v; want shipped phase", output, err)
	}
}
