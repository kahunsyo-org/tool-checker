package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseJudgment(t *testing.T) {
	tests := []struct {
		name         string
		response     string
		wantDecision string
		wantErr      bool
	}{
		{
			name:         "JSON ALLOW",
			response:     `{"decision": "ALLOW", "reason": "This is a safe read operation."}`,
			wantDecision: "allow",
		},
		{
			name:         "JSON DENY",
			response:     `{"decision": "DENY", "reason": "This command could delete files."}`,
			wantDecision: "deny",
		},
		{
			name:         "JSON allow lowercase",
			response:     `{"decision": "allow", "reason": "Safe operation."}`,
			wantDecision: "allow",
		},
		{
			name:         "JSON deny lowercase",
			response:     `{"decision": "deny", "reason": "Dangerous."}`,
			wantDecision: "deny",
		},
		{
			name:     "empty response returns error",
			response: "",
			wantErr:  true,
		},
		{
			name:     "unclear response returns error",
			response: "I think this is fine",
			wantErr:  true,
		},
		{
			name:         "JSON with leading/trailing whitespace",
			response:     "  \n\n " + `{"decision": "ALLOW", "reason": "Safe command."}` + "  \n",
			wantDecision: "allow",
		},
		{
			name:     "JSON in markdown code block returns error",
			response: "```json\n{\"decision\": \"DENY\", \"reason\": \"Too risky.\"}\n```",
			wantErr:  true,
		},
		{
			name:     "JSON with surrounding text returns error",
			response: "Here is my judgment:\n{\"decision\": \"ALLOW\", \"reason\": \"Safe.\"}\nEnd.",
			wantErr:  true,
		},
		{
			name:     "invalid decision value returns error",
			response: `{"decision": "MAYBE", "reason": "Not sure."}`,
			wantErr:  true,
		},
		{
			name:     "no JSON in response returns error",
			response: "ALLOW\nThis is safe.",
			wantErr:  true,
		},
		{
			name:         "JSON with no reason",
			response:     `{"decision": "ALLOW"}`,
			wantDecision: "allow",
		},
		{
			name:     "malformed JSON returns error",
			response: `{"decision": "ALLOW", "reason":}`,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseJudgment(tt.response)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ParseJudgment() expected error, got result: %+v", result)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseJudgment() unexpected error: %v", err)
			}
			if result.Decision != tt.wantDecision {
				t.Errorf("ParseJudgment() decision = %q, want %q", result.Decision, tt.wantDecision)
			}
		})
	}
}

func TestSandboxSettingsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal([]byte(sandboxSettings), &v); err != nil {
		t.Fatalf("sandboxSettings is invalid JSON: %v", err)
	}
}

func TestBuildJudgmentPrompt(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "echo test-build-prompt"},
	}

	prompt := BuildJudgmentPrompt("Is this safe?", info)
	if !strings.Contains(prompt, "Bash") {
		t.Error("prompt should contain tool name")
	}
	if !strings.Contains(prompt, "Is this safe?") {
		t.Error("prompt should contain user prompt")
	}
}

func TestBuildJudgmentPromptWithCwd(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "rm -rf ."},
		Cwd:       "/home/user/project",
	}

	prompt := BuildJudgmentPrompt("Is this safe?", info)
	if !strings.Contains(prompt, "Cwd: /home/user/project") {
		t.Error("prompt should contain cwd")
	}
}

func TestBuildJudgmentPromptWithoutCwd(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "echo hello"},
	}

	prompt := BuildJudgmentPrompt("Is this safe?", info)
	if strings.Contains(prompt, "Cwd:") {
		t.Error("prompt should not contain cwd when empty")
	}
}

func TestBuildReasonPrompt(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "find . -name '*.go'"},
	}

	prompt := BuildReasonPrompt("explain why find is denied", info)
	if !strings.Contains(prompt, "Bash") {
		t.Error("prompt should contain tool name")
	}
	if !strings.Contains(prompt, "find") {
		t.Error("prompt should contain tool input")
	}
	if !strings.Contains(prompt, "explain why find is denied") {
		t.Error("prompt should contain user instruction")
	}
	if strings.Contains(prompt, "ALLOW or DENY") {
		t.Error("reason prompt should not ask for ALLOW/DENY judgment")
	}
}

func TestBuildReasonPromptWithCwd(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "rm -rf ."},
		Cwd:       "/home/user/project",
	}

	prompt := BuildReasonPrompt("explain why denied", info)
	if !strings.Contains(prompt, "Cwd: /home/user/project") {
		t.Error("prompt should contain cwd")
	}
}

func TestBuildReasonPromptWithoutCwd(t *testing.T) {
	info := ToolInfo{
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "echo hello"},
	}

	prompt := BuildReasonPrompt("explain why denied", info)
	if strings.Contains(prompt, "Cwd:") {
		t.Error("prompt should not contain cwd when empty")
	}
}
