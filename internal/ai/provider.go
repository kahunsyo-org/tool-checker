package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kahunsyo-org/tool-checker/internal/config"
)

// jsonJudgment is the expected JSON response structure from AI.
type jsonJudgment struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// ToolInfo contains information about the tool being evaluated.
type ToolInfo struct {
	ToolName  string         `json:"tool_name"`
	ToolInput map[string]any `json:"tool_input"`
	Cwd       string         `json:"cwd,omitempty"`
}

// JudgmentResult contains the AI's decision.
type JudgmentResult struct {
	Decision string // "allow" or "deny"
	Reason   string
}

// Provider is the interface for AI judgment providers.
type Provider interface {
	Judge(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (*JudgmentResult, error)
	GenerateReason(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (string, error)
}

// Registry manages AI providers.
type Registry struct {
	providers       map[string]Provider
	defaultProvider string
}

// NewRegistry creates a new AI provider registry from config.
func NewRegistry(cfg *config.AIConfig) (*Registry, error) {
	if cfg == nil {
		return nil, nil
	}

	r := &Registry{
		providers:       make(map[string]Provider),
		defaultProvider: cfg.DefaultProvider,
	}

	for name, provCfg := range cfg.Providers {
		p, err := newProvider(provCfg)
		if err != nil {
			return nil, fmt.Errorf("provider %q: %w", name, err)
		}
		r.providers[name] = p
	}

	return r, nil
}

// Get returns a provider by name, or the default provider if name is empty.
func (r *Registry) Get(name string) (Provider, error) {
	if name == "" {
		name = r.defaultProvider
	}
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("provider %q not found", name)
	}
	return p, nil
}

// NewTestRegistry creates a Registry with pre-built providers for testing.
func NewTestRegistry(providers map[string]Provider, defaultProvider string) *Registry {
	return &Registry{providers: providers, defaultProvider: defaultProvider}
}

func newProvider(cfg config.AIProvider) (Provider, error) {
	switch cfg.Type {
	case "anthropic":
		return NewAnthropicProvider(cfg)
	case "openai":
		return NewOpenAIProvider(cfg)
	case "claude_cli":
		return NewClaudeCLIProvider(cfg)
	default:
		return nil, fmt.Errorf("unknown provider type: %q", cfg.Type)
	}
}

// BuildJudgmentPrompt constructs the full prompt for AI judgment.
func BuildJudgmentPrompt(userPrompt string, toolInfo ToolInfo) string {
	cwdLine := ""
	if toolInfo.Cwd != "" {
		cwdLine = fmt.Sprintf("\nCwd: %s", toolInfo.Cwd)
	}
	return fmt.Sprintf(`You are a security-aware tool usage validator for Claude Code.
Evaluate the following tool call and decide if it should be ALLOWED or DENIED.

Tool: %s
Input: %v%s

User's evaluation criteria: %s

You MUST respond with ONLY a JSON object in the following format (no other text including markdown block formatting):
{"decision": "ALLOW", "reason": "brief reason (< 30 words)"}
or
{"decision": "DENY", "reason": "brief suggestion for alternatives (< 30 words)"}`, toolInfo.ToolName, toolInfo.ToolInput, cwdLine, userPrompt)
}

// ErrJudgmentParse indicates the AI response could not be parsed as a valid judgment.
var ErrJudgmentParse = fmt.Errorf("failed to parse AI judgment response")

// ParseJudgment parses the AI response as JSON into a JudgmentResult.
// Returns ErrJudgmentParse if the response is not valid JSON or has an invalid decision.
func ParseJudgment(response string) (*JudgmentResult, error) {
	var j jsonJudgment
	if err := json.Unmarshal([]byte(response), &j); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrJudgmentParse, err)
	}

	switch strings.ToUpper(strings.TrimSpace(j.Decision)) {
	case "ALLOW":
		return &JudgmentResult{Decision: "allow", Reason: reasonOrDefault(j.Reason)}, nil
	case "DENY":
		return &JudgmentResult{Decision: "deny", Reason: reasonOrDefault(j.Reason)}, nil
	default:
		return nil, fmt.Errorf("%w: invalid decision %q", ErrJudgmentParse, j.Decision)
	}
}

func reasonOrDefault(s string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return "no reason provided"
}

// ParseReason extracts the reason text from an AI response.
func ParseReason(response string) string {
	return strings.TrimSpace(response)
}

// BuildReasonPrompt constructs a prompt for generating an explanation reason (not a judgment).
func BuildReasonPrompt(userPrompt string, toolInfo ToolInfo) string {
	cwdLine := ""
	if toolInfo.Cwd != "" {
		cwdLine = fmt.Sprintf("\nCwd: %s", toolInfo.Cwd)
	}
	return fmt.Sprintf(`You are explaining why a tool call was denied in Claude Code.
Generate a clear, helpful explanation for why this tool use is not permitted and suggest alternatives if possible.

Tool: %s
Input: %v%s

Instruction: %s

Respond with ONLY the explanation text. Do not include any prefix or labels.`, toolInfo.ToolName, toolInfo.ToolInput, cwdLine, userPrompt)
}
