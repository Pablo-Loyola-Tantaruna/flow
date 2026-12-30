package contracttest

import (
	"context"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/task"
)

// A rejected amend changes nothing (#42).
func TestAmendAppliesEverythingOrNothing(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, betaID := pinFixture(t, "amend-pin")
	mustFlow(t, alpha, "amend", alphaID, "ticket=#1", "+kept")
	before := mustFlow(t, alpha, "tree", "amend-pin")

	for name, args := range map[string][]string{
		"unknown field":            {"decription=Typo"},
		"unknown field with valid": {"description=Changed", "ticket=#9", "prority=H", "+added"},
		"word without a field":     {"description=Changed", "stray"},
		"title over limit":         {"description=" + strings.Repeat("x", task.TitleMaxLength+1), "+added", "-kept"},
		"conflicting tags":         {"description=Changed", "+added", "-added"},
	} {
		code, stdout, stderr := run(t, context.Background(), flowEnv(alpha), append([]string{"amend", alphaID}, args...)...)
		if code == 0 || stdout != "" || !strings.Contains(stderr, "ACTION:") {
			t.Errorf("%s: amend = code %d, stdout %q, stderr %q; want an actionable refusal", name, code, stdout, stderr)
		}
	}
	if _, _, stderr := run(t, context.Background(), flowEnv(alpha), "amend", alphaID, "decription=Typo"); !strings.Contains(stderr, `"decription"`) {
		t.Errorf("amend stderr = %q, want the unknown field named", stderr)
	}
	if after := mustFlow(t, alpha, "tree", "amend-pin"); after != before {
		t.Fatalf("tree after refused amends = %q, want %q", after, before)
	}

	mustFlow(t, alpha, "amend", alphaID, "description=Changed = twice", "ticket=#2", "+added", "-kept")
	tree := mustFlow(t, alpha, "tree", "amend-pin")
	if !strings.Contains(tree, "Changed = twice") || !strings.Contains(tree, "added") || strings.Contains(tree, "kept") {
		t.Fatalf("tree after amend = %q, want every change", tree)
	}
	if got := mustFlow(t, beta, "tree", "amend-pin"); !strings.Contains(got, betaID) || strings.Contains(got, "Changed") {
		t.Fatalf("beta tree = %q, want untouched", got)
	}
}
