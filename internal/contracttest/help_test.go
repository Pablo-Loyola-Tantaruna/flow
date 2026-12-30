package contracttest

import (
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestUnknownCommandReturnsActionableError(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	output, err := runFlow(t, harness, "not-a-command")
	if err == nil {
		t.Fatalf("unknown command succeeded with output %q", output)
	}
	if !strings.Contains(strings.ToLower(output), "unknown") {
		t.Fatalf("unknown command output = %q, want actionable error", output)
	}
	if !strings.Contains(output, "ACTION:") {
		t.Fatalf("unknown command output = %q, want an ACTION prompt", output)
	}
}

func TestHelpProvidesAgentWorkflowBriefing(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	rootOutput, err := runFlow(t, harness, "help")
	if err != nil {
		t.Fatalf("root help failed: %v\n%s", err, rootOutput)
	}
	for _, section := range []string{"ROLE", "WORKFLOW", "COMMANDS", "AGENT RULES", "NEXT"} {
		if !strings.Contains(rootOutput, section) {
			t.Fatalf("root help = %q, want %q section", rootOutput, section)
		}
	}

	planOutput, err := runFlow(t, harness, "help", "plan")
	if err != nil {
		t.Fatalf("plan help failed: %v\n%s", err, planOutput)
	}
	for _, section := range []string{"PREREQUISITES", "SIDE EFFECTS AND OUTPUT", "EXAMPLES", "NEXT ACTION"} {
		if !strings.Contains(planOutput, section) {
			t.Fatalf("plan help = %q, want %q section", planOutput, section)
		}
	}
}

func TestRootHelpFlagsUseCustomRenderer(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	var explicitHelp string

	for _, args := range [][]string{{"help"}, {"--help"}} {
		output, err := runFlow(t, harness, args...)
		if err != nil {
			t.Fatalf("help %v failed: %v\n%s", args, err, output)
		}
		for _, section := range []string{"ROLE", "WORKFLOW", "COMMANDS", "GLOBAL OPTIONS"} {
			if !strings.Contains(output, section) {
				t.Fatalf("help %v = %q, want %q section", args, output, section)
			}
		}
		if strings.Contains(output, "Parser options:") || strings.Contains(output, "Available commands:") {
			t.Fatalf("help %v leaked go-flags output: %q", args, output)
		}
		if args[0] == "help" {
			explicitHelp = output
			continue
		}
		if output != explicitHelp {
			t.Fatalf("root help differs between help and --help\nhelp:\n%s\n--help:\n%s", explicitHelp, output)
		}
	}
}

func TestReferenceCommandSurfaceIsRoutable(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")

	for _, command := range []string{
		"next",
		"amend",
		"rename",
		"urgent",
		"block",
		"unblock",
		"wait",
		"cache",
	} {
		t.Run(command, func(t *testing.T) {
			output, err := runFlow(t, harness, "help", command)
			if err != nil {
				t.Fatalf("help %s failed: %v\n%s", command, err, output)
			}
			if !strings.Contains(output, "USAGE") {
				t.Fatalf("help %s = %q, want usage", command, output)
			}
		})
	}
}
