package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacazul-ai/flow/internal/task"
)

func TestTitleHelpStatesTheEnforcedLimits(t *testing.T) {
	t.Parallel()

	want := []string{
		fmt.Sprintf("over %d characters", task.TitleWarningLength),
		fmt.Sprintf("over %d.", task.TitleMaxLength),
	}
	checked := 0
	for _, entry := range commandSpecs() {
		switch entry.Name {
		case "plan", "amend", "rename":
		default:
			continue
		}
		checked++
		effects := strings.Join(entry.Effects, "\n")
		for _, limit := range want {
			if !strings.Contains(effects, limit) {
				t.Errorf("%s help = %q, want %q", entry.Name, effects, limit)
			}
		}
	}
	if checked != 3 {
		t.Fatalf("checked %d help entries, want plan, amend and rename", checked)
	}
}
