package repl

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/agent-cli/internal/color"
	"github.com/agent-cli/state"
)

// handleCommand обрабатывает slash-команды пользователя.
// Команды:
//   /pause  — ставит задачу на паузу (сохраняет текущую фазу)
//   /resume — возобновляет задачу и автоматически продолжает агент-цикл
//   /status — выводит ID задачи, фазу, провайдер, модель и прогресс
//   /plan   — выводит текущее состояние плана в формате промпта
//   /model  — показывает или меняет модель на лету
//   /reset  — сбрасывает задачу и историю диалога
//   /help   — справка по командам
//   /exit   — выход из CLI
func (r *REPL) handleCommand(ctx context.Context, input string) {
	parts := strings.Fields(input)
	cmd := parts[0]

	switch cmd {
	case "/pause":
		if err := r.machine.Pause(); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
		RenderPhase(r.machine.State().Phase)

	case "/resume":
		if err := r.machine.Resume(); err != nil {
			color.Println(color.Red, "Error: "+err.Error())
			return
		}
		RenderPhase(r.machine.State().Phase)
		// После resume автоматически продолжаем выполнение.
		r.agentLoop(ctx, "continue from current step")

	case "/status":
		r.showStatus()

	case "/plan":
		st := r.machine.State()
		fmt.Fprintln(os.Stderr, r.builder.StatePrompt(st))

	case "/model":
		if len(parts) < 2 {
			color.Printf(color.Cyan, "Current model: %s\n", r.cfg.Model)
			return
		}
		// Смена модели на лету — следующий запрос пойдёт к новой модели.
		r.cfg.Model = parts[1]
		color.Printf(color.Green, "Model set to: %s\n", r.cfg.Model)

	case "/reset":
		r.resetTask()

	case "/help":
		r.showHelp()

	case "/exit", "/quit":
		color.Println(color.Gray, "Goodbye.")
		os.Exit(0)

	default:
		color.Printf(color.Yellow, "Unknown command: %s. Type /help for available commands.\n", cmd)
	}
}

// showStatus prints the current task status.
func (r *REPL) showStatus() {
	st := r.machine.State()
	color.Printf(color.Bold, "Task ID:   %s\n", st.ID)
	fmt.Fprintf(os.Stderr, "Phase:     ")
	RenderPhase(st.Phase)
	color.Printf(color.Gray, "Provider:  %s\n", r.provider.Name())
	color.Printf(color.Gray, "Model:     %s\n", r.cfg.Model)

	if len(st.Plan) > 0 {
		done := 0
		for _, s := range st.Plan {
			if s.Status == "done" {
				done++
			}
		}
		color.Printf(color.Cyan, "Progress:  %d/%d steps\n", done, len(st.Plan))
		RenderPlan(st.Plan)
	}
}

// resetTask creates a new state machine and clears history.
func (r *REPL) resetTask() {
	r.machine = state.New(r.cfg.StateDir)
	r.builder.ClearHistory()
	color.Println(color.Green, "Task reset. Starting fresh.")
	RenderPhase(r.machine.State().Phase)
}

// showHelp prints available commands.
func (r *REPL) showHelp() {
	help := []struct{ cmd, desc string }{
		{"/pause", "Pause the current task"},
		{"/resume", "Resume a paused task"},
		{"/status", "Show task status and progress"},
		{"/plan", "Show current plan state"},
		{"/model [name]", "Get or set the model"},
		{"/reset", "Reset task and start fresh"},
		{"/help", "Show this help"},
		{"/exit, /quit", "Exit the CLI"},
	}
	color.Println(color.Bold, "Available commands:")
	for _, h := range help {
		fmt.Fprintf(os.Stderr, "  %s%-14s%s %s\n", color.Cyan, h.cmd, color.Reset, h.desc)
	}
}

