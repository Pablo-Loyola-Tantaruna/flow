package cli

import (
	"slices"
	"strings"

	"github.com/jacazul-ai/flow/internal/config"
)

// commandIndex returns the position of the command name, after the leading
// global options and their values, or len(args) when there is none.
func commandIndex(args []string) int {
	valueOptions := config.ValueOptions()
	index := 0
	for index < len(args) && strings.HasPrefix(args[index], "-") {
		name, isLong := strings.CutPrefix(args[index], "--")
		if isLong && slices.Contains(valueOptions, name) {
			index++
		}
		index++
	}
	return min(index, len(args))
}

// NormalizeFocusAlias rewrites "focus <plan>" shorthand into "focus plan <plan>"
// and appends "show" to a bare "focus", skipping leading global options.
func NormalizeFocusAlias(args []string) []string {
	index := commandIndex(args)
	if index == len(args) || args[index] != "focus" {
		return args
	}
	if index+1 == len(args) {
		return slices.Concat(args, []string{"show"})
	}
	next := args[index+1]
	switch {
	case slices.Contains([]string{"show", "plan", "ini", "task", "pop", "clear", "back", "ind", "interest"}, next):
		return args
	case isFormatFlag(next):
		// The show form is the only focus form that reports.
		return slices.Insert(slices.Clone(args), index+1, "show")
	case next == "" || next[0] == '-':
		return args
	}
	return slices.Insert(slices.Clone(args), index+1, "plan")
}

func isFormatFlag(arg string) bool {
	return arg == "--format" || strings.HasPrefix(arg, "--format=")
}
