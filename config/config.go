package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config holds the full agent configuration loaded from a JSON file.
type Config struct {
	Provider   string         `json:"provider"`
	Model      string         `json:"model"`
	BaseURL    string         `json:"base_url"`
	APIKey     string         `json:"api_key"`
	StateDir   string         `json:"state_dir"`
	MaxRetries int            `json:"max_retries"`
	Format     string         `json:"format"`
	Profile    Profile        `json:"profile"`
	Invariants []InvariantDef `json:"invariants"`
}

// InvariantDef describes a single invariant rule from the config file.
type InvariantDef struct {
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Pattern     string `json:"pattern"`
}

// Load reads and parses a JSON config file, applies defaults and env fallbacks,
// and validates required fields.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("config: file %q not found; create it from .agent.json.example or specify path with --config", path)
		}
		return nil, fmt.Errorf("config: read: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse: %w", err)
	}

	applyDefaults(&cfg)
	loadEnvFile(filepath.Dir(path))
	rawAPIKey := cfg.APIKey
	resolveAPIKey(&cfg)
	applyEnvOverrides(&cfg)
	warnDirectKey(rawAPIKey, &cfg)

	if err := validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// applyDefaults устанавливает значения по умолчанию для пустых полей:
//   - StateDir → ".agent-state" (директория для JSON-файлов состояния)
//   - MaxRetries → 3 (количество попыток при ошибке LLM)
//   - Model → "claude-sonnet-4-20250514" (модель по умолчанию)
func applyDefaults(cfg *Config) {
	if cfg.StateDir == "" {
		cfg.StateDir = ".agent-state"
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	if cfg.Model == "" {
		cfg.Model = "claude-sonnet-4-20250514"
	}
}

// resolveAPIKey разрешает синтаксис "env:VAR_NAME" в поле api_key.
// Если api_key начинается с "env:", берём значение из переменной окружения.
// Пример: "env:MY_SECRET_KEY" → os.Getenv("MY_SECRET_KEY").
// Это позволяет не хранить ключ в конфиг-файле напрямую.
func resolveAPIKey(cfg *Config) {
	if strings.HasPrefix(cfg.APIKey, "env:") {
		varName := strings.TrimPrefix(cfg.APIKey, "env:")
		cfg.APIKey = os.Getenv(varName)
	}
}

// applyEnvOverrides перезаписывает api_key значением из переменной окружения,
// специфичной для провайдера (ANTHROPIC_API_KEY или OPENAI_API_KEY).
// Env-переменная имеет приоритет над значением из конфига.
func applyEnvOverrides(cfg *Config) {
	var envKey string
	switch cfg.Provider {
	case "anthropic":
		envKey = os.Getenv("ANTHROPIC_API_KEY")
	case "openai":
		envKey = os.Getenv("OPENAI_API_KEY")
	}
	if envKey != "" {
		cfg.APIKey = envKey
	}
}

// envVarName возвращает имя переменной окружения для API-ключа провайдера.
func envVarName(provider string) string {
	switch provider {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	default:
		return "API_KEY"
	}
}

// warnDirectKey предупреждает, если API-ключ записан в конфиг напрямую (не через env:).
// Это плохая практика — ключ может попасть в git.
func warnDirectKey(raw string, cfg *Config) {
	if raw != "" && !strings.HasPrefix(raw, "env:") && len(raw) > 8 {
		fmt.Fprintf(os.Stderr, "warning: api_key is set directly in config file; "+
			"use env:%s or environment variable instead\n", envVarName(cfg.Provider))
	}
}

// loadEnvFile читает .env файл из указанной директории и устанавливает
// переменные окружения. Уже установленные переменные не перезаписываются.
// Файл необязателен — ошибки чтения игнорируются.
func loadEnvFile(dir string) {
	f, err := os.Open(filepath.Join(dir, ".env"))
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}

// validate проверяет обязательные поля конфигурации.
// Provider обязателен всегда; api_key обязателен для облачных провайдеров (anthropic, openai).
func validate(cfg *Config) error {
	if cfg.Provider == "" {
		return fmt.Errorf("config: validate: provider is required")
	}

	switch cfg.Provider {
	case "anthropic", "openai":
		if cfg.APIKey == "" {
			return fmt.Errorf("config: validate: api_key is required for provider %q", cfg.Provider)
		}
	}

	return nil
}
