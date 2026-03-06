package repl

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"

	"github.com/agent-cli/config"
	"github.com/agent-cli/internal/color"
	"github.com/agent-cli/internal/retry"
	"github.com/agent-cli/prompt"
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
	"github.com/agent-cli/validator"
)

// REPL is the interactive read-eval-print loop for the agent CLI.
type REPL struct {
	provider  provider.LLMProvider
	machine   *state.TaskStateMachine
	builder   *prompt.Builder
	validator *validator.Chain
	retry     *retry.Retrier
	scanner   *bufio.Scanner
	cfg       *config.Config
	mu        sync.Mutex
	cancel    context.CancelFunc
}

// llmAction is the parsed JSON response from the LLM.
type llmAction struct {
	Action   string   `json:"action"`
	Content  string   `json:"content"`
	NextStep *int     `json:"next_step"`
	Steps    []string `json:"steps"`
}

// New creates a new REPL with the given dependencies.
func New(cfg *config.Config, p provider.LLMProvider, machine *state.TaskStateMachine, builder *prompt.Builder, chain *validator.Chain) *REPL {
	return &REPL{
		provider:  p,
		machine:   machine,
		builder:   builder,
		validator: chain,
		retry:     retry.New(cfg.MaxRetries),
		scanner:   bufio.NewScanner(os.Stdin),
		cfg:       cfg,
	}
}

// Run starts the REPL loop. It blocks until the context is cancelled or the user exits.
func (r *REPL) Run(ctx context.Context) error {
	color.Println(color.Cyan, "agent-cli — interactive mode")
	color.Printf(color.Gray, "Provider: %s | Model: %s\n", r.provider.Name(), r.cfg.Model)
	color.Println(color.Gray, "Type /help for commands, /exit to quit.\n")

	// Handle SIGINT: cancel current request, not the whole REPL.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		for range sigCh {
			r.cancelRequest()
		}
	}()
	defer signal.Stop(sigCh)

	for {
		fmt.Fprint(os.Stderr, r.prompt())

		if !r.scanner.Scan() {
			// EOF
			return r.scanner.Err()
		}

		input := strings.TrimSpace(r.scanner.Text())
		if input == "" {
			continue
		}

		if strings.HasPrefix(input, "/") {
			r.handleCommand(ctx, input)
			continue
		}

		r.agentLoop(ctx, input)
	}
}

// prompt returns a dynamic prompt string based on the current phase.
func (r *REPL) prompt() string {
	phase := r.machine.State().Phase
	switch phase {
	case state.Idle:
		return color.Render(color.Green, "> ")
	case state.Planning:
		return color.Render(color.Blue, "[planning]> ")
	case state.Execution:
		return color.Render(color.Cyan, "[execution]> ")
	case state.Validation:
		return color.Render(color.Yellow, "[validation]> ")
	case state.Paused:
		return color.Render(color.Magenta, "[paused]> ")
	case state.Done:
		return color.Render(color.Green, "[done]> ")
	default:
		return "> "
	}
}

