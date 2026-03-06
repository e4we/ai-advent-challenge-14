package validator

import (
	"encoding/json"
	"fmt"

	"github.com/agent-cli/invariant"
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

// InvariantValidator checks code content against invariant rules.
type InvariantValidator struct {
	Rules []invariant.Rule
}

var _ Validator = (*InvariantValidator)(nil)

// Validate проверяет содержимое кода (action="code") на соответствие инвариантам.
// Для других действий (plan, explain, done) валидация пропускается.
// Делегирует проверку в invariant.Checker, который прогоняет regex-паттерны.
func (v *InvariantValidator) Validate(resp *provider.LLMResponse, st *state.TaskState) Result {
	var res Result
	res.Valid = true

	var parsed struct {
		Action  string `json:"action"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(resp.Content), &parsed); err != nil {
		// Defer JSON errors to FormatValidator.
		return res
	}

	if parsed.Action != "code" {
		return res
	}

	checker := invariant.Checker{Rules: v.Rules}
	passed, errs, warns := checker.Check(parsed.Content)

	for _, e := range errs {
		res.Errors = append(res.Errors, fmt.Sprintf("validator: invariant: %s", e))
	}
	for _, w := range warns {
		res.Warnings = append(res.Warnings, fmt.Sprintf("validator: invariant: %s", w))
	}

	if !passed {
		res.Valid = false
	}

	return res
}
