# Agent-CLI

Zero-dependency Go CLI agent with task state machine for interacting with LLM providers.

## Architecture

```mermaid
graph TD
  Q[User Query] --> P[Profile]
  Q --> S[State Machine]
  Q --> I[Invariants]
  P --> B[Prompt Builder]
  S --> B
  I --> B
  B --> L[LLM]
  L --> V{Validate}
  V -->|Pass| R[Response + State Update]
  V -->|Fail| L
```

## Features

- **Multi-provider** -- Anthropic, OpenAI, local (Ollama / LMStudio) with streaming
- **Task State Machine** -- 6 phases (Idle, Planning, Execution, Validation, Done, Paused) with pause/resume
- **Validation Chain** -- format, invariant, and transition validators with retry on failure
- **Prompt Builder** -- layered system prompt assembly (base, profile, invariants, state)
- **Zero Dependencies** -- built entirely on Go standard library

## Installation

```bash
# From source
go install github.com/agent-cli@latest

# Or clone and build
git clone <repo-url>
cd agent-cli
make build
```

## Configuration

Copy `.agent.json.example` to `.agent.json` and edit:

```bash
cp .agent.json.example .agent.json
```

```json
{
  "provider": "anthropic",
  "model": "claude-sonnet-4-20250514",
  "api_key": "env:ANTHROPIC_API_KEY",
  "state_dir": ".agent-state",
  "max_retries": 3,
  "profile": {
    "language": "Go",
    "style": "concise, idiomatic",
    "constraints": ["no external dependencies", "error wrapping with context"]
  },
  "invariants": [
    {
      "description": "No fmt.Println in library code",
      "severity": "error",
      "pattern": "fmt\\.Println"
    }
  ]
}
```

### API Key Priority

Keys are resolved in this order (highest priority first):

1. **Environment variable** — `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` (by provider)
2. **`env:VAR_NAME` syntax** — reference any env variable: `"api_key": "env:MY_KEY"`
3. **Direct value** — plain text in config (not recommended, triggers a warning)

`.agent.json` is in `.gitignore` — never commit secrets.

CLI flags (`--provider`, `--model`, `--base-url`) override config values.

## Usage

```bash
agent                                            # REPL with default config
agent -p anthropic -m claude-sonnet-4-20250514   # override provider/model
agent -p local --base-url http://localhost:11434  # Ollama
agent -r .agent-state/task-abc.json              # resume a task
agent status .agent-state/task-abc.json          # show task status
agent list                                       # list saved tasks
agent version                                    # print version
```

## Commands

| Command   | Description                        |
|-----------|------------------------------------|
| `/pause`  | Pause current task                 |
| `/resume` | Resume paused task                 |
| `/status` | Show current phase and step        |
| `/plan`   | Display the task plan              |
| `/model`  | Show or switch the active model    |
| `/reset`  | Reset task state to idle           |
| `/help`   | List available commands            |
| `/exit`   | Exit the REPL                      |

## State Machine

| From       | To                          |
|------------|-----------------------------|
| Idle       | Planning                    |
| Planning   | Execution, Paused           |
| Execution  | Validation, Paused          |
| Validation | Execution, Done, Paused     |
| Paused     | (previous phase via resume) |
| Done       | Idle                        |

## Adding a Provider

Implement the `LLMProvider` interface from the `provider` package:

```go
type LLMProvider interface {
    Complete(ctx context.Context, req LLMRequest) (LLMResponse, error)
    Stream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error)
    Name() string
    Models() []string
}
```

Register the new provider in `main.go:createProvider()`.

## Zero Dependencies

This project uses only the Go standard library (`net/http`, `encoding/json`, `text/template`, `crypto/rand`, etc.). There is no `go.sum` file. This is intentional -- it keeps the binary small, the build fast, and the supply chain minimal.
