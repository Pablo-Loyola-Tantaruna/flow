package contracttest

import (
	"context"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/task"
)

// A rejected plan leaves nothing behind (#42).
func TestPlanCreatesEverythingOrNothing(t *testing.T) {
	t.Parallel()

	alpha, beta, _, _ := pinFixture(t, "existing")
	tooLong := strings.Repeat("x", task.TitleMaxLength+1)
	for name, bad := range map[string]string{
		"empty description": "EXECUTE|",
		"blank spec":        " ",
		"invalid due date":  "EXECUTE|Task||someday",
		"title over limit":  tooLong,
	} {
		for _, initiative := range []string{"fresh", "existing"} {
			code, stdout, stderr := run(t, context.Background(), flowEnv(alpha), "plan", initiative, "First", "Second", bad)
			if code == 0 || !strings.Contains(stderr, "ACTION:") {
				t.Errorf("%s: plan %s = code %d, stderr %q; want an actionable refusal", name, initiative, code, stderr)
			}
			if strings.Contains(stdout, "Created task") {
				t.Errorf("%s: plan %s announced %q before failing", name, initiative, stdout)
			}
		}
	}
	if tasks := pinnedTasks(t, alpha, "existing"); len(tasks) != 1 {
		t.Fatalf("existing tasks = %+v, want only the original", tasks)
	}
	if listed := listedInitiatives(t, alpha, "--all", "--with-backlog"); len(listed) != 1 {
		t.Fatalf("initiatives = %+v, want no leftover", listed)
	}
	if tasks := pinnedTasks(t, beta, "existing"); len(tasks) != 1 {
		t.Fatalf("beta tasks = %+v, want untouched", tasks)
	}

	// The corrected command works and keeps the chain.
	ids := createdTaskIDs(mustFlow(t, alpha, "plan", "fresh", "First", "Second", "Third"))
	tree := mustFlow(t, alpha, "tree", "fresh")
	for index, marker := range []string{"[READY] ", "[BLOCKED] ", "[BLOCKED] "} {
		if !strings.Contains(tree, marker+ids[index]) {
			t.Fatalf("tree = %q, want %s%s", tree, marker, ids[index])
		}
	}
}
