package contracttest

import (
	"testing"

	"github.com/jacazul-ai/flow/internal/testharness"
)

// These contracts keep the lifecycle of an initiative in step with its tasks
// (#42).

func requireInitiativeStatus(t *testing.T, harness *testharness.Harness, initiative string, want string) {
	t.Helper()
	got := listedInitiatives(t, harness, "--all", "--with-backlog")[initiative]
	if got.Status != want {
		t.Fatalf("%s of %s = %+v, want status %s", initiative, harness.ProjectID, got, want)
	}
}

func TestInitiativeStatusFollowsItsTasks(t *testing.T) {
	t.Parallel()

	alpha, beta, alphaID, betaID := pinFixture(t, "cycle")
	complete(t, alpha, alphaID)
	complete(t, beta, betaID)
	requireInitiativeStatus(t, alpha, "cycle", "completed")

	mustFlow(t, alpha, "reopen", alphaID)
	requireInitiativeStatus(t, alpha, "cycle", "active")
	requireInitiativeStatus(t, beta, "cycle", "completed")
	if _, ok := listedInitiatives(t, alpha)["cycle"]; !ok {
		t.Fatal("plans hides an initiative with reopened work")
	}

	mustFlow(t, alpha, "discard", alphaID)
	requireInitiativeStatus(t, alpha, "cycle", "completed")

	added := planOne(t, alpha, "cycle", "More work")
	requireInitiativeStatus(t, alpha, "cycle", "active")
	requireInitiativeStatus(t, beta, "cycle", "completed")
	complete(t, alpha, added)
	requireInitiativeStatus(t, alpha, "cycle", "completed")
}

func TestBacklogSurvivesTaskChanges(t *testing.T) {
	t.Parallel()

	harness := testharness.NewHarness(t, "project", "session")
	id := planOne(t, harness, "paused", "Paused task")
	mustFlow(t, harness, "backlog", "paused")

	complete(t, harness, id)
	requireInitiativeStatus(t, harness, "paused", "backlog")
	mustFlow(t, harness, "reopen", id)
	requireInitiativeStatus(t, harness, "paused", "backlog")
	mustFlow(t, harness, "discard", id)
	requireInitiativeStatus(t, harness, "paused", "backlog")
	added := planOne(t, harness, "paused", "Added while paused")
	requireInitiativeStatus(t, harness, "paused", "backlog")

	mustFlow(t, harness, "activate", "paused")
	requireInitiativeStatus(t, harness, "paused", "active")
	mustFlow(t, harness, "backlog", "paused")
	complete(t, harness, added)
	mustFlow(t, harness, "activate", "paused")
	requireInitiativeStatus(t, harness, "paused", "completed")
}
