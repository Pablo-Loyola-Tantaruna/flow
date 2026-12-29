package flow_test

import (
	"context"
	"strings"
	"testing"
)

func TestTaskReferencesRespectProjectInSharedDatabase(t *testing.T) {
	alpha, beta, alphaShort, betaShort := pinFixture(t, "reference-scope")

	alphaTask := onlyPinnedTask(t, alpha, "reference-scope")
	betaTask := onlyPinnedTask(t, beta, "reference-scope")
	for _, tc := range []struct {
		name      string
		project   string
		reference string
	}{
		{"alpha reads beta short ID", "alpha", betaShort},
		{"alpha reads beta full ID", "alpha", betaTask.ID},
		{"beta reads alpha short ID", "beta", alphaShort},
		{"beta reads alpha full ID", "beta", alphaTask.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := flowEnv(alpha)
			if tc.project == "beta" {
				env = flowEnv(beta)
			}
			for _, args := range [][]string{
				{"notes", tc.reference},
				{"discard", tc.reference},
			} {
				code, stdout, stderr := run(t, context.Background(), env, args...)
				if code == 0 || !strings.Contains(stderr, "not found") {
					t.Errorf("%v: exit %d, stdout %q, stderr %q; want not found", args, code, stdout, stderr)
				}
			}
		})
	}
	if got := onlyPinnedTask(t, alpha, "reference-scope"); got.Status != "pending" {
		t.Errorf("alpha task was changed through beta: %+v", got)
	}
	if got := onlyPinnedTask(t, beta, "reference-scope"); got.Status != "pending" {
		t.Errorf("beta task was changed through alpha: %+v", got)
	}
}

func TestTaskReferencesAreLiteralPrefixes(t *testing.T) {
	alpha, beta, alphaShort, betaShort := pinFixture(t, "literal-reference")
	for _, tc := range []struct {
		reference string
	}{
		{alphaShort[:4] + "%"},
		{alphaShort[:4] + "_"},
		{"%"},
		{"_"},
	} {
		code, stdout, stderr := run(t, context.Background(), flowEnv(alpha), "discard", tc.reference)
		if code == 0 || !strings.Contains(stderr, "not found") {
			t.Errorf("discard %q: exit %d, stdout %q, stderr %q; want not found", tc.reference, code, stdout, stderr)
		}
	}
	if got := onlyPinnedTask(t, alpha, "literal-reference"); got.Status != "pending" {
		t.Errorf("alpha task was changed by wildcard: %+v", got)
	}
	if got := onlyPinnedTask(t, beta, "literal-reference"); got.Status != "pending" {
		t.Errorf("beta task was changed by wildcard: %+v", got)
	}
	// Valid references, including case-insensitive UUID input, still resolve.
	if output := mustFlow(t, alpha, "discard", strings.ToUpper(alphaShort)); !strings.Contains(output, alphaShort) {
		t.Errorf("valid short ID: %q", output)
	}
	if output := mustFlow(t, beta, "discard", betaShort); !strings.Contains(output, betaShort) {
		t.Errorf("valid short ID: %q", output)
	}
}
