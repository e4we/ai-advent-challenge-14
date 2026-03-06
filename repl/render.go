package repl

import (
	"fmt"
	"os"

	"github.com/agent-cli/internal/color"
	"github.com/agent-cli/state"
	"github.com/agent-cli/validator"
)

// RenderPhase prints the current phase with color to stderr.
func RenderPhase(phase state.Phase) {
	var c string
	switch phase {
	case state.Idle:
		c = color.Gray
	case state.Planning:
		c = color.Blue
	case state.Execution:
		c = color.Cyan
	case state.Validation:
		c = color.Yellow
	case state.Done:
		c = color.Green
	case state.Paused:
		c = color.Magenta
	default:
		c = color.Reset
	}
	fmt.Fprintf(os.Stderr, "%s[%s]%s\n", c, phase, color.Reset)
}

// RenderPlan prints the task plan with status icons to stderr.
func RenderPlan(steps []state.Step) {
	if len(steps) == 0 {
		fmt.Fprintln(os.Stderr, "No plan yet.")
		return
	}
	for _, s := range steps {
		var icon string
		var c string
		switch s.Status {
		case "done":
			icon = "✓"
			c = color.Green
		case "active":
			icon = "→"
			c = color.Cyan
		case "failed":
			icon = "✗"
			c = color.Red
		default:
			icon = "○"
			c = color.Gray
		}
		fmt.Fprintf(os.Stderr, "  %s%s %d. %s%s\n", c, icon, s.Index+1, s.Description, color.Reset)
	}
}

// RenderValidation prints validation results to stderr.
func RenderValidation(r validator.Result) {
	if r.Valid {
		color.Println(color.Green, "Validation: Pass")
	} else {
		color.Println(color.Red, "Validation: Fail")
	}
	for _, e := range r.Errors {
		color.Println(color.Red, "  ERROR: "+e)
	}
	for _, w := range r.Warnings {
		color.Println(color.Yellow, "  WARN: "+w)
	}
}
