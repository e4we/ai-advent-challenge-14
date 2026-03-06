package prompt

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/agent-cli/state"
)

// SystemBase is the base instruction included in every system message.
const SystemBase = `You are a task-execution agent. Work strictly by plan.

RESPONSE FORMAT — valid JSON only (no code fences, no extra text before or after):
{"action": "plan|code|explain|done", "content": "...", "next_step": null or step_number}

When action is "plan", include a "steps" array:
{"action": "plan", "content": "summary of the plan", "steps": ["step 1", "step 2", ...]}

Actions:
- "plan": create a task plan with a steps array of step descriptions
- "code": write code for current step
- "explain": explain approach or answer question
- "done": mark current step as complete`

var tmplFuncs = template.FuncMap{
	"statusIcon": func(s string) string {
		switch s {
		case "done":
			return "✓"
		case "active":
			return "→"
		case "failed":
			return "✗"
		default:
			return "○"
		}
	},
	"inc": func(i int) int { return i + 1 },
}

const stateTemplate = `## Task State
Phase: {{.Phase}}
{{- if .Plan}}
Step: {{inc .CurrentStep}}/{{len .Plan}}
Plan:
{{range $i, $s := .Plan}}  {{statusIcon $s.Status}} {{inc $i}}. {{$s.Description}} [{{$s.Status}}]
{{end}}
{{- end}}`

var stateTmpl = template.Must(template.New("state").Funcs(tmplFuncs).Parse(stateTemplate))

// RenderState renders the task state snapshot for embedding in prompts or display.
func RenderState(ts state.TaskState) string {
	var b strings.Builder
	if err := stateTmpl.Execute(&b, ts); err != nil {
		return fmt.Sprintf("Phase: %s", ts.Phase)
	}
	return b.String()
}
