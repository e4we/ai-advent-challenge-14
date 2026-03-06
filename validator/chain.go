package validator

import (
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

// Chain runs multiple validators and merges their results.
type Chain struct {
	validators []Validator
}

var _ Validator = (*Chain)(nil)

// NewChain creates a Chain from the given validators.
func NewChain(vs ...Validator) *Chain {
	return &Chain{validators: vs}
}

// Validate запускает все валидаторы цепочки и объединяет результаты.
// Без short-circuit: все валидаторы выполняются, даже если первый уже нашёл ошибку.
// Это даёт полную картину всех проблем за один проход.
func (c *Chain) Validate(resp *provider.LLMResponse, st *state.TaskState) Result {
	var merged Result
	merged.Valid = true

	for _, v := range c.validators {
		r := v.Validate(resp, st)
		if !r.Valid {
			merged.Valid = false
		}
		merged.Errors = append(merged.Errors, r.Errors...)
		merged.Warnings = append(merged.Warnings, r.Warnings...)
	}

	return merged
}
