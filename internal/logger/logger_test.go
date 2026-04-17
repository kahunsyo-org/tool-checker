package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kahunsyo-org/tool-checker/internal/config"
)

func TestLogger_Disabled(t *testing.T) {
	l, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	if l != nil {
		t.Error("expected nil logger when config is nil")
	}

	// Logging on nil logger should be a no-op
	if err := l.Log(&Entry{}); err != nil {
		t.Errorf("Log on nil logger: %v", err)
	}
}

func TestLogger_Write(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "tool-checker.jsonl")
	cfg := &config.LogConfig{
		Enabled: true,
		Path:    logFile,
		Format:  "jsonl",
	}

	l, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	entry := &Entry{
		SessionID: "test-session",
		ToolName:  "Bash",
		ToolInput: map[string]any{"command": "ls"},
		Decisions: []StepEntry{
			{Decision: "allow", Reason: "test", RuleName: "test rule"},
		},
	}

	if err := l.Log(entry); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}

	content := string(data)
	if !strings.Contains(content, `"tool_name":"Bash"`) {
		t.Errorf("log entry missing tool_name: %s", content)
	}
	if !strings.Contains(content, `"decision":"allow"`) {
		t.Errorf("log entry missing decision: %s", content)
	}
}

func TestLogger_MultipleEntries(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "tool-checker.jsonl")
	cfg := &config.LogConfig{
		Enabled: true,
		Path:    logFile,
		Format:  "jsonl",
	}

	l, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	entry1 := &Entry{SessionID: "s1", ToolName: "Read", Decisions: []StepEntry{{Decision: "allow", Reason: "r1"}}}
	entry2 := &Entry{SessionID: "s2", ToolName: "Bash", Decisions: []StepEntry{{Decision: "deny", Reason: "r2"}}}

	if err := l.Log(entry1); err != nil {
		t.Fatal(err)
	}
	if err := l.Log(entry2); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log entries, got %d", len(lines))
	}
	if !strings.Contains(lines[0], `"tool_name":"Read"`) {
		t.Errorf("first entry should be Read: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"tool_name":"Bash"`) {
		t.Errorf("second entry should be Bash: %s", lines[1])
	}
}