// agentLoop — основной цикл обработки пользовательского запроса через LLM.
// Этапы:
// 1. Авто-переход фаз: Idle→Planning, Done→Idle→Planning
// 2. Создание отменяемого контекста (для SIGINT)
// 3. Retry-цикл: сборка промпта → стриминг ответа → валидация
// 4. Парсинг JSON-ответа LLM в структуру llmAction
// 5. Обработка действия (plan/code/explain/done)
// 6. Сохранение в историю диалога
func (r *REPL) agentLoop(ctx context.Context, query string) {
	st := r.machine.State()

	// Этап 1: авто-переходы фаз.
	// Новый запрос в Idle → начинаем планирование.
	if st.Phase == state.Idle {
		if err := r.machine.Transition(state.Planning); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
	}

	// Новый запрос в Done → сбрасываем в Idle, затем начинаем планирование заново.
	if st.Phase == state.Done {
		if err := r.machine.Transition(state.Idle); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
		if err := r.machine.Transition(state.Planning); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
	}

	// Этап 2: контекст с отменой — SIGINT вызовет cancelRequest(), который отменит reqCtx.
	reqCtx, cancel := context.WithCancel(ctx)
	r.setCancel(cancel)
	defer func() {
		cancel()
		r.setCancel(nil)
	}()

	var resp provider.LLMResponse
	var streamErr error

	// Этап 3: retry-цикл с экспоненциальным backoff.
	// Внутри каждой попытки: собрать промпт → стримить ответ → валидировать.
	err := r.retry.Do(func(_ int) error {
		// Собираем промпт: [system, ...history, user_query].
		st = r.machine.State()
		msgs := r.builder.Build(query, st)

		req := provider.LLMRequest{
			Model:    r.cfg.Model,
			Messages: msgs,
		}

		// Запускаем стриминг — ответ приходит по частям через канал.
		ch, err := r.provider.Stream(reqCtx, req)
		if err != nil {
			return fmt.Errorf("repl: stream: %w", err)
		}

		// Читаем чанки из канала, печатаем в stdout и собираем полный ответ.
		var content strings.Builder
		gotDone := false
		for chunk := range ch {
			if chunk.Done {
				gotDone = true
				break
			}
			fmt.Fprint(os.Stdout, chunk.Delta)
			content.WriteString(chunk.Delta)
		}
		fmt.Fprintln(os.Stdout)

		// Проверяем, получили ли сигнал завершения от провайдера.
		if !gotDone {
			if reqCtx.Err() != nil {
				// Запрос был отменён пользователем (SIGINT).
				streamErr = reqCtx.Err()
				return nil
			}
			return fmt.Errorf("repl: stream ended without done signal")
		}

		resp = provider.LLMResponse{
			Content: normalizeResponse(extractJSON(stripCodeFence(content.String()))),
			Model:   r.cfg.Model,
		}

		// Валидация: формат JSON → инварианты кода → совместимость фаз.
		currentState := r.machine.State()
		vResult := r.validator.Validate(&resp, &currentState)
		RenderValidation(vResult)

		if !vResult.Valid {
			return fmt.Errorf("repl: validation failed")
		}

		return nil
	})

	if streamErr != nil {
		color.Println(color.Yellow, "Request cancelled.")
		return
	}

	if err != nil {
		color.Println(color.Red, "Error: "+err.Error())
		return
	}

	// Этап 4: парсим JSON-ответ LLM в структуру действия.
	var action llmAction
	if jsonErr := json.Unmarshal([]byte(resp.Content), &action); jsonErr != nil {
		color.Println(color.Red, "Error parsing LLM response: "+jsonErr.Error())
		return
	}

	// Этап 5: обработка действия (переходы фаз, установка плана, продвижение шагов).
	r.processAction(action)

	// Этап 6: сохраняем запрос и ответ в историю для контекста следующих запросов.
	r.builder.AppendToHistory(provider.Message{Role: "user", Content: query})
	r.builder.AppendToHistory(provider.Message{Role: "assistant", Content: resp.Content})
}

