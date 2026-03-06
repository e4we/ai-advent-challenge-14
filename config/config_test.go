package config

import (
	"os"
	"path/filepath"
	"testing"
)

func assertEqual(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad_ValidJSON(t *testing.T) {
	t.Parallel()
	p := writeTemp(t, `{
		"provider": "anthropic",
		"model": "claude-opus-4-20250514",
		"api_key": "sk-test",
		"base_url": "https://api.example.com",
		"state_dir": "/tmp/state",
		"max_retries": 5,
		"profile": {"language": "go", "style": "concise", "constraints": ["no deps"]},
		"invariants": [{"description": "no panic", "severity": "error", "pattern": "panic\\("}]
	}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.Provider, "anthropic")
	assertEqual(t, cfg.Model, "claude-opus-4-20250514")
	assertEqual(t, cfg.APIKey, "sk-test")
	assertEqual(t, cfg.BaseURL, "https://api.example.com")
	assertEqual(t, cfg.StateDir, "/tmp/state")
	assertEqual(t, cfg.MaxRetries, 5)
	assertEqual(t, cfg.Profile.Language, "go")
	assertEqual(t, cfg.Profile.Style, "concise")
	assertEqual(t, len(cfg.Profile.Constraints), 1)
	assertEqual(t, len(cfg.Invariants), 1)
	assertEqual(t, cfg.Invariants[0].Pattern, "panic\\(")
}

func TestLoad_Defaults(t *testing.T) {
	t.Parallel()
	p := writeTemp(t, `{"provider":"anthropic","api_key":"k"}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.StateDir, ".agent-state")
	assertEqual(t, cfg.MaxRetries, 3)
	assertEqual(t, cfg.Model, "claude-sonnet-4-20250514")
}

func TestLoad_EnvOverride(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env-key-123")
	p := writeTemp(t, `{"provider":"anthropic"}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.APIKey, "env-key-123")
}

func TestLoad_EnvOverridesFileValue(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env-wins")
	p := writeTemp(t, `{"provider":"anthropic","api_key":"file-key"}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.APIKey, "env-wins")
}

func TestLoad_EnvRef(t *testing.T) {
	t.Setenv("MY_CUSTOM_KEY", "custom-secret")
	p := writeTemp(t, `{"provider":"anthropic","api_key":"env:MY_CUSTOM_KEY"}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.APIKey, "custom-secret")
}

func TestLoad_EnvRefNonexistent(t *testing.T) {
	p := writeTemp(t, `{"provider":"anthropic","api_key":"env:NONEXISTENT_VAR"}`)

	_, err := Load(p)
	if err == nil {
		t.Fatal("expected error for unresolvable env: reference")
	}
}

func TestLoad_EnvOverrideBeatsEnvRef(t *testing.T) {
	t.Setenv("MY_VAR", "from-ref")
	t.Setenv("ANTHROPIC_API_KEY", "from-override")
	p := writeTemp(t, `{"provider":"anthropic","api_key":"env:MY_VAR"}`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, cfg.APIKey, "from-override")
}
