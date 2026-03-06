package validator

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

// FormatValidator checks that the LLM response is valid JSON with required fields.
type FormatValidator struct{}

var _ Validator = (*FormatValidator)(nil)

// Validate checks that resp.Content is valid JSON with required action and content fields.
func (f *FormatValidator) Validate(resp *provider.LLMResponse, st *state.TaskState) Result {
	var res Result
	res.Valid = true

	var m map[string]any
	if err := json.Unmarshal([]byte(resp.Content), &m); err != nil {
		res.Valid = false
		res.Errors = append(res.Errors, fmt.Sprintf("validator: format: invalid JSON: %v", err))
		return res
	}

	// action: required, string, one of plan|code|explain|done
	actionVal, ok := m["action"]
	if !ok {
		res.Valid = false
		res.Errors = append(res.Errors, "validator: format: missing required field \"action\"")
	} else {
		action, ok := actionVal.(string)
		if !ok {
			res.Valid = false
			res.Errors = append(res.Errors, "validator: format: field \"action\" must be a string")
		} else {
			switch action {
			case "plan", "code", "explain", "done":
				// valid
			default:
				res.Valid = false
				res.Errors = append(res.Errors, fmt.Sprintf("validator: format: unknown action %q", action))
			}

			// action="plan" → check for steps field
			if action == "plan" {
				if _, hasSteps := m["steps"]; !hasSteps {
					res.Warnings = append(res.Warnings, "validator: format: action \"plan\" without \"steps\" field")
				}
			}
		}
	}

	// content: required, string, non-empty
	contentVal, ok := m["content"]
	if !ok {
		res.Valid = false
		res.Errors = append(res.Errors, "validator: format: missing required field \"content\"")
	} else {
		content, ok := contentVal.(string)
		if !ok {
			res.Valid = false
			res.Errors = append(res.Errors, "validator: format: field \"content\" must be a string")
		} else if content == "" {
			res.Valid = false
			res.Errors = append(res.Errors, "validator: format: field \"content\" must not be empty")
		}
	}

	// next_step: необязательное поле, но если указано — должно быть числом
	// в диапазоне [0, len(Plan)). Проверка диапазона защищает от индексов
	// вне границ массива при обработке действия в REPL.
	if nsVal, ok := m["next_step"]; ok && nsVal != nil {
		ns, ok := toInt(nsVal)
		if !ok {
			res.Valid = false
			res.Errors = append(res.Errors, "validator: format: field \"next_step\" must be a number")
		} else if st != nil && len(st.Plan) > 0 && (ns < 0 || ns >= len(st.Plan)) {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf("validator: format: next_step %d out of range [0, %d)", ns, len(st.Plan)))
		}
	}

	return res
}

// toInt конвертирует JSON-значение в int.
// JSON числа декодируются как float64, но LLM иногда возвращает числа как строки.
func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(n)
		if err != nil {
			return 0, false
		}
		return i, true
	default:
		return 0, false
	}
}
