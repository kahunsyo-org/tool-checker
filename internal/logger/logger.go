package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/pathutil"
)

// StepEntry represents one evaluation step in a (possibly nested) rule chain.
type StepEntry struct {
	Decision   string `json:"decision"`
	Reason     string `json:"reason,omitempty"`
	RuleName   string `json:"rule_name,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Retries    int    `json:"retries,omitempty"`
	Command    string `json:"command,omitempty"`
	AIModel    string `json:"ai_model,omitempty"`
}

// Entry represents a single log entry.
type Entry struct {
	Timestamp string      `json:"timestamp"`
	SessionID string      `json:"session_id,omitempty"`
	ToolName  string      `json:"tool_name"`
	ToolInput any         `json:"tool_input"`
	Decision  string      `json:"decision"`
	Decisions []StepEntry `json:"decisions"`
}

// Logger writes JSONL log entries to a single file.
type Logger struct {
	path string
}

// New creates a new logger from config. Returns nil if logging is disabled.
func New(cfg *config.LogConfig) (*Logger, error) {
	if cfg == nil || !cfg.Enabled {
		return nil, nil
	}

	p, err := pathutil.ExpandHome(cfg.Path)
	if err != nil {
		return nil, err
	}

	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("creating log dir: %w", err)
	}

	return &Logger{path: p}, nil
}

// Log writes an entry to the log file.
func (l *Logger) Log(entry *Entry) error {
	if l == nil {
		return nil
	}

	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	now := time.Now().In(jst)
	entry.Timestamp = now.Format(time.RFC3339)

	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshaling log entry: %w", err)
	}

	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("writing log entry: %w", err)
	}

	return nil
}
