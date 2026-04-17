package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr bool
		check   func(t *testing.T, cfg *ValidatedConfig)
	}{
		{
			name: "valid basic config",
			yaml: `
default_action: ask
rules:
  - name: "allow reads"
    match:
      tool_name: "^(Read|Glob|Grep)$"
    action: allow
  - name: "block rm"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "rm\\s+-rf"
    action: deny
    reason: "destructive"
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.DefaultAction != ActionAsk {
					t.Errorf("default_action = %v, want ask", cfg.DefaultAction)
				}
				if len(cfg.Rules) != 2 {
					t.Fatalf("len(rules) = %d, want 2", len(cfg.Rules))
				}
				if cfg.Rules[1].Reason != "destructive" {
					t.Errorf("rule[1].reason = %q, want destructive", cfg.Rules[1].Reason)
				}
				if cfg.Rules[0].Action != ActionAllow {
					t.Errorf("rule[0].action = %v, want allow", cfg.Rules[0].Action)
				}
				if cfg.Rules[1].Action != ActionDeny {
					t.Errorf("rule[1].action = %v, want deny", cfg.Rules[1].Action)
				}
			},
		},
		{
			name: "default action defaults to ask",
			yaml: `
rules:
  - name: "test"
    match:
      tool_name: ".*"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.DefaultAction != ActionAsk {
					t.Errorf("default_action = %v, want ask", cfg.DefaultAction)
				}
			},
		},
		{
			name: "invalid action",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: invalid
`,
			wantErr: true,
		},
		{
			name: "missing tool_name",
			yaml: `
rules:
  - name: "bad"
    match: {}
    action: allow
`,
			wantErr: true,
		},
		{
			name: "command action without command",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: command
`,
			wantErr: true,
		},
		{
			name: "ai action without ai config",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: ai
`,
			wantErr: true,
		},
		{
			name: "invalid regex in tool_name",
			yaml: `
rules:
  - name: "bad regex"
    match:
      tool_name: "[invalid"
    action: allow
`,
			wantErr: true,
		},
		{
			name: "invalid regex in tool_input",
			yaml: `
rules:
  - name: "bad input regex"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "[invalid"
    action: deny
`,
			wantErr: true,
		},
		{
			name: "valid ai config",
			yaml: `
default_action: ask
rules:
  - name: "ai check"
    match:
      tool_name: "^mcp__.*"
    action: ai
    ai:
      prompt: "Is this safe?"
ai:
  default_provider: anthropic
  providers:
    anthropic:
      type: anthropic
      api_key_env: ANTHROPIC_API_KEY
      model: "claude-haiku-4-5-20251001"
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.AI == nil {
					t.Fatal("ai config is nil")
				}
				if cfg.AI.DefaultProvider != "anthropic" {
					t.Errorf("default_provider = %q", cfg.AI.DefaultProvider)
				}
				p, ok := cfg.AI.Providers["anthropic"]
				if !ok {
					t.Fatal("anthropic provider not found")
				}
				if p.Type != "anthropic" {
					t.Errorf("provider type = %q", p.Type)
				}
				if cfg.Rules[0].Action != ActionAI {
					t.Errorf("rule action = %v, want ai", cfg.Rules[0].Action)
				}
			},
		},
		{
			name: "invalid default_provider reference",
			yaml: `
rules:
  - name: "test"
    match:
      tool_name: ".*"
    action: allow
ai:
  default_provider: nonexistent
  providers:
    anthropic:
      type: anthropic
      api_key_env: ANTHROPIC_API_KEY
      model: "claude-haiku-4-5-20251001"
`,
			wantErr: true,
		},
		{
			name: "valid log config",
			yaml: `
rules:
  - name: "test"
    match:
      tool_name: ".*"
    action: allow
log:
  enabled: true
  path: "~/.tool-checker/logs/"
  format: jsonl
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Log == nil {
					t.Fatal("log config is nil")
				}
				if !cfg.Log.Enabled {
					t.Error("log.enabled = false")
				}
			},
		},
		{
			name: "default timeout fallback",
			yaml: `
rules:
  - name: "test"
    match:
      tool_name: ".*"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.DefaultTimeout != DefaultTimeoutSeconds {
					t.Errorf("default_timeout = %d, want %d", cfg.DefaultTimeout, DefaultTimeoutSeconds)
				}
				if cfg.Rules[0].Timeout != DefaultTimeoutSeconds {
					t.Errorf("rule timeout = %d, want %d", cfg.Rules[0].Timeout, DefaultTimeoutSeconds)
				}
			},
		},
		{
			name: "custom default timeout",
			yaml: `
default_timeout: 30
rules:
  - name: "test"
    match:
      tool_name: ".*"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.DefaultTimeout != 30 {
					t.Errorf("default_timeout = %d, want 30", cfg.DefaultTimeout)
				}
				if cfg.Rules[0].Timeout != 30 {
					t.Errorf("rule timeout = %d, want 30", cfg.Rules[0].Timeout)
				}
			},
		},
		{
			name: "rule timeout overrides default",
			yaml: `
default_timeout: 30
rules:
  - name: "fast"
    match:
      tool_name: ".*"
    action: command
    command: "echo ok"
    timeout: 5
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Timeout != 5 {
					t.Errorf("rule timeout = %d, want 5", cfg.Rules[0].Timeout)
				}
			},
		},
		{
			name: "max_tokens default fallback",
			yaml: `
rules:
  - name: "ai rule"
    match:
      tool_name: ".*"
    action: ai
    ai:
      prompt: "test"
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].AI.MaxTokens != DefaultMaxTokens {
					t.Errorf("max_tokens = %d, want %d", cfg.Rules[0].AI.MaxTokens, DefaultMaxTokens)
				}
			},
		},
		{
			name: "global ai max_tokens",
			yaml: `
rules:
  - name: "ai rule"
    match:
      tool_name: ".*"
    action: ai
    ai:
      prompt: "test"
ai:
  max_tokens: 512
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].AI.MaxTokens != 512 {
					t.Errorf("max_tokens = %d, want 512", cfg.Rules[0].AI.MaxTokens)
				}
			},
		},
		{
			name: "rule max_tokens overrides global",
			yaml: `
rules:
  - name: "ai rule"
    match:
      tool_name: ".*"
    action: ai
    ai:
      prompt: "test"
      max_tokens: 1024
ai:
  max_tokens: 512
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].AI.MaxTokens != 1024 {
					t.Errorf("max_tokens = %d, want 1024", cfg.Rules[0].AI.MaxTokens)
				}
			},
		},
		{
			name: "retries default is 0",
			yaml: `
rules:
  - name: "cmd"
    match:
      tool_name: ".*"
    action: command
    command: "echo ok"
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Retries != 0 {
					t.Errorf("retries = %d, want 0", cfg.Rules[0].Retries)
				}
			},
		},
		{
			name: "global ai retries applied to rule",
			yaml: `
rules:
  - name: "ai rule"
    match:
      tool_name: ".*"
    action: ai
    ai:
      prompt: "test"
ai:
  retries: 3
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].AI.Retries != 3 {
					t.Errorf("ai retries = %d, want 3", cfg.Rules[0].AI.Retries)
				}
				if cfg.Rules[0].Retries != 3 {
					t.Errorf("rule retries = %d, want 3", cfg.Rules[0].Retries)
				}
			},
		},
		{
			name: "rule retries overrides global",
			yaml: `
rules:
  - name: "cmd"
    match:
      tool_name: ".*"
    action: command
    command: "echo ok"
    retries: 5
ai:
  retries: 2
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Retries != 5 {
					t.Errorf("retries = %d, want 5", cfg.Rules[0].Retries)
				}
			},
		},
		{
			name: "negative retries rejected",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: command
    command: "echo ok"
    retries: -1
`,
			wantErr: true,
		},
		{
			name: "negative ai retries rejected",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: ai
    ai:
      prompt: "test"
      retries: -1
`,
			wantErr: true,
		},
		{
			name: "reason_ai valid with deny",
			yaml: `
rules:
  - name: "deny find"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^find\\s"
    action: deny
    reason: "Use Glob tool"
    reason_ai:
      prompt: "explain why find is denied"
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				r := cfg.Rules[0]
				if r.ReasonAI == nil {
					t.Fatal("reason_ai is nil")
				}
				if r.ReasonAI.Prompt != "explain why find is denied" {
					t.Errorf("reason_ai.prompt = %q", r.ReasonAI.Prompt)
				}
				if r.ReasonAI.MaxTokens != DefaultMaxTokens {
					t.Errorf("reason_ai.max_tokens = %d, want %d", r.ReasonAI.MaxTokens, DefaultMaxTokens)
				}
			},
		},
		{
			name: "reason_ai rejected for allow action",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: allow
    reason_ai:
      prompt: "test"
`,
			wantErr: true,
		},
		{
			name: "reason_ai rejected for ask action",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: ask
    reason_ai:
      prompt: "test"
`,
			wantErr: true,
		},
		{
			name: "reason_ai missing prompt rejected",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: ".*"
    action: deny
    reason_ai:
      provider: lmstudio
`,
			wantErr: true,
		},
		{
			name: "reason_ai max_tokens from global ai config",
			yaml: `
rules:
  - name: "deny"
    match:
      tool_name: ".*"
    action: deny
    reason_ai:
      prompt: "test"
ai:
  max_tokens: 512
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].ReasonAI.MaxTokens != 512 {
					t.Errorf("reason_ai.max_tokens = %d, want 512", cfg.Rules[0].ReasonAI.MaxTokens)
				}
			},
		},
		{
			name: "reason_ai max_tokens override",
			yaml: `
rules:
  - name: "deny"
    match:
      tool_name: ".*"
    action: deny
    reason_ai:
      prompt: "test"
      max_tokens: 1024
ai:
  max_tokens: 512
  default_provider: x
  providers:
    x:
      type: anthropic
      api_key_env: X
      model: m
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].ReasonAI.MaxTokens != 1024 {
					t.Errorf("reason_ai.max_tokens = %d, want 1024", cfg.Rules[0].ReasonAI.MaxTokens)
				}
			},
		},
		{
			name: "nested rules valid",
			yaml: `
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
            command: "^go\\s+install"
        action: deny
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if len(cfg.Rules[0].Rules) != 1 {
					t.Fatalf("nested rules len = %d, want 1", len(cfg.Rules[0].Rules))
				}
				nr := cfg.Rules[0].Rules[0]
				if nr.Name != "deny go install" {
					t.Errorf("nested rule name = %q", nr.Name)
				}
				if nr.ToolName != nil {
					t.Error("nested rule tool_name should be nil when omitted")
				}
				if nr.Action != ActionDeny {
					t.Errorf("nested rule action = %v, want deny", nr.Action)
				}
			},
		},
		{
			name: "nested rules with match.action",
			yaml: `
rules:
  - name: "parent"
    match:
      tool_name: "^Bash$"
    action: allow
    rules:
      - name: "child"
        match:
          action: "^allow$"
        action: ask
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				nr := cfg.Rules[0].Rules[0]
				if nr.ActionMatch == nil {
					t.Fatal("nested rule ActionMatch should not be nil")
				}
				if !nr.ActionMatch.MatchString("allow") {
					t.Error("ActionMatch should match 'allow'")
				}
			},
		},
		{
			name: "nested rules multi-level (3 levels)",
			yaml: `
rules:
  - name: "level1"
    match:
      tool_name: "^Bash$"
    action: allow
    rules:
      - name: "level2"
        match:
          tool_input:
            command: "^go"
        action: deny
        rules:
          - name: "level3"
            match:
              action: "^deny$"
            action: ask
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if len(cfg.Rules[0].Rules) != 1 {
					t.Fatal("level2 missing")
				}
				if len(cfg.Rules[0].Rules[0].Rules) != 1 {
					t.Fatal("level3 missing")
				}
				if cfg.Rules[0].Rules[0].Rules[0].Name != "level3" {
					t.Error("level3 name mismatch")
				}
			},
		},
		{
			name: "nested rule invalid match.action regex",
			yaml: `
rules:
  - name: "parent"
    match:
      tool_name: "^Bash$"
    action: allow
    rules:
      - name: "child"
        match:
          action: "[invalid"
        action: deny
`,
			wantErr: true,
		},
		{
			name: "top-level rule missing tool_name still rejected",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_input:
        command: ".*"
    action: allow
`,
			wantErr: true,
		},
		{
			name: "top-level rule with match.action rejected",
			yaml: `
rules:
  - name: "bad"
    match:
      tool_name: "^Bash$"
      action: "^allow$"
    action: allow
`,
			wantErr: true,
		},
		{
			name: "regex is pre-compiled",
			yaml: `
rules:
  - name: "test"
    match:
      tool_name: "^Bash$"
      tool_input:
        command: "^ls"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				r := cfg.Rules[0]
				if r.ToolName == nil {
					t.Fatal("tool_name regex is nil")
				}
				if !r.ToolName.MatchString("Bash") {
					t.Error("tool_name regex should match Bash")
				}
				if len(r.InputFields) != 1 {
					t.Fatalf("input_fields len = %d, want 1", len(r.InputFields))
				}
				if !r.InputFields[0].Pattern.MatchString("ls -la") {
					t.Error("input pattern should match 'ls -la'")
				}
			},
		},
		{
			name: "omitted name is auto-generated from action and tool_name",
			yaml: `
rules:
  - match:
      tool_name: "^Read$"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Name != "allow:^Read$" {
					t.Errorf("auto-generated name = %q, want %q", cfg.Rules[0].Name, "allow:^Read$")
				}
			},
		},
		{
			name: "omitted name with tool_input includes first field",
			yaml: `
rules:
  - match:
      tool_name: "^Bash$"
      tool_input:
        command: "^rm"
    action: deny
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Name != "deny:^Bash$(command:^rm)" {
					t.Errorf("auto-generated name = %q, want %q", cfg.Rules[0].Name, "deny:^Bash$(command:^rm)")
				}
			},
		},
		{
			name: "explicit name is preserved when provided",
			yaml: `
rules:
  - name: "my custom name"
    match:
      tool_name: "^Read$"
    action: allow
`,
			check: func(t *testing.T, cfg *ValidatedConfig) {
				if cfg.Rules[0].Name != "my custom name" {
					t.Errorf("name = %q, want %q", cfg.Rules[0].Name, "my custom name")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0644); err != nil {
				t.Fatal(err)
			}

			cfg, err := Load(path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, cfg)
			}
		})
	}
}

func TestAction_String(t *testing.T) {
	tests := []struct {
		action Action
		want   string
	}{
		{ActionAllow, "allow"},
		{ActionDeny, "deny"},
		{ActionAsk, "ask"},
		{ActionCommand, "command"},
		{ActionAI, "ai"},
		{ActionPass, "pass"},
	}
	for _, tt := range tests {
		if got := tt.action.String(); got != tt.want {
			t.Errorf("Action(%d).String() = %q, want %q", tt.action, got, tt.want)
		}
	}
}
