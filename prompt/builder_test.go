package prompt

import (
	"strings"
	"testing"

	"github.com/agent-cli/config"
	"github.com/agent-cli/invariant"
	"github.com/agent-cli/provider"
	"github.com/agent-cli/state"
)

func assertEqual(t *testing.T, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBuild_ContainsAllLayers(t *testing.T) {
	t.Parallel()
	profile := &config.Profile{
		Language: "go",
		Style:    "concise",
	}
	rule := invariant.Rule{Description: "no eval", Severity: "error", Pattern: `eval\(`}
	if err := rule.Compile(); err != nil {
		t.Fatal(err)
	}

	b := NewBuilder(profile, []invariant.Rule{rule}, 20)

	ts := state.TaskState{Phase: state.Planning, Plan: []state.Step{{Description: "step1", Status: "active"}}}
	msgs := b.Build("do stuff", ts)

	// system + user = 2 messages (no history)
	assertEqual(t, len(msgs), 2)
	assertEqual(t, msgs[0].Role, "system")
	assertEqual(t, msgs[len(msgs)-1].Role, "user")
	assertEqual(t, msgs[len(msgs)-1].Content, "do stuff")

	sys := msgs[0].Content
	if !strings.Contains(sys, "task-execution agent") {
		t.Error("system prompt missing SystemBase")
	}
	if !strings.Contains(sys, "go") {
		t.Error("system prompt missing profile language")
	}
	if !strings.Contains(sys, "no eval") {
		t.Error("system prompt missing invariant description")
	}
	if !strings.Contains(sys, "planning") {
		t.Error("system prompt missing state phase")
	}
}

func TestBuild_HistoryTruncation(t *testing.T) {
	t.Parallel()
	b := NewBuilder(nil, nil, 20)

	for i := 0; i < 30; i++ {
		b.AppendToHistory(provider.Message{Role: "user", Content: "msg"})
	}

	msgs := b.Build("query", state.TaskState{Phase: state.Idle})
	// system(1) + truncated history(20) + user(1) = 22
	assertEqual(t, len(msgs), 22)
}

func TestBuild_AfterResume(t *testing.T) {
	t.Parallel()
	b := NewBuilder(nil, nil, 50)

	ts := state.TaskState{
		Phase:       state.Execution,
		CurrentStep: 2,
		Plan: []state.Step{
			{Description: "init", Status: "done"},
			{Description: "build", Status: "done"},
			{Description: "test", Status: "active"},
			{Description: "deploy", Status: "pending"},
			{Description: "verify", Status: "pending"},
		},
	}

	msgs := b.Build("continue", ts)
	sys := msgs[0].Content

	if !strings.Contains(sys, "execution") {
		t.Error("expected execution phase in system prompt")
	}
	if !strings.Contains(sys, "3/5") {
		t.Error("expected step 3/5 in system prompt")
	}
}
