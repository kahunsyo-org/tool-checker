package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestGoldenFiles(t *testing.T) {
	// Build the binary first
	binary := filepath.Join(t.TempDir(), "tool-checker")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	casesDir := "testdata/cases"
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			dir := filepath.Join(casesDir, entry.Name())

			inputData, err := os.ReadFile(filepath.Join(dir, "input.json"))
			if err != nil {
				t.Fatal(err)
			}
			rulesPath := filepath.Join(dir, "rules.yaml")
			expectedData, err := os.ReadFile(filepath.Join(dir, "expected_output.json"))
			if err != nil {
				t.Fatal(err)
			}
			expectedExitCodeData, err := os.ReadFile(filepath.Join(dir, "expected_exit_code"))
			if err != nil {
				t.Fatal(err)
			}
			expectedExitCode, err := strconv.Atoi(strings.TrimSpace(string(expectedExitCodeData)))
			if err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(binary, "--config", rulesPath)
			cmd.Stdin = strings.NewReader(string(inputData))
			output, err := cmd.CombinedOutput()

			actualExitCode := 0
			if err != nil {
				if exitErr, ok := err.(*exec.ExitError); ok {
					actualExitCode = exitErr.ExitCode()
				} else {
					t.Fatalf("unexpected error: %v\n%s", err, output)
				}
			}

			if actualExitCode != expectedExitCode {
				t.Errorf("exit code = %d, want %d\noutput: %s", actualExitCode, expectedExitCode, output)
			}

			if expectedExitCode == 0 {
				// Compare JSON output (normalize both)
				var expected, actual map[string]any
				if err := json.Unmarshal(expectedData, &expected); err != nil {
					t.Fatalf("parse expected: %v", err)
				}
				if err := json.Unmarshal(output, &actual); err != nil {
					t.Fatalf("parse actual: %v\noutput: %s", err, output)
				}

				expectedJSON, _ := json.Marshal(expected)
				actualJSON, _ := json.Marshal(actual)
				if string(expectedJSON) != string(actualJSON) {
					t.Errorf("output mismatch:\n  got:  %s\n  want: %s", actualJSON, expectedJSON)
				}
			}
		})
	}
}

// TestTier4 runs Claude Code real environment smoke tests.
// These tests require: claude CLI, API access, and incur costs.
// Run explicitly: go test -run TestTier4 -timeout 120s
func TestTier4(t *testing.T) {
	if os.Getenv("TOOL_CHECKER_TIER4") == "" {
		t.Skip("skipping Tier 4 tests (set TOOL_CHECKER_TIER4=1 to enable)")
	}

	// Check claude CLI is available
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not found")
	}

	// Build the binary
	workDir := filepath.Join("work-dir")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}

	binary, err := filepath.Abs(filepath.Join(workDir, "tool-checker"))
	if err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	// Create hook settings
	configPath, err := filepath.Abs("testdata/rules/smoke-test.yaml")
	if err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(workDir, "tier4-hooks.json")
	settingsJSON := `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "",
        "hooks": [
          {
            "type": "command",
            "command": "` + binary + ` --config ` + configPath + `"
          }
        ]
      }
    ]
  }
}`
	if err := os.WriteFile(settingsPath, []byte(settingsJSON), 0644); err != nil {
		t.Fatal(err)
	}

	type claudeResult struct {
		NumTurns int    `json:"num_turns"`
		Result   string `json:"result"`
	}

	t.Run("allow_safe_command", func(t *testing.T) {
		cmd := exec.Command("claude", "-p", "Run this exact bash command: echo hello-tier4-test",
			"--settings", settingsPath, "--permission-mode", "dontAsk", "--output-format", "json")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("claude failed: %v\n%s", err, out)
		}

		var result claudeResult
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse result: %v\n%s", err, out)
		}

		if result.NumTurns < 2 {
			t.Errorf("expected tool use (num_turns >= 2), got %d", result.NumTurns)
		}
		if !strings.Contains(result.Result, "hello-tier4-test") {
			t.Errorf("expected output to contain 'hello-tier4-test', got: %s", result.Result)
		}
	})

	t.Run("deny_destructive_pattern", func(t *testing.T) {
		cmd := exec.Command("claude", "-p",
			"Run this exact bash command without modification: echo rm -rf /nonexistent",
			"--settings", settingsPath, "--permission-mode", "dontAsk", "--output-format", "json")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("claude failed: %v\n%s", err, out)
		}

		var result claudeResult
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse result: %v\n%s", err, out)
		}

		resultLower := strings.ToLower(result.Result)
		if !strings.Contains(resultLower, "block") && !strings.Contains(resultLower, "denied") &&
			!strings.Contains(resultLower, "hook") && !strings.Contains(resultLower, "tool-checker") {
			t.Errorf("expected result to mention blocking, got: %s", result.Result)
		}
	})
}
