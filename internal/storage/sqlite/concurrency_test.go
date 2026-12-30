package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jacazul-ai/flow/internal/task"
)

// Two processes that change the same task must see each other: the second one
// decides on the state the first one left, never on an older read.
func TestConcurrentDiscardsCloseATaskOnce(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "flow.db")
	stores := make([]*Store, 4)
	for index := range stores {
		store, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		stores[index] = store
	}
	initiative, err := stores[0].GetOrCreateInitiative(ctx, task.CreateInitiativeInput{ProjectID: "project", Name: "race"})
	if err != nil {
		t.Fatal(err)
	}
	for range 25 {
		created, err := stores[0].CreateTask(ctx, task.CreateTaskInput{InitiativeID: initiative.ID, Description: "Contended"})
		if err != nil {
			t.Fatal(err)
		}
		results := make([]error, len(stores))
		start := make(chan struct{})
		var group sync.WaitGroup
		for index, store := range stores {
			group.Go(func() {
				<-start
				results[index] = store.DiscardTask(ctx, created.ID)
			})
		}
		close(start)
		group.Wait()

		succeeded := 0
		for _, err := range results {
			if err == nil {
				succeeded++
			} else if !strings.Contains(err.Error(), "already COMPLETED") {
				t.Fatalf("losing discard = %v, want the state left by the winner", err)
			}
		}
		annotations, err := stores[0].ListAnnotations(ctx, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if succeeded != 1 || len(annotations) != 1 {
			t.Fatalf("discards succeeded %d times with %d audit records, want one each: %v", succeeded, len(annotations), results)
		}
	}
}
