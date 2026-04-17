package action

import (
	"context"
	"fmt"
	"testing"

	"github.com/kahunsyo-org/tool-checker/internal/ai"
	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/hook"
)

func TestExecute_SimpleActions(t *testing.T) {
	executor := NewExecutor(nil, nil)
	input := &hook.Input{ToolName: "Read", ToolInput: map[string]any{}}

	tests := []struct {
		action config.Action
		want   string
	}{
		{config.ActionAllow, "allow"},
		{config.ActionDeny, "deny"},
		{config.ActionAsk, "ask"},
		{config.ActionPass, "pass"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			rule := &config.ValidatedRule{Action: tt.action, Reason: "test"}
			result, err := executor.Execute(context.Background(), rule, input)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if result.Decision != tt.want {
				t.Errorf("decision = %q, want %q", result.Decision, tt.want)
			}
		})
	}
}

func TestExecute_Command(t *testing.T) {
	executor := NewExecutor(nil, nil)
	input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "echo hello"}}

	t.Run("command success", func(t *testing.T) {
		rule := &config.ValidatedRule{
			Action:  config.ActionCommand,
			Command: "echo ok",
			Timeout: 5,
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "allow" {
			t.Errorf("decision = %q, want allow", result.Decision)
		}
	})

	t.Run("command failure", func(t *testing.T) {
		rule := &config.ValidatedRule{
			Action:  config.ActionCommand,
			Command: "exit 1",
			Timeout: 5,
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "deny" {
			t.Errorf("decision = %q, want deny", result.Decision)
		}
	})

	t.Run("command timeout", func(t *testing.T) {
		rule := &config.ValidatedRule{
			Action:  config.ActionCommand,
			Command: "sleep 10",
			Timeout: 1,
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "deny" {
			t.Errorf("decision = %q, want deny", result.Decision)
		}
		if result.Reason != "Timeout tool check" {
			t.Errorf("reason = %q, want 'Timeout tool check'", result.Reason)
		}
	})
}

func TestExecute_CommandRetry(t *testing.T) {
	executor := NewExecutor(nil, nil)
	input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{}}

	t.Run("succeeds on retry", func(t *testing.T) {
		// Command fails first, succeeds on second attempt via a counter file
		dir := t.TempDir()
		rule := &config.ValidatedRule{
			Action:  config.ActionCommand,
			Command: fmt.Sprintf("test -f %s/flag || (touch %s/flag && exit 1)", dir, dir),
			Timeout: 5,
			Retries: 1,
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "allow" {
			t.Errorf("decision = %q, want allow", result.Decision)
		}
	})

	t.Run("exhausts retries", func(t *testing.T) {
		rule := &config.ValidatedRule{
			Action:  config.ActionCommand,
			Command: "exit 1",
			Timeout: 5,
			Retries: 2,
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "deny" {
			t.Errorf("decision = %q, want deny", result.Decision)
		}
	})
}

func TestExecute_AI_NoRegistry(t *testing.T) {
	executor := NewExecutor(nil, nil)
	input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{}}
	rule := &config.ValidatedRule{
		Action: config.ActionAI,
		AI:     &config.RuleAI{Prompt: "test"},
	}

	_, err := executor.Execute(context.Background(), rule, input)
	if err == nil {
		t.Fatal("expected error with nil registry")
	}
}

// mockProvider implements ai.Provider for testing.
type mockProvider struct {
	judgeResult    *ai.JudgmentResult
	judgeErr       error
	reasonResult   string
	reasonErr      error
}

func (m *mockProvider) Judge(_ context.Context, _ string, _ string, _ int, _ ai.ToolInfo) (*ai.JudgmentResult, error) {
	return m.judgeResult, m.judgeErr
}

func (m *mockProvider) GenerateReason(_ context.Context, _ string, _ string, _ int, _ ai.ToolInfo) (string, error) {
	return m.reasonResult, m.reasonErr
}

func TestExecute_Deny_ReasonAI(t *testing.T) {
	input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "find ."}}

	t.Run("ai reason success", func(t *testing.T) {
		mock := &mockProvider{reasonResult: "Use Glob tool instead of find for better performance"}
		registry := ai.NewTestRegistry(map[string]ai.Provider{"test": mock}, "test")
		executor := NewExecutor(registry, nil)

		rule := &config.ValidatedRule{
			Action:   config.ActionDeny,
			Reason:   "Use Glob tool",
			Timeout:  5,
			ReasonAI: &config.ReasonAI{Provider: "test", Prompt: "explain"},
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Decision != "deny" {
			t.Errorf("decision = %q, want deny", result.Decision)
		}
		if result.Reason != "Use Glob tool instead of find for better performance" {
			t.Errorf("reason = %q, want AI-generated reason", result.Reason)
		}
		if result.Duration == 0 {
			t.Error("duration should be set")
		}
	})

	t.Run("ai reason failure falls back to static reason", func(t *testing.T) {
		mock := &mockProvider{reasonErr: fmt.Errorf("connection refused")}
		registry := ai.NewTestRegistry(map[string]ai.Provider{"test": mock}, "test")
		executor := NewExecutor(registry, nil)

		rule := &config.ValidatedRule{
			Action:   config.ActionDeny,
			Reason:   "Use Glob tool",
			Timeout:  5,
			ReasonAI: &config.ReasonAI{Provider: "test", Prompt: "explain"},
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Reason != "Use Glob tool" {
			t.Errorf("reason = %q, want fallback 'Use Glob tool'", result.Reason)
		}
	})

	t.Run("no reason_ai uses static reason", func(t *testing.T) {
		executor := NewExecutor(nil, nil)
		rule := &config.ValidatedRule{
			Action: config.ActionDeny,
			Reason: "Use Glob tool",
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Reason != "Use Glob tool" {
			t.Errorf("reason = %q, want 'Use Glob tool'", result.Reason)
		}
	})

	t.Run("ai returns empty reason falls back", func(t *testing.T) {
		mock := &mockProvider{reasonResult: ""}
		registry := ai.NewTestRegistry(map[string]ai.Provider{"test": mock}, "test")
		executor := NewExecutor(registry, nil)

		rule := &config.ValidatedRule{
			Action:   config.ActionDeny,
			Reason:   "fallback",
			Timeout:  5,
			ReasonAI: &config.ReasonAI{Provider: "test", Prompt: "explain"},
		}
		result, err := executor.Execute(context.Background(), rule, input)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if result.Reason != "fallback" {
			t.Errorf("reason = %q, want 'fallback'", result.Reason)
		}
	})
}
