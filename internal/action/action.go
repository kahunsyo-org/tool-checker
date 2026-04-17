package action

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/kahunsyo-org/tool-checker/internal/ai"
	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/hook"
	"github.com/kahunsyo-org/tool-checker/internal/logger"
)

// Result represents the outcome of an action execution.
type Result struct {
	Decision string
	Reason   string
	Duration time.Duration // execution time
	Retries  int           // number of retries performed (0 = no retry)
	Command  string        // executed command (ActionCommand only)
	AIModel  string        // AI model used (ActionAI only)
}

// Executor handles executing actions based on matched rules.
type Executor struct {
	aiRegistry *ai.Registry
	logger     *logger.Logger
}

// NewExecutor creates a new action executor.
func NewExecutor(aiRegistry *ai.Registry, logger *logger.Logger) *Executor {
	return &Executor{aiRegistry: aiRegistry, logger: logger}
}

// Execute runs the action defined by the matched rule.
func (e *Executor) Execute(ctx context.Context, rule *config.ValidatedRule, input *hook.Input) (*Result, error) {
	switch rule.Action {
	case config.ActionAllow:
		return &Result{Decision: "allow", Reason: rule.Reason}, nil
	case config.ActionDeny:
		return e.executeDeny(ctx, rule, input), nil
	case config.ActionAsk:
		return &Result{Decision: "ask", Reason: rule.Reason}, nil
	case config.ActionPass:
		return &Result{Decision: "pass", Reason: rule.Reason}, nil
	case config.ActionCommand:
		return e.executeCommand(ctx, rule, input)
	case config.ActionAI:
		return e.executeAI(ctx, rule, input)
	default:
		return nil, fmt.Errorf("unknown action: %v", rule.Action)
	}
}

func (e *Executor) executeDeny(ctx context.Context, rule *config.ValidatedRule, input *hook.Input) *Result {
	result := &Result{Decision: "deny", Reason: rule.Reason}

	if rule.ReasonAI == nil || e.aiRegistry == nil {
		return result
	}

	provider, err := e.aiRegistry.Get(rule.ReasonAI.Provider)
	if err != nil {
		e.logger.Log(&logger.Entry{SessionID: input.SessionID, ToolName: input.ToolName, ToolInput: input.ToolInput, Decisions: []logger.StepEntry{{Decision: "error", Reason: fmt.Sprintf("reason_ai: provider error: %v", err)}}})
		return result
	}

	toolInfo := ai.ToolInfo{
		ToolName:  input.ToolName,
		ToolInput: input.ToolInput,
		Cwd:       input.Cwd,
	}

	model := rule.ReasonAI.Model
	if model == "" {
		model = "(provider default)"
	}

	start := time.Now()
	aiCtx, cancel := context.WithTimeout(ctx, time.Duration(rule.Timeout)*time.Second)
	defer cancel()

	// No retry for reason_ai: deny decision is already made, reason is best-effort.
	aiReason, err := provider.GenerateReason(aiCtx, rule.ReasonAI.Prompt, rule.ReasonAI.Model, rule.ReasonAI.MaxTokens, toolInfo)
	result.Duration = time.Since(start)
	result.AIModel = model

	if err != nil {
		e.logger.Log(&logger.Entry{SessionID: input.SessionID, ToolName: input.ToolName, ToolInput: input.ToolInput, Decisions: []logger.StepEntry{{Decision: "error", Reason: fmt.Sprintf("reason_ai: generation error: %v", err)}}})
		return result
	}
	if aiReason == "" {
		return result
	}

	result.Reason = aiReason
	return result
}

func (e *Executor) executeCommand(ctx context.Context, rule *config.ValidatedRule, input *hook.Input) (*Result, error) {
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("marshaling input for command: %w", err)
	}

	start := time.Now()
	var timedOut bool
	attempts := 0
	for attempt := 0; attempt <= rule.Retries; attempt++ {
		cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(rule.Timeout)*time.Second)

		cmd := exec.CommandContext(cmdCtx, "sh", "-c", rule.Command)
		cmd.Stdin = nil
		cmd.Env = append(cmd.Environ(),
			fmt.Sprintf("TOOL_NAME=%s", input.ToolName),
			fmt.Sprintf("TOOL_INPUT=%s", string(inputJSON)),
		)

		err := cmd.Run()
		timedOut = cmdCtx.Err() == context.DeadlineExceeded
		cancel()
		attempts++

		if err == nil {
			return &Result{Decision: "allow", Command: rule.Command, Duration: time.Since(start), Retries: attempts - 1}, nil
		}
	}

	r := &Result{Decision: "deny", Command: rule.Command, Duration: time.Since(start), Retries: attempts - 1}
	if timedOut {
		r.Reason = "Timeout tool check"
	}
	return r, nil
}

func (e *Executor) executeAI(ctx context.Context, rule *config.ValidatedRule, input *hook.Input) (*Result, error) {
	if e.aiRegistry == nil {
		return nil, fmt.Errorf("AI registry not configured")
	}
	if rule.AI == nil {
		return nil, fmt.Errorf("ai action requires 'ai' configuration")
	}

	provider, err := e.aiRegistry.Get(rule.AI.Provider)
	if err != nil {
		return nil, fmt.Errorf("getting AI provider: %w", err)
	}

	toolInfo := ai.ToolInfo{
		ToolName:  input.ToolName,
		ToolInput: input.ToolInput,
		Cwd:       input.Cwd,
	}

	model := rule.AI.Model
	if model == "" {
		model = "(provider default)"
	}

	start := time.Now()
	var timedOut bool
	var lastErr error
	attempts := 0
	for attempt := 0; attempt <= rule.AI.Retries; attempt++ {
		aiCtx, cancel := context.WithTimeout(ctx, time.Duration(rule.Timeout)*time.Second)

		decision, err := provider.Judge(aiCtx, rule.AI.Prompt, rule.AI.Model, rule.AI.MaxTokens, toolInfo)
		timedOut = aiCtx.Err() == context.DeadlineExceeded
		cancel()
		attempts++

		if err == nil {
			return &Result{Decision: decision.Decision, Reason: decision.Reason, AIModel: model, Duration: time.Since(start), Retries: attempts - 1}, nil
		}
		lastErr = err
		if attempt < rule.AI.Retries {
			e.logger.Log(&logger.Entry{SessionID: input.SessionID, ToolName: input.ToolName, ToolInput: input.ToolInput, Decisions: []logger.StepEntry{{Decision: "error", Reason: fmt.Sprintf("ai: attempt %d/%d failed: %v", attempt+1, rule.AI.Retries+1, err)}}})
		}
	}

	r := &Result{Decision: "deny", AIModel: model, Duration: time.Since(start), Retries: attempts - 1}
	if timedOut {
		r.Reason = "Timeout tool check"
	} else if lastErr != nil {
		r.Reason = fmt.Sprintf("AI judgment failed after %d attempt(s): %v", attempts, lastErr)
	}
	return r, nil
}
