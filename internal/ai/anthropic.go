package ai

import (
	"context"
	"fmt"
	"os"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/kahunsyo-org/tool-checker/internal/config"
)

// AnthropicProvider uses the Anthropic API for AI judgment.
type AnthropicProvider struct {
	apiKeyEnv string
	model     string
}

// NewAnthropicProvider creates a new Anthropic provider.
func NewAnthropicProvider(cfg config.AIProvider) (*AnthropicProvider, error) {
	return &AnthropicProvider{
		apiKeyEnv: cfg.APIKeyEnv,
		model:     cfg.Model,
	}, nil
}

// call sends a prompt to the Anthropic API and returns the raw response text.
func (p *AnthropicProvider) call(ctx context.Context, fullPrompt string, model string, maxTokens int) (string, error) {
	apiKey := os.Getenv(p.apiKeyEnv)
	if apiKey == "" {
		return "", fmt.Errorf("API key not set: %s", p.apiKeyEnv)
	}

	client := anthropic.NewClient(option.WithAPIKey(apiKey))

	m := p.model
	if model != "" {
		m = model
	}

	msg, err := client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(m),
		MaxTokens: int64(maxTokens),
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(fullPrompt)),
		},
	})
	if err != nil {
		return "", fmt.Errorf("anthropic API call: %w", err)
	}

	responseText := ""
	for _, block := range msg.Content {
		if block.Type == "text" {
			responseText += block.AsText().Text
		}
	}

	return responseText, nil
}

// Judge sends the tool info to the Anthropic API for evaluation.
func (p *AnthropicProvider) Judge(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (*JudgmentResult, error) {
	resp, err := p.call(ctx, BuildJudgmentPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return nil, err
	}
	return ParseJudgment(resp)
}

// GenerateReason sends the tool info to the Anthropic API to generate a denial reason.
func (p *AnthropicProvider) GenerateReason(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (string, error) {
	resp, err := p.call(ctx, BuildReasonPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return "", err
	}
	return ParseReason(resp), nil
}
