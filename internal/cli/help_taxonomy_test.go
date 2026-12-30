package cli

import "testing"

func TestHelpTaxonomyHasUniqueCommandsAndValidAliases(t *testing.T) {
	t.Parallel()

	groups := make(map[string]struct{})
	for _, group := range helpGroupOrder() {
		if _, exists := groups[group]; exists {
			t.Fatalf("help group %q is listed more than once", group)
		}
		groups[group] = struct{}{}
	}

	specs := commandSpecs()
	entries := make(map[string]CommandSpec, len(specs))
	for _, entry := range specs {
		if entry.Name == "" {
			t.Fatal("help entry has no name")
		}
		if _, exists := entries[entry.Name]; exists {
			t.Fatalf("help command %q is duplicated", entry.Name)
		}
		entries[entry.Name] = entry
		if _, exists := groups[entry.Category]; !exists {
			t.Fatalf("help command %q has unknown group %q", entry.Name, entry.Category)
		}
		if entry.Canonical == "" {
			t.Fatalf("help command %q has no canonical command", entry.Name)
		}
	}

	for _, entry := range specs {
		canonical, exists := entries[entry.Canonical]
		if !exists {
			t.Fatalf("help command %q points to missing canonical %q", entry.Name, entry.Canonical)
		}
		if entry.Hidden && canonical.Hidden {
			t.Fatalf("alias %q points to hidden canonical %q", entry.Name, entry.Canonical)
		}
		if !entry.Hidden && entry.Name != entry.Canonical {
			t.Fatalf("visible command %q points to different canonical %q", entry.Name, entry.Canonical)
		}
		if entry.Category != canonical.Category {
			t.Fatalf("command %q group %q differs from canonical %q group %q", entry.Name, entry.Category, entry.Canonical, canonical.Category)
		}
	}
}

func TestHelpGroupOrderIsStable(t *testing.T) {
	t.Parallel()

	want := []string{
		groupStartAndOrganize,
		groupExamineState,
		groupWorkCurrentTask,
		groupChangeReprioritize,
		groupPreserveContext,
		groupMaintainDerived,
		groupPrepareIntegrate,
		groupMigrateLegacy,
	}
	got := helpGroupOrder()
	if len(got) != len(want) {
		t.Fatalf("help groups = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("help group %d = %q, want %q", index, got[index], want[index])
		}
	}
}
