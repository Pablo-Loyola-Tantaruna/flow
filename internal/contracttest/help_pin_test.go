package contracttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

const helpPinPrompt = "$ jczl-flow "

// TestHelpOutputIsPinned holds every help text and the usage error byte for
// byte, so the command table can be restructured without changing what an agent
// reads (docs/characterization-tests.md). Each section of the golden file
// starts with the command that produced it. After an intended change, run the
// test with FLOW_UPDATE_PINS=1 and review the diff.
func TestHelpOutputIsPinned(t *testing.T) {
	t.Parallel()

	golden := filepath.Join("testdata", "help.txt")
	content, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read pinned help: %v", err)
	}
	harness := testharness.NewHarness(t, "project", "session")
	var got strings.Builder
	for line := range strings.Lines(string(content)) {
		command, ok := strings.CutPrefix(line, helpPinPrompt)
		if !ok {
			continue
		}
		// The usage error exits 1 on purpose; its text is what is pinned.
		output, _ := runFlow(t, harness, strings.Fields(command)...)
		got.WriteString(line + output)
	}
	if got.String() == string(content) {
		return
	}
	if os.Getenv("FLOW_UPDATE_PINS") != "" {
		if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
			t.Fatalf("update pinned help: %v", err)
		}
		return
	}
	want := strings.Split(string(content), "\n")
	for index, line := range strings.Split(got.String(), "\n") {
		if index >= len(want) || line != want[index] {
			t.Fatalf("help output changed at %s:%d\n got: %q\nwant: %q", golden, index+1, line, append(want, "")[min(index, len(want))])
		}
	}
	t.Fatalf("help output is shorter than %s", golden)
}
