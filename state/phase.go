package state

// Phase represents a stage in the task lifecycle.
type Phase string

// Task lifecycle phases.
const (
	Idle       Phase = "idle"
	Planning   Phase = "planning"
	Execution  Phase = "execution"
	Validation Phase = "validation"
	Done       Phase = "done"
	Paused     Phase = "paused"
)

// transitions определяет матрицу допустимых переходов между фазами.
// Граф переходов:
//   Idle → Planning                       (новая задача)
//   Planning → Execution | Paused         (план готов, или пауза)
//   Execution → Validation | Paused       (выполнение завершено, или пауза)
//   Validation → Execution | Done | Paused (откат к выполнению, завершение, или пауза)
//   Done → Idle                           (начать новую задачу)
//   Paused → {} (resume обрабатывается отдельно через PreviousPhase)
var transitions = map[Phase][]Phase{
	Idle:       {Planning},
	Planning:   {Execution, Paused},
	Execution:  {Validation, Paused},
	Validation: {Execution, Done, Paused},
	Paused:     {},
	Done:       {Idle},
}

// IsValidTransition reports whether moving from one phase to another is allowed.
func IsValidTransition(from, to Phase) bool {
	for _, allowed := range transitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}
