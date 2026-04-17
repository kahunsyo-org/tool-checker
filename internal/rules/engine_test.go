package rules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/hook"
)

func loadTestConfig(t *testing.T, yaml string) *config.ValidatedConfig {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	return cfg
}

func TestEngine_Evaluate(t *testing.T) {
	cfg := loadTestConfig(t, `
default_action: ask
rules:
  - name: "allow safe reads"
    match:
      tool_name: "^(Read|Glob|Grep)$"
    action: allow
  - name: "block destructive bash"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "rm\\s+-rf|drop\\s+table"
    action: deny
    reason: "Destructive command blocked"
  - name: "allow bash"
    match:
      tool_name: "^Bash$"
    action: ask
  - name: "mcp tools"
    match:
      tool_name: "^mcp__.*"
    action: ask
`)

	engine := NewEngine(cfg)

	tests := []struct {
		name       string
		input      *hook.Input
		wantAction config.Action
		wantNil    bool
	}{
		{
			name:       "Read matches allow",
			input:      &hook.Input{ToolName: "Read", ToolInput: map[string]any{"file_path": "/tmp/test"}},
			wantAction: config.ActionAllow,
		},
		{
			name:       "Glob matches allow",
			input:      &hook.Input{ToolName: "Glob", ToolInput: map[string]any{"pattern": "*.go"}},
			wantAction: config.ActionAllow,
		},
		{
			name:       "Bash rm -rf matches deny",
			input:      &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "echo rm -rf /nonexistent"}},
			wantAction: config.ActionDeny,
		},
		{
			name:       "Bash drop table matches deny",
			input:      &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "echo 'drop table users'"}},
			wantAction: config.ActionDeny,
		},
		{
			name:       "Bash ls matches ask",
			input:      &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "ls -la"}},
			wantAction: config.ActionAsk,
		},
		{
			name:       "MCP tool matches",
			input:      &hook.Input{ToolName: "mcp__slack__send", ToolInput: map[string]any{}},
			wantAction: config.ActionAsk,
		},
		{
			name:    "Unknown tool no match",
			input:   &hook.Input{ToolName: "UnknownTool", ToolInput: map[string]any{}},
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := engine.FindRule(tt.input)
			if tt.wantNil {
				if result != nil {
					t.Errorf("Evaluate() = %v, want nil", result)
				}
				return
			}
			if result == nil {
				t.Fatal("Evaluate() = nil, want match")
			}
			if result.Rule.Action != tt.wantAction {
				t.Errorf("action = %v, want %v", result.Rule.Action, tt.wantAction)
			}
		})
	}
}

func TestEngine_InvalidRegex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	yaml := `
rules:
  - name: "bad regex"
    match:
      tool_name: "[invalid"
    action: allow
`
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("Load() should fail with invalid regex")
	}
}

func TestFindNestedRule(t *testing.T) {
	cfg := loadTestConfig(t, `
default_action: ask
rules:
  - name: "allow go"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^go\\s"
    action: allow
    rules:
      - name: "deny go install"
        match:
          tool_input:
            command: "^go\\s+install\\s"
        action: deny
        reason: "go install is not allowed"
      - name: "ask go run"
        match:
          tool_input:
            command: "^go\\s+run\\s"
          action: "^allow$"
        action: ask
`)

	engine := NewEngine(cfg)
	parentRule := &cfg.Rules[0]

	t.Run("nested match overrides parent", func(t *testing.T) {
		input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "go install foo"}}
		result := engine.FindNestedRule(parentRule.Rules, input, "allow")
		if result == nil {
			t.Fatal("expected nested match")
		}
		if result.Rule.Action != config.ActionDeny {
			t.Errorf("action = %v, want deny", result.Rule.Action)
		}
	})

	t.Run("no nested match keeps parent", func(t *testing.T) {
		input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "go test ./..."}}
		result := engine.FindNestedRule(parentRule.Rules, input, "allow")
		if result != nil {
			t.Errorf("expected nil, got %v", result.Rule.Name)
		}
	})

	t.Run("match.action filters by decision", func(t *testing.T) {
		input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "go run main.go"}}
		// Parent decision is "allow" → matches "^allow$"
		result := engine.FindNestedRule(parentRule.Rules, input, "allow")
		if result == nil {
			t.Fatal("expected nested match")
		}
		if result.Rule.Action != config.ActionAsk {
			t.Errorf("action = %v, want ask", result.Rule.Action)
		}

		// Parent decision is "deny" → does not match "^allow$"
		result = engine.FindNestedRule(parentRule.Rules, input, "deny")
		if result != nil {
			t.Errorf("expected nil when parent decision doesn't match, got %v", result.Rule.Name)
		}
	})

	t.Run("tool_name omitted matches any tool", func(t *testing.T) {
		// Nested rule has no tool_name → should match any ToolName
		input := &hook.Input{ToolName: "AnyTool", ToolInput: map[string]any{"command": "go install bar"}}
		result := engine.FindNestedRule(parentRule.Rules, input, "allow")
		if result == nil {
			t.Fatal("expected nested match with omitted tool_name")
		}
	})

	t.Run("first match wins in nested rules", func(t *testing.T) {
		// "go install foo" matches "deny go install" first, even though "go run" rules exist
		input := &hook.Input{ToolName: "Bash", ToolInput: map[string]any{"command": "go install foo"}}
		result := engine.FindNestedRule(parentRule.Rules, input, "allow")
		if result == nil {
			t.Fatal("expected match")
		}
		if result.Rule.Name != "deny go install" {
			t.Errorf("name = %q, want 'deny go install'", result.Rule.Name)
		}
	})
}

func TestEngine_FirstMatchWins(t *testing.T) {
	cfg := loadTestConfig(t, `
default_action: ask
rules:
  - name: "first"
    match:
      tool_name: "^Bash$"
    action: allow
  - name: "second"
    match:
      tool_name: "^Bash$"
    action: deny
`)

	engine := NewEngine(cfg)

	result := engine.FindRule(&hook.Input{ToolName: "Bash", ToolInput: map[string]any{}})
	if result == nil || result.Rule.Action != config.ActionAllow {
		t.Error("first matching rule should win")
	}
}
