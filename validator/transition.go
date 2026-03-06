package validator

import (
	"encoding/json"
	"fmt"

	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

// TransitionValidator checks phase/action compatibility.
type TransitionValidator struct{}

var _ Validator = (*TransitionValidator)(nil)

// Validate проверяет совместимость действия LLM с текущей фазой задачи.
// Три правила:
//   1. code запрещён в фазе Planning (сначала нужен план)
//   2. plan в фазе Execution — подозрительно (warning, не ошибка)
//   3. done запрещён, если есть незавершённые шаги плана
func (t *TransitionValidator) Validate(resp *provider.LLMResponse, st *state.TaskState) Result {
	var res Result
	res.Valid = true

	var parsed struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(resp.Content), &parsed); err != nil {
		// Defer JSON errors to FormatValidator.
		return res
	}

	if st == nil {
		return res
	}

	// Rule 1: cannot produce code during planning.
	if st.Phase == state.Planning && parsed.Action == "code" {
		res.Valid = false
		res.Errors = append(res.Errors, "validator: transition: action \"code\" not allowed in planning phase")
	}

	// Rule 2: planning during execution is suspicious.
	if st.Phase == state.Execution && parsed.Action == "plan" {
		res.Warnings = append(res.Warnings, "validator: transition: action \"plan\" during execution phase")
	}

	// Rule 3: "done" requires an active current step to complete.
	if parsed.Action == "done" && len(st.Plan) > 0 {
		if st.CurrentStep >= len(st.Plan) {
			res.Valid = false
			res.Errors = append(res.Errors, "validator: transition: no current step to complete")
		} else if st.Plan[st.CurrentStep].Status != "active" {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf(
				"validator: transition: current step %d has status %q, expected \"active\"",
				st.CurrentStep, st.Plan[st.CurrentStep].Status,
			))
		}
	}

	return res
}
