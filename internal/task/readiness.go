package task

import "time"

// Readiness says whether a pending task can start now.
type Readiness string

const (
	// ReadinessReady means nothing holds the task back.
	ReadinessReady Readiness = "READY"
	// ReadinessWaiting means only a future wait date holds the task back.
	ReadinessWaiting Readiness = "WAITING"
	// ReadinessBlocked means a dependency is unfinished.
	ReadinessBlocked Readiness = "BLOCKED"
)

// ReadinessOf classifies a pending task. The byID map must hold every task of
// the project: dependencies cross initiatives, and one missing from the map
// counts as unfinished. An unfinished dependency wins over a wait date.
func ReadinessOf(current Task, byID map[string]Task, now time.Time) Readiness {
	switch {
	case hasUnfinishedDependency(current, byID):
		return ReadinessBlocked
	case isWaiting(current, now):
		return ReadinessWaiting
	}
	return ReadinessReady
}

// ByID indexes tasks for ReadinessOf.
func ByID(tasks []Task) map[string]Task {
	byID := make(map[string]Task, len(tasks))
	for _, current := range tasks {
		byID[current.ID] = current
	}
	return byID
}

// ReleasesDependents reports whether tasks depending on this one may start.
// Archived and trashed tasks no longer hold anything back.
func (current Task) ReleasesDependents() bool {
	return current.Bucket != BucketActive || current.Status == Completed
}

func hasUnfinishedDependency(current Task, byID map[string]Task) bool {
	for _, dependencyID := range current.Dependencies {
		dependency, ok := byID[dependencyID]
		if !ok || !dependency.ReleasesDependents() {
			return true
		}
	}
	return false
}

func isWaiting(current Task, now time.Time) bool {
	return current.WaitUntil > now.UTC().Format("2006-01-02")
}
