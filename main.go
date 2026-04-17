package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"

	"github.com/kahunsyo-org/tool-checker/internal/action"
	"github.com/kahunsyo-org/tool-checker/internal/ai"
	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/hook"
	"github.com/kahunsyo-org/tool-checker/internal/logger"
	"github.com/kahunsyo-org/tool-checker/internal/rules"
)

// errPassDelegate signals that tool-checker should exit with code 1
// to delegate the decision to Claude Code's built-in permission system.
var errPassDelegate = errors.New("pass: delegate to Claude Code")

func main() {
	configPath := flag.String("config", "", "Path to YAML config file")
	flag.Parse()

	if *configPath == "" {
		for _, p := range []string{
			".tool-checker.yaml",
			os.ExpandEnv("$HOME/.tool-checker.yaml"),
			os.ExpandEnv("$HOME/.config/tool-checker/config.yaml"),
		} {
			if _, err := os.Stat(p); err == nil {
				*configPath = p
				break
			}
		}
		if *configPath == "" {
			fmt.Fprintln(os.Stderr, "no config file found")
			os.Exit(1)
		}
	}

	if err := run(*configPath); err != nil {
		if errors.Is(err, errPassDelegate) {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	// Read input from stdin
	input, err := hook.ReadInput(os.Stdin)
	if err != nil {
		return fmt.Errorf("reading input: %w", err)
	}

	// Load and validate config (regexes compiled, actions type-checked)
	cfg, err := config.Load(configPath)
	if err != nil {
		notifyErr := fmt.Sprintf("loading config: %v", err)
		exec.Command("terminal-notifier", "-title", "tool-checker", "-message", notifyErr).Run()
		return fmt.Errorf("%s", notifyErr)
	}

	// Create rule engine
	engine := rules.NewEngine(cfg)

	// Create AI registry (may be nil)
	aiRegistry, err := ai.NewRegistry(cfg.AI)
	if err != nil {
		return fmt.Errorf("creating AI registry: %w", err)
	}

	// Create logger (may be nil)
	log, err := logger.New(cfg.Log)
	if err != nil {
		// Log errors are non-fatal
		fmt.Fprintf(os.Stderr, "warning: logger init failed: %v\n", err)
	}

	// Evaluate rules
	match := engine.FindRule(input)

	var result *action.Result
	var ruleName string

	var steps []logger.StepEntry

	if match == nil {
		// No rule matched, use default action
		result = &action.Result{
			Decision: engine.DefaultAction().String(),
			Reason:   "no matching rule, using default action",
		}
	} else {
		ruleName = match.Rule.Name
		executor := action.NewExecutor(aiRegistry, log)
		result, err = executor.Execute(context.Background(), match.Rule, input)
		if err != nil {
			return fmt.Errorf("executing action: %w", err)
		}

		// Evaluate nested rules recursively
		result, ruleName, steps, err = evaluateNested(context.Background(), executor, engine, match.Rule, input, result, ruleName)
		if err != nil {
			return err
		}
	}

	// Append final result
	steps = append(steps, resultToStep(result, ruleName))

	// Log all decisions in one entry
	if log != nil {
		logErr := log.Log(&logger.Entry{
			SessionID: input.SessionID,
			ToolName:  input.ToolName,
			ToolInput: input.ToolInput,
			Decision:  result.Decision,
			Decisions: steps,
		})
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "warning: logging failed: %v\n", logErr)
		}
	}

	// Pass: delegate to Claude Code's built-in permission system
	if result.Decision == "pass" {
		return errPassDelegate
	}

	// Generate output
	output := hook.NewOutput(result.Decision, result.Reason)
	data, err := output.Marshal()
	if err != nil {
		return fmt.Errorf("marshaling output: %w", err)
	}

	_, err = os.Stdout.Write(data)
	return err
}

func resultToStep(r *action.Result, ruleName string) logger.StepEntry {
	return logger.StepEntry{
		Decision:   r.Decision,
		Reason:     r.Reason,
		RuleName:   ruleName,
		DurationMs: r.Duration.Milliseconds(),
		Retries:    r.Retries,
		Command:    r.Command,
		AIModel:    r.AIModel,
	}
}

// evaluateNested recursively evaluates nested rules after a parent action.
func evaluateNested(ctx context.Context, executor *action.Executor, engine *rules.Engine, rule *config.ValidatedRule, input *hook.Input, result *action.Result, ruleName string) (*action.Result, string, []logger.StepEntry, error) {
	if len(rule.Rules) == 0 {
		return result, ruleName, nil, nil
	}

	nestedMatch := engine.FindNestedRule(rule.Rules, input, result.Decision)
	if nestedMatch == nil {
		return result, ruleName, nil, nil
	}

	// Record the parent step before moving to nested
	steps := []logger.StepEntry{resultToStep(result, ruleName)}

	ruleName = ruleName + " > " + nestedMatch.Rule.Name
	nestedResult, err := executor.Execute(ctx, nestedMatch.Rule, input)
	if err != nil {
		return nil, "", nil, fmt.Errorf("executing nested action: %w", err)
	}

	finalResult, finalName, moreSteps, err := evaluateNested(ctx, executor, engine, nestedMatch.Rule, input, nestedResult, ruleName)
	if err != nil {
		return nil, "", nil, err
	}

	return finalResult, finalName, append(steps, moreSteps...), nil
}
