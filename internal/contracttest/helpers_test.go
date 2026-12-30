package contracttest

import (
	"bytes"
	"context"
	"testing"

	flow "github.com/jacazul-ai/flow"
)

// These tests hold the workflow contract through flow.Run. The tests of the
// public Go API itself stay beside it, at the module root.

func run(t *testing.T, ctx context.Context, env flow.Env, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := flow.Run(ctx, args, env, flow.Streams{Stdout: &stdout, Stderr: &stderr})
	return code, stdout.String(), stderr.String()
}
