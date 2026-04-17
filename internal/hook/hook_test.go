package hook

import (
	"strings"
	"testing"
)

func TestReadInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
		check   func(t *testing.T, in *Input)
	}{
		{
			name:    "empty input",
			input:   "",
			wantErr: true,
		},
		{
			name:    "invalid json",
			input:   "not json",
			wantErr: true,
		},
		{
			name:  "valid bash input",
			input: `{"session_id":"abc","tool_name":"Bash","tool_input":{"command":"ls -la"},"tool_use_id":"toolu_01"}`,
			check: func(t *testing.T, in *Input) {
				if in.ToolName != "Bash" {
					t.Errorf("tool_name = %q, want Bash", in.ToolName)
				}
				cmd, ok := in.ToolInput["command"].(string)
				if !ok || cmd != "ls -la" {
					t.Errorf("command = %v, want ls -la", in.ToolInput["command"])
				}
			},
		},
		{
			name:  "valid read input",
			input: `{"tool_name":"Read","tool_input":{"file_path":"/tmp/test.go","offset":10,"limit":50}}`,
			check: func(t *testing.T, in *Input) {
				if in.ToolName != "Read" {
					t.Errorf("tool_name = %q, want Read", in.ToolName)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in, err := ReadInput(strings.NewReader(tt.input))
			if (err != nil) != tt.wantErr {
				t.Fatalf("ReadInput() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, in)
			}
		})
	}
}

func TestNewOutput(t *testing.T) {
	tests := []struct {
		name     string
		decision string
		reason   string
		wantJSON string
	}{
		{
			name:     "allow",
			decision: "allow",
			reason:   "safe read operation",
			wantJSON: `"permissionDecision":"allow"`,
		},
		{
			name:     "deny",
			decision: "deny",
			reason:   "destructive command",
			wantJSON: `"permissionDecision":"deny"`,
		},
		{
			name:     "ask",
			decision: "ask",
			reason:   "needs human review",
			wantJSON: `"permissionDecision":"ask"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := NewOutput(tt.decision, tt.reason)
			data, err := out.Marshal()
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if !strings.Contains(string(data), tt.wantJSON) {
				t.Errorf("Marshal() = %s, want to contain %s", data, tt.wantJSON)
			}
		})
	}
}
