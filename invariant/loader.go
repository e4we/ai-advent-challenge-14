package invariant

import (
	"fmt"

	"github.com/agent-cli/config"
)

// LoadFromConfig converts config invariant definitions into compiled Rules.
// Returns an error if any pattern fails to compile.
func LoadFromConfig(defs []config.InvariantDef) ([]Rule, error) {
	rules := make([]Rule, len(defs))

	for i, d := range defs {
		rules[i] = Rule{
			Description: d.Description,
			Severity:    d.Severity,
			Pattern:     d.Pattern,
		}
		if err := rules[i].Compile(); err != nil {
			return nil, fmt.Errorf("invariant: load rule %d: %w", i, err)
		}
	}

	return rules, nil
}
