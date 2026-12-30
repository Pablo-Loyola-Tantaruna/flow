package task

import (
	"testing"
	"time"
)

func TestReadinessOf(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 10, 23, 0, 0, 0, time.UTC)
	byID := ByID([]Task{
		{ID: "open", Bucket: BucketActive, Status: Pending},
		{ID: "done", Bucket: BucketActive, Status: Completed},
		{ID: "archived", Bucket: BucketArchive, Status: Pending},
		{ID: "trashed", Bucket: BucketTrash, Status: Pending},
	})
	for name, test := range map[string]struct {
		current Task
		want    Readiness
	}{
		"free":                     {Task{}, ReadinessReady},
		"finished dependency":      {Task{Dependencies: []string{"done"}}, ReadinessReady},
		"open dependency":          {Task{Dependencies: []string{"done", "open"}}, ReadinessBlocked},
		"unknown dependency":       {Task{Dependencies: []string{"missing"}}, ReadinessBlocked},
		"archived dependencies":    {Task{Dependencies: []string{"archived", "trashed"}}, ReadinessReady},
		"wait until today":         {Task{WaitUntil: "2026-05-10"}, ReadinessReady},
		"wait until tomorrow":      {Task{WaitUntil: "2026-05-11"}, ReadinessWaiting},
		"open dependency and wait": {Task{Dependencies: []string{"open"}, WaitUntil: "2026-05-11"}, ReadinessBlocked},
	} {
		if got := ReadinessOf(test.current, byID, now); got != test.want {
			t.Errorf("%s = %s, want %s", name, got, test.want)
		}
	}
}

func TestArchivedDependencyDoesNotLowerUrgency(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC)
	tasks := []Task{
		{ID: "archived", Bucket: BucketArchive, Status: Pending},
		{ID: "dependent", Bucket: BucketActive, Status: Pending, Dependencies: []string{"archived"}},
		{ID: "free", Bucket: BucketActive, Status: Pending},
	}
	ApplyUrgencyScores(tasks, now)
	if tasks[1].UrgencyScore != tasks[2].UrgencyScore {
		t.Fatalf("urgency = %v, want %v: an archived dependency blocks nothing", tasks[1].UrgencyScore, tasks[2].UrgencyScore)
	}
}
