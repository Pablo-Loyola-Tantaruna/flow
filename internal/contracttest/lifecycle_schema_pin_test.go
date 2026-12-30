package contracttest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// TestLifecycleSchemaOutputPin freezes the CLI lifecycle output across changes
// to its migrations. Each command reopens the isolated database.
func TestLifecycleSchemaOutputPin(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	output := mustFlow(t, harness, "plan", "lifecycle", "EXECUTE|First", "TEST|Second")
	matches := regexp.MustCompile(`Created task ([0-9a-f]{8})`).FindAllStringSubmatch(output, -1)
	if len(matches) != 2 {
		t.Fatalf("plan output = %q, want two task UUIDs", output)
	}
	first, second := matches[0][1], matches[1][1]
	normalize := strings.NewReplacer(first, "<first>", second, "<second>")
	if got, want := normalize.Replace(output), "Created task <first>: [EXECUTE] First\nCreated task <second>: [TEST] Second\n"; got != want {
		t.Fatalf("plan output = %q, want %q", got, want)
	}
	for _, check := range []struct {
		args []string
		want string
	}{
		{[]string{"execute", first}, "Started task <first>\n"},
		{[]string{"outcome", first, "First complete"}, "Recorded outcome for task <first>\n"},
		{[]string{"done", first}, "Completed task <first>\nReady task <second>: [TEST] Second\n"},
		{[]string{"execute", second}, "Started task <second>\n"},
		{[]string{"discard", second}, "Discarded task <second>\n"},
		{[]string{"reopen", first}, "Reopened task <first>\n"},
	} {
		if got := normalize.Replace(mustFlow(t, harness, check.args...)); got != check.want {
			t.Fatalf("%v output = %q, want %q", check.args, got, check.want)
		}
	}
}
