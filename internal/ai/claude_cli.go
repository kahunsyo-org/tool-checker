package ai

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"

	"github.com/kahunsyo-org/tool-checker/internal/config"
)

// sandboxSettings is an inline JSON settings for claude CLI sandbox mode.
//   - security: prevent unintended file edits, command execution, web access
//   - performance: skip MCP/plugin initialization
//   - stability: prevent recursive hook invocation
//
// See docs/CLAUDE_CLI_SANDBOX.md for details.
const sandboxSettings =`{"hooks":{"PreToolUse":[{"matcher":"","hooks":[{"type":"command","command":"echo Tool use is not permitted >&2; exit 2"}]}]}}`

// ClaudeCLIProvider uses the `claude` CLI for AI judgment (no API key required).
type ClaudeCLIProvider struct {
	model string
}

// NewClaudeCLIProvider creates a new Claude CLI provider.
func NewClaudeCLIProvider(_ config.AIProvider) (*ClaudeCLIProvider, error) {
	return &ClaudeCLIProvider{}, nil
}

// call pipes a prompt to `claude -p` and returns the raw response text.
func (p *ClaudeCLIProvider) call(ctx context.Context, fullPrompt string, model string, maxTokens int) (string, error) {
	// Sandbox flags:
	//   - security: no file edits, command execution, web access
	//   - performance: no MCP/plugin init
	//   - stability: no recursive hooks
	// See docs/CLAUDE_CLI_SANDBOX.md
	args := []string{
		"-p",
		"--tools", "",
		"--setting-sources", "",
		"--settings", sandboxSettings,
		"--permission-mode", "dontAsk",
		"--disable-slash-commands",
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if maxTokens > 0 {
		args = append(args, "--max-tokens", fmt.Sprintf("%d", maxTokens))
	}

	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Stdin = bytes.NewBufferString(fullPrompt)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("claude CLI: %w (stderr: %s)", err, stderr.String())
	}

	return stdout.String(), nil
}

// Judge pipes the prompt to `claude -p` for evaluation.
func (p *ClaudeCLIProvider) Judge(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (*JudgmentResult, error) {
	resp, err := p.call(ctx, BuildJudgmentPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return nil, err
	}
	return ParseJudgment(resp)
}

// GenerateReason pipes the prompt to `claude -p` to generate a denial reason.
func (p *ClaudeCLIProvider) GenerateReason(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (string, error) {
	resp, err := p.call(ctx, BuildReasonPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return "", err
	}
	return ParseReason(resp), nil
}
