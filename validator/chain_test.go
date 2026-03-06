package validator

import (
	"testing"

	"github.com/agent-cli/invariant"
	"github.com/agent-cli/provider"
)

func assertEqual(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFormatValidator_ValidJSON(t *testing.T) {
	t.Parallel()
	fv := &FormatValidator{}
	resp := &provider.LLMResponse{Content: `{"action":"code","content":"x"}`}
	r := fv.Validate(resp, nil)
	assertEqual(t, r.Valid, true)
	assertEqual(t, len(r.Errors), 0)
}

func TestFormatValidator_InvalidJSON(t *testing.T) {
	t.Parallel()
	fv := &FormatValidator{}
	resp := &provider.LLMResponse{Content: "not json"}
	r := fv.Validate(resp, nil)
	assertEqual(t, r.Valid, false)
	if len(r.Errors) == 0 {
		t.Error("expected errors for invalid JSON")
	}
}

func TestFormatValidator_InvalidAction(t *testing.T) {
	t.Parallel()
	fv := &FormatValidator{}
	resp := &provider.LLMResponse{Content: `{"action":"hack","content":"x"}`}
	r := fv.Validate(resp, nil)
	assertEqual(t, r.Valid, false)
}

func TestInvariantValidator_Pass(t *testing.T) {
	t.Parallel()
	rule := invariant.Rule{Description: "no panic", Severity: "error", Pattern: `panic\(`}
	if err := rule.Compile(); err != nil {
		t.Fatal(err)
	}

	iv := &InvariantValidator{Rules: []invariant.Rule{rule}}
	resp := &provider.LLMResponse{Content: `{"action":"code","content":"fmt.Println()"}`}
	r := iv.Validate(resp, nil)
	assertEqual(t, r.Valid, true)
}

func TestInvariantValidator_Fail(t *testing.T) {
	t.Parallel()
	rule := invariant.Rule{Description: "no panic", Severity: "error", Pattern: `panic\(`}
	if err := rule.Compile(); err != nil {
		t.Fatal(err)
	}

	iv := &InvariantValidator{Rules: []invariant.Rule{rule}}
	resp := &provider.LLMResponse{Content: `{"action":"code","content":"panic(\"fail\")"}`}
	r := iv.Validate(resp, nil)
	assertEqual(t, r.Valid, false)
	if len(r.Errors) == 0 {
		t.Error("expected invariant errors")
	}
}

func TestChain_AllPass(t *testing.T) {
	t.Parallel()
	chain := NewChain(&FormatValidator{}, &InvariantValidator{})
	resp := &provider.LLMResponse{Content: `{"action":"explain","content":"hi"}`}
	r := chain.Validate(resp, nil)
	assertEqual(t, r.Valid, true)
	assertEqual(t, len(r.Errors), 0)
}

func TestChain_OneFails(t *testing.T) {
	t.Parallel()
	rule := invariant.Rule{Description: "no eval", Severity: "error", Pattern: `eval\(`}
	if err := rule.Compile(); err != nil {
		t.Fatal(err)
	}

	chain := NewChain(&FormatValidator{}, &InvariantValidator{Rules: []invariant.Rule{rule}})
	resp := &provider.LLMResponse{Content: `{"action":"code","content":"eval(x)"}`}
	r := chain.Validate(resp, nil)
	assertEqual(t, r.Valid, false)
	if len(r.Errors) == 0 {
		t.Error("expected errors from chain")
	}
}
