package rules

import (
	"fmt"

	"github.com/kahunsyo-org/tool-checker/internal/config"
	"github.com/kahunsyo-org/tool-checker/internal/hook"
)

// MatchResult contains the matched rule and reason.
type MatchResult struct {
	Rule   *config.ValidatedRule
	Reason string
}

// Engine evaluates rules against hook input.
type Engine struct {
	rules         []config.ValidatedRule
	defaultAction config.Action
}

// NewEngine creates a new rule engine from validated config.
func NewEngine(cfg *config.ValidatedConfig) *Engine {
	return &Engine{
		rules:         cfg.Rules,
		defaultAction: cfg.DefaultAction,
	}
}

// FindRule returns the first rule that matches the input, or nil if none match.
func (e *Engine) FindRule(input *hook.Input) *MatchResult {
	for i := range e.rules {
		r := &e.rules[i]
		if matchRule(r, input) {
			return &MatchResult{Rule: r, Reason: r.Reason}
		}
	}
	return nil
}

// FindNestedRule returns the first nested rule that matches the input and parent decision.
func (e *Engine) FindNestedRule(nestedRules []config.ValidatedRule, input *hook.Input, parentDecision string) *MatchResult {
	for i := range nestedRules {
		r := &nestedRules[i]
		if r.ActionMatch != nil && !r.ActionMatch.MatchString(parentDecision) {
			continue
		}
		if matchRule(r, input) {
			return &MatchResult{Rule: r, Reason: r.Reason}
		}
	}
	return nil
}

// matchRule returns true if tool_name regex and all InputField patterns match (AND).
// e.g. tool_name:"^Bash$" + command:"rm\s+-rf" → matches {ToolName:"Bash", command:"rm -rf /"}
func matchRule(r *config.ValidatedRule, input *hook.Input) bool {
	// nil ToolName means "match any" (used in nested rules with omitted tool_name)
	if r.ToolName != nil && !r.ToolName.MatchString(input.ToolName) {
		return false
	}

	for _, f := range r.InputFields {
		val, ok := input.ToolInput[f.Name]
		if !ok {
			return false
		}
		// tool_input values are typically strings, but JSON numbers/bools
		// are decoded as other types — fall back to fmt.Sprintf for those.
		strVal, ok := val.(string)
		if !ok {
			strVal = fmt.Sprintf("%v", val)
		}
		if !f.Pattern.MatchString(strVal) {
			return false
		}
	}

	return true
}

// DefaultAction returns the config's default action.
func (e *Engine) DefaultAction() config.Action {
	return e.defaultAction
}
