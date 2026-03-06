package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/agent-cli/internal/uid"
)

// TaskState is a public snapshot of a task's current state.
type TaskState struct {
	ID            string         `json:"id"`
	Phase         Phase          `json:"phase"`
	PreviousPhase Phase          `json:"previous_phase,omitempty"`
	Plan          []Step         `json:"plan,omitempty"`
	CurrentStep   int            `json:"current_step"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// TaskStateMachine manages task state transitions and persistence.
type TaskStateMachine struct {
	state    *TaskState
	mu       sync.RWMutex
	stateDir string
}

// New creates a new TaskStateMachine with a generated ID and Idle phase.
func New(stateDir string) *TaskStateMachine {
	now := time.Now()
	return &TaskStateMachine{
		state: &TaskState{
			ID:        uid.New(),
			Phase:     Idle,
			CreatedAt: now,
			UpdatedAt: now,
		},
		stateDir: stateDir,
	}
}

// LoadFromDisk читает состояние задачи из JSON-файла и возвращает TaskStateMachine.
// stateDir определяется как директория файла (filepath.Dir), чтобы persist()
// сохранял состояние обратно в ту же директорию.
func LoadFromDisk(path string) (*TaskStateMachine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("state: load: %w", err)
	}

	var ts TaskState
	if err := json.Unmarshal(data, &ts); err != nil {
		return nil, fmt.Errorf("state: load: unmarshal: %w", err)
	}

	return &TaskStateMachine{
		state:    &ts,
		stateDir: filepath.Dir(path),
	}, nil
}

// Transition переводит задачу в новую фазу, если переход допустим.
// Проверяет переход по матрице transitions (см. phase.go).
// При каждом переходе обновляет UpdatedAt и сохраняет состояние на диск.
func (m *TaskStateMachine) Transition(to Phase) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !IsValidTransition(m.state.Phase, to) {
		return fmt.Errorf("state: invalid transition from %s to %s", m.state.Phase, to)
	}

	m.state.Phase = to
	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// Pause переводит задачу в фазу Paused, сохраняя текущую фазу в PreviousPhase.
// Нельзя поставить на паузу из Idle, Done или уже Paused.
func (m *TaskStateMachine) Pause() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch m.state.Phase {
	case Idle, Done, Paused:
		return fmt.Errorf("state: cannot pause from %s", m.state.Phase)
	}

	m.state.PreviousPhase = m.state.Phase
	m.state.Phase = Paused
	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// Resume возвращает задачу из Paused в фазу, сохранённую в PreviousPhase.
// Работает только из состояния Paused.
func (m *TaskStateMachine) Resume() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state.Phase != Paused {
		return fmt.Errorf("state: cannot resume from %s", m.state.Phase)
	}

	m.state.Phase = m.state.PreviousPhase
	m.state.PreviousPhase = ""
	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// SetPlan sets the task plan steps, marks the first step as active, and resets CurrentStep.
func (m *TaskStateMachine) SetPlan(steps []Step) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.state.Plan = steps
	m.state.CurrentStep = 0

	if len(steps) > 0 {
		m.state.Plan[0].Status = "active"
	}

	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// AdvanceStep marks the current step as done and activates the next one.
func (m *TaskStateMachine) AdvanceStep() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state.CurrentStep >= len(m.state.Plan)-1 {
		return fmt.Errorf("state: no more steps to advance")
	}

	m.state.Plan[m.state.CurrentStep].Status = "done"
	m.state.CurrentStep++
	m.state.Plan[m.state.CurrentStep].Status = "active"
	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// FailStep marks the current step as failed with the given reason.
func (m *TaskStateMachine) FailStep(reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state.CurrentStep < len(m.state.Plan) {
		m.state.Plan[m.state.CurrentStep].Status = "failed"
		m.state.Plan[m.state.CurrentStep].Result = reason
	}

	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// CompleteCurrentStep marks the current step as done without advancing.
func (m *TaskStateMachine) CompleteCurrentStep() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.CurrentStep >= len(m.state.Plan) {
		return fmt.Errorf("state: no current step to complete")
	}
	m.state.Plan[m.state.CurrentStep].Status = "done"
	m.state.UpdatedAt = time.Now()
	return m.persist()
}

// State возвращает глубокую копию текущего состояния задачи.
// Deep copy слайса Plan нужна, чтобы вызывающий код не мог
// случайно изменить внутреннее состояние машины через слайс.
func (m *TaskStateMachine) State() TaskState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := *m.state
	if m.state.Plan != nil {
		s.Plan = make([]Step, len(m.state.Plan))
		copy(s.Plan, m.state.Plan)
	}
	return s
}
