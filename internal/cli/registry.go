package cli

import (
	"fmt"
	"slices"

	"github.com/jessevdk/go-flags"
)

// CommandSpec describes one command exposed by the flow CLI.
type CommandSpec struct {
	Name        string
	Summary     string
	Description string
	Category    string
	Topic       string
	// Hidden keeps a compatibility name out of the root help.
	Hidden        bool
	ArgsUsage     string
	Aliases       []string
	Examples      []string
	Prerequisites []string
	Effects       []string
	NextAction    string
	// Canonical is the command a hidden name stands for, or the name itself.
	Canonical string
	// HandlerFactory builds the command. Only a help entry for one of the
	// Aliases of its canonical command has none: the parser routes it there.
	HandlerFactory func() flags.Commander
}

// CommandGroup contains the commands shown under one root-help category.
type CommandGroup struct {
	Name     string
	Commands []CommandSpec
}

// CommandRegistry owns command routing and help metadata.
type CommandRegistry struct {
	specs []CommandSpec
}

// NewCommandRegistry creates the canonical command registry.
func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{specs: commandSpecs()}
}

// Register adds every command to the parser and configures aliases. It fails
// on a documented command that nothing would run.
func (r *CommandRegistry) Register(parser *flags.Parser) error {
	if parser == nil {
		return fmt.Errorf("command registry requires a parser")
	}

	for _, spec := range r.specs {
		if spec.HandlerFactory == nil {
			if canonical, ok := r.Find(spec.Canonical); ok && slices.Contains(canonical.Aliases, spec.Name) {
				continue
			}
			return fmt.Errorf("command %q has no handler and is not an alias of %q", spec.Name, spec.Canonical)
		}

		command, err := parser.AddCommand(
			spec.Name,
			spec.Summary,
			spec.Description,
			spec.HandlerFactory(),
		)
		if err != nil {
			return fmt.Errorf("register command %q: %w", spec.Name, err)
		}
		command.Hidden = spec.Hidden
		command.Aliases = spec.Aliases
	}
	return nil
}

// CommonGroups returns root-help groups in their stable display order.
func (r *CommandRegistry) CommonGroups() []CommandGroup {
	groups := make([]CommandGroup, 0, len(helpGroupOrder()))
	for _, category := range helpGroupOrder() {
		group := CommandGroup{Name: category}
		for _, spec := range r.specs {
			if !spec.Hidden && spec.Category == category {
				group.Commands = append(group.Commands, spec)
			}
		}
		if len(group.Commands) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

// Find resolves a canonical command or compatibility alias.
func (r *CommandRegistry) Find(name string) (CommandSpec, bool) {
	for _, spec := range r.specs {
		if spec.Name == name {
			return spec, true
		}
	}
	return CommandSpec{}, false
}

// All returns command specifications, optionally including hidden aliases.
func (r *CommandRegistry) All(includeHidden bool) []CommandSpec {
	all := make([]CommandSpec, 0, len(r.specs))
	for _, spec := range r.specs {
		if spec.Hidden && !includeHidden {
			continue
		}
		all = append(all, spec)
	}
	return all
}

// RegisterCommands registers the canonical command tree.
func RegisterCommands(parser *flags.Parser) error {
	return NewCommandRegistry().Register(parser)
}
