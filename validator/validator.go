package validator

import (
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

// Result holds the outcome of a validation check.
type Result struct {
	Valid    bool
	Errors   []string
	Warnings []string
}

// Validator checks an LLM response against the current task state.
type Validator interface {
	Validate(resp *provider.LLMResponse, st *state.TaskState) Result
}
