package contracttest

import (
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// Command shorthands work after any global option (#42).
func TestGlobalOptionsBeforeACommandKeepItsShorthands(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	id := planOne(t, harness, "main", "Task")
	mustFlow(t, harness, "amend", id, "+hot")
	for _, options := range [][]string{
		{"--task-binary=/x"}, {"--task-binary", "/x"}, {"--taskdata", "/x"}, {"--verbose"}, {"-v"},
		{"--verbose", "--task-binary", "/x"},
	} {
		if output := mustFlow(t, harness, append(options, "focus", "main")...); !strings.Contains(output, "main") {
			t.Errorf("%v focus main = %q, want the initiative focused", options, output)
		}
		if output := mustFlow(t, harness, append(options, "next", "-hot")...); strings.Contains(output, id) {
			t.Errorf("%v next -hot = %q, want the tag filter applied", options, output)
		}
	}
	if output := mustFlow(t, harness, "help"); !strings.Contains(output, "--task-binary=") {
		t.Errorf("root help = %q, want --task-binary", output)
	}
}
