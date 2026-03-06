package prompt

import (
	"fmt"
	"strings"

	"github.com/agent-cli/config"
	"github.com/agent-cli/invariant"
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

const defaultMaxHistory = 50

// Builder assembles LLM message sequences from profile, invariants, history and query.
type Builder struct {
	profile    *config.Profile
	invariants []invariant.Rule
	history    []provider.Message
	maxHistory int
}

// NewBuilder creates a Builder with the given profile, compiled invariant rules and history limit.
// If maxHistory <= 0, the default of 50 is used.
func NewBuilder(profile *config.Profile, rules []invariant.Rule, maxHistory int) *Builder {
	if maxHistory <= 0 {
		maxHistory = defaultMaxHistory
	}
	return &Builder{
		profile:    profile,
		invariants: rules,
		maxHistory: maxHistory,
	}
}

// Build assembles the full message sequence for an LLM request:
// system message, last N history messages, and the user query.
func (b *Builder) Build(query string, taskState state.TaskState) []provider.Message {
	tail := b.history
	if len(tail) > b.maxHistory {
		tail = tail[len(tail)-b.maxHistory:]
	}

	msgs := make([]provider.Message, 0, 1+len(tail)+1)
	msgs = append(msgs, provider.Message{Role: "system", Content: b.renderSystem(taskState)})
	msgs = append(msgs, tail...)
	msgs = append(msgs, provider.Message{Role: "user", Content: query})
	return msgs
}

// AppendToHistory adds a message to the conversation history.
// Trimming happens lazily at Build time.
func (b *Builder) AppendToHistory(msg provider.Message) {
	b.history = append(b.history, msg)
}

// ClearHistory empties the conversation history while retaining allocated capacity.
func (b *Builder) ClearHistory() {
	b.history = b.history[:0]
}

// StatePrompt returns the rendered state snapshot, suitable for /status display.
func (b *Builder) StatePrompt(ts state.TaskState) string {
	return RenderState(ts)
}

// renderSystem собирает системный промпт из 4 слоёв:
//   1. SystemBase — базовая инструкция агента (роль, формат ответа, действия)
//   2. Profile — настройки языка, стиля и ограничений из конфига
//   3. Invariants — список regex-правил, которые LLM должен соблюдать в коде
//   4. State — текущая фаза, план и прогресс задачи (не добавляется в Idle)
func (b *Builder) renderSystem(ts state.TaskState) string {
	var sb strings.Builder

	// Слой 1: базовая инструкция (всегда присутствует).
	sb.WriteString(SystemBase)

	// Слой 2: профиль пользователя (если задан в конфиге).
	if b.profile != nil {
		if s := b.profile.String(); s != "" {
			sb.WriteString("\n\n## Profile\n")
			sb.WriteString(s)
		}
	}

	// Слой 3: инварианты — LLM видит правила и должен генерировать код, который им соответствует.
	if len(b.invariants) > 0 {
		sb.WriteString("\n\n## Invariants\n")
		for _, r := range b.invariants {
			fmt.Fprintf(&sb, "- [%s] %s (pattern: %s)\n", r.Severity, r.Description, r.Pattern)
		}
	}

	// Слой 4: snapshot текущего состояния задачи (фаза, план, текущий шаг).
	if ts.Phase != state.Idle {
		sb.WriteString("\n\n")
		sb.WriteString(RenderState(ts))
	}

	return sb.String()
}