// processAction обрабатывает распаршенное действие LLM.
// Действия и их логика:
//   - "plan"    — создаёт план из шагов, переводит фазу Planning→Execution
//   - "code"    — контент уже напечатан при стриминге, ничего не делаем
//   - "explain" — аналогично code, контент уже выведен
//   - "done"    — завершает текущий шаг; если последний — Execution→Validation→Done,
//                 иначе продвигает на следующий шаг
func (r *REPL) processAction(a llmAction) {
	switch a.Action {
	case "plan":
		// Преобразуем текстовые шаги из LLM в структуры Step со статусом "pending".
		steps := make([]state.Step, len(a.Steps))
		for i, desc := range a.Steps {
			steps[i] = state.Step{
				Index:       i,
				Description: desc,
				Status:      "pending",
			}
		}
		// SetPlan сохранит шаги и пометит первый как "active".
		if err := r.machine.SetPlan(steps); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
		RenderPlan(r.machine.State().Plan)

		// План готов — переходим к выполнению.
		if err := r.machine.Transition(state.Execution); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
		}

	case "code", "explain":
		// Контент уже был напечатан в stdout во время стриминга.
		// Если LLM указал next_step, завершаем текущий шаг и продвигаемся.
		if a.NextStep != nil && *a.NextStep != r.machine.State().CurrentStep {
			if err := r.machine.AdvanceStep(); err != nil {
				color.Println(color.Red, "Error: "+err.Error())
			}
		}

	case "done":
		st := r.machine.State()
		isLastStep := st.CurrentStep >= len(st.Plan)-1

		if isLastStep {
			// Последний шаг: завершаем его и проходим Execution→Validation→Done.
			if err := r.machine.CompleteCurrentStep(); err != nil {
				color.Println(color.Red, "Error: "+err.Error())
				return
			}
			if err := r.machine.Transition(state.Validation); err != nil {
				color.Println(color.Red, "Error: "+err.Error())
				return
			}
			if err := r.machine.Transition(state.Done); err != nil {
				color.Println(color.Red, "Error: "+err.Error())
				return
			}
			color.Println(color.Green, "Task completed!")
			RenderPhase(state.Done)
		} else {
			// Не последний шаг: помечаем текущий done, активируем следующий.
			if err := r.machine.AdvanceStep(); err != nil {
				color.Println(color.Red, "Error: "+err.Error())
				return
			}
			newSt := r.machine.State()
			if newSt.CurrentStep < len(newSt.Plan) {
				color.Printf(color.Cyan, "Step %d/%d: %s\n",
					newSt.CurrentStep+1, len(newSt.Plan),
					newSt.Plan[newSt.CurrentStep].Description)
			}
		}
	}
}

// extractJSON извлекает первый полный JSON-объект из строки.
// Находит первый '{', затем проходит строку, считая вложенность '{}' и пропуская
// содержимое строковых литералов (чтобы '{' и '}' внутри "..." не ломали счётчик).
// Если JSON-объект не найден — возвращает исходную строку.
func extractJSON(s string) string {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return s
	}

	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(s); i++ {
		ch := s[i]

		if escaped {
			escaped = false
			continue
		}

		if ch == '\\' && inString {
			escaped = true
			continue
		}

		if ch == '"' {
			inString = !inString
			continue
		}

		if inString {
			continue
		}

		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}

	return s
}

// stripCodeFence убирает markdown code fence обёртку (```json ... ```) из строки.
// LLM иногда оборачивают JSON-ответ в code fence, несмотря на инструкции,
// и могут добавлять текст перед fence ("Here is my plan:\n```json\n...").
// Функция ищет первое вхождение ``` и извлекает содержимое между opening/closing fence.
func stripCodeFence(s string) string {
	trimmed := strings.TrimSpace(s)

	fenceIdx := strings.Index(trimmed, "```")
	if fenceIdx < 0 {
		return trimmed
	}

	after := trimmed[fenceIdx:]
	nlIdx := strings.IndexByte(after, '\n')
	if nlIdx < 0 {
		return trimmed
	}
	body := after[nlIdx+1:]

	body = strings.TrimSpace(body)
	if strings.HasSuffix(body, "```") {
		body = strings.TrimSuffix(body, "```")
	}
	return strings.TrimSpace(body)
}

// normalizeResponse исправляет типичные ошибки формата LLM-ответа.
// Если action="plan" и content — массив (LLM положил шаги туда), перемещает в steps.
func normalizeResponse(raw string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return raw
	}

	action, _ := m["action"].(string)
	if action == "plan" {
		if arr, ok := m["content"].([]any); ok {
			if _, hasSteps := m["steps"]; !hasSteps {
				m["steps"] = arr
			}
			m["content"] = "plan"
		}
	}

	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return string(out)
}

// setCancel сохраняет функцию отмены текущего запроса под мьютексом.
// Паттерн: SIGINT-горутина вызывает cancelRequest(), agentLoop вызывает setCancel().
// Мьютекс нужен, потому что SIGINT приходит из другой горутины.
func (r *REPL) setCancel(fn context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel = fn
}

// cancelRequest отменяет текущий LLM-запрос (если есть).
// Вызывается из SIGINT-горутины. Отмена context'а прерывает HTTP-запрос
// к провайдеру, но не убивает сам REPL — пользователь может продолжить работу.
func (r *REPL) cancelRequest() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}
