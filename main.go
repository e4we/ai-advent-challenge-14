package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/agent-cli/cmd"
	"github.com/agent-cli/config"
	"github.com/agent-cli/invariant"
	"github.com/agent-cli/prompt"
	"github.com/agent-cli/provider"
	"github.com/agent-cli/repl"
	"github.com/agent-cli/state"
	"github.com/agent-cli/validator"
)

var version = "dev"

// main — точка входа. Парсит CLI-аргументы и маршрутизирует
// по подкомандам: run (запуск REPL), status, list, version.
func main() {
	args := cmd.Parse()

	switch args.Command {
	case "version":
		fmt.Printf("agent-cli %s\n", version)
	case "status":
		runStatus(args)
	case "list":
		runList(args)
	case "run":
		if err := runREPL(args); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args.Command)
		os.Exit(1)
	}
}

// runREPL инициализирует все компоненты агента и запускает интерактивный REPL.
// Последовательность инициализации:
// 1. Загрузка конфигурации из JSON-файла
// 2. Применение CLI-флагов поверх конфига (provider, model, base_url)
// 3. Создание LLM-провайдера (anthropic/openai/local)
// 4. Создание или восстановление TaskStateMachine (--resume загружает с диска)
// 5. Загрузка и компиляция инвариантных правил (regex-проверки кода)
// 6. Создание Builder (сборщик промптов) и Chain (цепочка валидаторов)
// 7. Запуск REPL с graceful shutdown по SIGTERM
func runREPL(args *cmd.Args) error {
	// Шаг 1: загрузка конфигурации (JSON-файл + env-переменные + дефолты).
	cfg, err := config.Load(args.ConfigPath)
	if err != nil {
		return fmt.Errorf("main: %w", err)
	}

	// Шаг 2: CLI-флаги имеют приоритет над значениями из конфига.
	if args.Provider != "" {
		cfg.Provider = args.Provider
	}
	if args.Model != "" {
		cfg.Model = args.Model
	}
	if args.BaseURL != "" {
		cfg.BaseURL = args.BaseURL
	}

	// Шаг 3: создание провайдера по имени из конфига.
	p, err := createProvider(cfg)
	if err != nil {
		return fmt.Errorf("main: %w", err)
	}

	// Шаг 4: state machine — либо новая (Idle), либо восстановленная из JSON-файла.
	var machine *state.TaskStateMachine
	if args.Resume != "" {
		machine, err = state.LoadFromDisk(args.Resume)
		if err != nil {
			return fmt.Errorf("main: resume: %w", err)
		}
	} else {
		machine = state.New(cfg.StateDir)
	}

	// Шаг 5: компиляция regex-паттернов инвариантов из конфига.
	rules, err := invariant.LoadFromConfig(cfg.Invariants)
	if err != nil {
		return fmt.Errorf("main: %w", err)
	}

	// Шаг 6: сборщик промптов (4 слоя: base, profile, invariants, state)
	// и цепочка валидаторов (формат → инварианты → переходы фаз).
	builder := prompt.NewBuilder(&cfg.Profile, rules, 20)

	chain := validator.NewChain(
		&validator.FormatValidator{},
		&validator.InvariantValidator{Rules: rules},
		&validator.TransitionValidator{},
	)

	r := repl.New(cfg, p, machine, builder, chain)

	// Шаг 7: SIGTERM → graceful shutdown (SIGINT обрабатывается внутри REPL).
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()

	return r.Run(ctx)
}

// runStatus загружает состояние задачи из JSON-файла и выводит
// текущую фазу и план выполнения. Используется подкомандой "status <file>".
func runStatus(args *cmd.Args) {
	if args.CommandArg == "" {
		fmt.Fprintln(os.Stderr, "usage: agent status <state-file>")
		os.Exit(1)
	}
	machine, err := state.LoadFromDisk(args.CommandArg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	st := machine.State()
	repl.RenderPhase(st.Phase)
	fmt.Println()
	repl.RenderPlan(st.Plan)
}

// runList выводит список JSON-файлов состояний задач из state_dir.
// Позволяет пользователю увидеть все сохранённые задачи для --resume.
func runList(args *cmd.Args) {
	cfg, err := config.Load(args.ConfigPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	entries, err := os.ReadDir(cfg.StateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			fmt.Println(e.Name())
		}
	}
}

// createProvider создаёт LLM-провайдер по имени из конфигурации.
// Поддерживаемые провайдеры:
//   - "anthropic" — Anthropic Messages API (Claude)
//   - "openai"    — OpenAI-совместимый API (GPT, или любой совместимый сервер)
//   - "local"     — локальные серверы: Ollama (NDJSON) или LMStudio (OpenAI-формат)
//
// Для local провайдера формат определяется полем config.Format,
// а если оно пустое — эвристикой: порт 1234 → LMStudio (openai), иначе → Ollama.
func createProvider(cfg *config.Config) (provider.LLMProvider, error) {
	switch strings.ToLower(cfg.Provider) {
	case "anthropic":
		return provider.NewAnthropic(cfg.APIKey), nil
	case "openai":
		return provider.NewOpenAI(cfg.APIKey, cfg.BaseURL), nil
	case "local":
		format := cfg.Format
		if format == "" {
			// Эвристика: LMStudio обычно слушает на порту 1234 и использует OpenAI-формат.
			// Ollama — порт 11434, собственный NDJSON-формат.
			format = "ollama"
			if cfg.BaseURL != "" && strings.Contains(cfg.BaseURL, "1234") {
				format = "openai"
			}
		}
		return provider.NewLocal(cfg.BaseURL, format), nil
	default:
		return nil, fmt.Errorf("unknown provider: %s", cfg.Provider)
	}
}
