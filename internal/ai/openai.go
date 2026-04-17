package ai

import (
	"context"
	"fmt"
	"os"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/kahunsyo-org/tool-checker/internal/config"
)

// OpenAIProvider uses an OpenAI-compatible API for AI judgment.
type OpenAIProvider struct {
	apiKeyEnv string
	baseURL   string
	model     string
}

// NewOpenAIProvider creates a new OpenAI provider.
func NewOpenAIProvider(cfg config.AIProvider) (*OpenAIProvider, error) {
	return &OpenAIProvider{
		apiKeyEnv: cfg.APIKeyEnv,
		baseURL:   cfg.BaseURL,
		model:     cfg.Model,
	}, nil
}

// call sends a prompt to the OpenAI-compatible API and returns the raw response text.
func (p *OpenAIProvider) call(ctx context.Context, fullPrompt string, model string, maxTokens int) (string, error) {
	opts := []option.RequestOption{}

	if p.apiKeyEnv != "" {
		apiKey := os.Getenv(p.apiKeyEnv)
		if apiKey == "" {
			return "", fmt.Errorf("API key not set: %s", p.apiKeyEnv)
		}
		opts = append(opts, option.WithAPIKey(apiKey))
	} else {
		// For servers that don't require auth (e.g. local LM Studio)
		opts = append(opts, option.WithAPIKey("dummy"))
	}

	if p.baseURL != "" {
		opts = append(opts, option.WithBaseURL(p.baseURL))
	}

	client := openai.NewClient(opts...)

	m := p.model
	if model != "" {
		m = model
	}

	completion, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: m,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.UserMessage(fullPrompt),
		},
		MaxTokens: openai.Int(int64(maxTokens)),
	})
	if err != nil {
		return "", fmt.Errorf("openai API call: %w", err)
	}

	if len(completion.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	return completion.Choices[0].Message.Content, nil
}

// Judge sends the tool info to an OpenAI-compatible API for evaluation.
func (p *OpenAIProvider) Judge(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (*JudgmentResult, error) {
	resp, err := p.call(ctx, BuildJudgmentPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return nil, err
	}
	return ParseJudgment(resp)
}

// GenerateReason sends the tool info to an OpenAI-compatible API to generate a denial reason.
func (p *OpenAIProvider) GenerateReason(ctx context.Context, prompt string, model string, maxTokens int, toolInfo ToolInfo) (string, error) {
	resp, err := p.call(ctx, BuildReasonPrompt(prompt, toolInfo), model, maxTokens)
	if err != nil {
		return "", err
	}
	return ParseReason(resp), nil
}
