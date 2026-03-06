package state

import (
	"encoding/json"
	"fmt"
	"os"
)

// persist записывает текущее состояние задачи на диск в формате JSON.
// Файл: {stateDir}/task-{id}.json. Создаёт директорию при необходимости.
// Примечание: запись НЕ атомарна (os.WriteFile перезаписывает файл напрямую).
// При аварийном завершении во время записи файл может быть повреждён.
// Для учебного проекта это допустимо; в продакшене стоит писать во временный
// файл и делать os.Rename (атомарная замена на уровне ФС).
func (m *TaskStateMachine) persist() error {
	if err := os.MkdirAll(m.stateDir, 0755); err != nil {
		return fmt.Errorf("state: persist: %w", err)
	}

	data, err := json.MarshalIndent(m.state, "", "  ")
	if err != nil {
		return fmt.Errorf("state: persist: %w", err)
	}

	path := fmt.Sprintf("%s/task-%s.json", m.stateDir, m.state.ID)
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("state: persist: %w", err)
	}

	return nil
}
