package contracttest

import (
	"bytes"
	"context"
	"strings"
	"testing"

	flow "github.com/jacazul-ai/flow"
	"github.com/jacazul-ai/flow/internal/testharness"
)

func TestSchemaUpgradeAnnouncementCoversFreshOlderAndNewerDatabases(t *testing.T) {
	t.Parallel()

	fresh := testharness.NewHarness(t, "project", "fresh-schema")
	var freshStdout, freshStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(fresh), flow.Streams{Stdout: &freshStdout, Stderr: &freshStderr}); code != 0 {
		t.Fatalf("fresh schema status = %d\nstdout=%s\nstderr=%s", code, freshStdout.String(), freshStderr.String())
	}
	if strings.Contains(freshStderr.String(), "Schema upgrade required") {
		t.Fatalf("fresh schema announced an upgrade: %q", freshStderr.String())
	}

	older := testharness.NewHarness(t, "project", "older-schema")
	testharness.DowngradeSchema(t, older.DatabasePath)
	var olderStdout, olderStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(older), flow.Streams{Stdout: &olderStdout, Stderr: &olderStderr}); code != 0 {
		t.Fatalf("older schema status = %d\nstdout=%s\nstderr=%s", code, olderStdout.String(), olderStderr.String())
	}
	if !strings.Contains(olderStderr.String(), "Schema upgrade required: v14 -> v19") {
		t.Fatalf("older schema stderr = %q, want upgrade notice", olderStderr.String())
	}

	newer := testharness.NewHarness(t, "project", "newer-schema")
	testharness.SetSchemaVersion(t, newer.DatabasePath, 99)
	var newerStdout, newerStderr bytes.Buffer
	if code := flow.Run(context.Background(), []string{"status"}, flowEnv(newer), flow.Streams{Stdout: &newerStdout, Stderr: &newerStderr}); code == 0 || !strings.Contains(newerStderr.String(), "newer than") {
		t.Fatalf("newer schema status = %d\nstdout=%s\nstderr=%s", code, newerStdout.String(), newerStderr.String())
	}
}
