package config

import (
	"fmt"
	"os"
	"regexp"
	"sort"

	"github.com/kahunsyo-org/tool-checker/internal/pathutil"
	"gopkg.in/yaml.v3"
)

// Action represents a validated action type.
type Action int

const (
	ActionAllow   Action = iota
	ActionDeny
	ActionAsk
	ActionCommand
	ActionAI
	ActionPass // delegate to Claude Code's built-in permission system
)

// String returns the string representation of an Action.
func (a Action) String() string {
	switch a {
	case ActionAllow:
		return "allow"
	case ActionDeny:
		return "deny"
	case ActionAsk:
		return "ask"
	case ActionCommand:
		return "command"
	case ActionAI:
		return "ai"
	case ActionPass:
		return "pass"
	default:
		return "unknown"
	}
}

func parseAction(s string) (Action, error) {
	switch s {
	case "allow":
		return ActionAllow, nil
	case "deny":
		return ActionDeny, nil
	case "ask":
		return ActionAsk, nil
	case "command":
		return ActionCommand, nil
	case "ai":
		return ActionAI, nil
	case "pass":
		return ActionPass, nil
	default:
		return 0, fmt.Errorf("invalid action: %q", s)
	}
}

// MatchField holds a pre-compiled regex pattern for a tool_input field.
type MatchField struct {
	Name    string
	Pattern *regexp.Regexp
}

const (
	// DefaultTimeoutSeconds is used when neither rule nor config specifies a timeout.
	DefaultTimeoutSeconds = 10
	// DefaultMaxTokens is used when neither rule nor ai config specifies max_tokens.
	DefaultMaxTokens = 256
	// DefaultRetries is used when neither rule nor ai config specifies retries.
	DefaultRetries = 0
)

// ValidatedRule holds a fully validated and compiled rule.
type ValidatedRule struct {
	Name        string
	ToolName    *regexp.Regexp   // nil in nested rules means "match any"
	InputFields []MatchField
	Action      Action
	Reason      string
	Command     string           // only for ActionCommand
	Timeout     int              // seconds; always > 0 after validation; for ActionCommand and ActionAI
	Retries     int              // >= 0 after validation; for ActionCommand and ActionAI
	AI          *RuleAI          // only for ActionAI
	ReasonAI    *ReasonAI        // only for ActionDeny; AI-generated reason
	ActionMatch *regexp.Regexp   // nested only: matches parent decision; nil = match any
	Rules       []ValidatedRule  // nested rules (recursive)
}

// ValidatedConfig holds the fully validated configuration.
type ValidatedConfig struct {
	DefaultAction  Action
	DefaultTimeout int // seconds; always > 0 after validation
	Rules          []ValidatedRule
	AI             *AIConfig
	Log            *LogConfig
}

// ReasonAI contains settings for AI-generated denial reasons.
type ReasonAI struct {
	Provider  string `yaml:"provider,omitempty"`
	Prompt    string `yaml:"prompt"`
	Model     string `yaml:"model,omitempty"`
	MaxTokens int    `yaml:"max_tokens,omitempty"` // always > 0 after validation
}

// RuleAI contains AI-specific settings for a rule.
type RuleAI struct {
	Provider  string `yaml:"provider,omitempty"`
	Prompt    string `yaml:"prompt"`
	Model     string `yaml:"model,omitempty"`
	MaxTokens int    `yaml:"max_tokens,omitempty"` // always > 0 after validation
	Retries   int    `yaml:"retries,omitempty"`    // >= 0 after validation
}

// AIConfig holds global AI provider configuration.
type AIConfig struct {
	DefaultProvider string                `yaml:"default_provider"`
	MaxTokens       int                   `yaml:"max_tokens,omitempty"`
	Retries         int                   `yaml:"retries,omitempty"`
	Providers       map[string]AIProvider `yaml:"providers"`
}

// AIProvider represents an AI provider configuration.
type AIProvider struct {
	Type      string `yaml:"type"`
	APIKeyEnv string `yaml:"api_key_env,omitempty"`
	BaseURL   string `yaml:"base_url,omitempty"`
	Model     string `yaml:"model"`
}

// LogConfig holds logging configuration.
type LogConfig struct {
	Enabled bool   `yaml:"enabled"`
	Path    string `yaml:"path"`
	Format  string `yaml:"format"`
}

// rawConfig is the YAML deserialization target.
type rawConfig struct {
	DefaultAction  string     `yaml:"default_action"`
	DefaultTimeout int        `yaml:"default_timeout,omitempty"`
	Rules          []rawRule  `yaml:"rules"`
	AI             *AIConfig  `yaml:"ai,omitempty"`
	Log            *LogConfig `yaml:"log,omitempty"`
}

type rawRule struct {
	Name     string         `yaml:"name"`
	Match    rawMatchConfig `yaml:"match"`
	Action   string         `yaml:"action"`
	Reason   string         `yaml:"reason,omitempty"`
	Command  string         `yaml:"command,omitempty"`
	Timeout  int            `yaml:"timeout,omitempty"`
	Retries  int            `yaml:"retries,omitempty"`
	AI       *RuleAI        `yaml:"ai,omitempty"`
	ReasonAI *ReasonAI      `yaml:"reason_ai,omitempty"`
	Rules    []rawRule       `yaml:"rules,omitempty"`
}

type rawMatchConfig struct {
	ToolName  string            `yaml:"tool_name,omitempty"`
	ToolInput map[string]string `yaml:"tool_input,omitempty"`
	Action    string            `yaml:"action,omitempty"` // nested only: regex matching parent decision
}

// Load reads, parses, and validates the YAML configuration.
// Returns a ValidatedConfig with all regexes pre-compiled and actions type-checked.
func Load(path string) (*ValidatedConfig, error) {
	path, err := pathutil.ExpandHome(path)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}

	return validate(raw)
}

func validate(raw rawConfig) (*ValidatedConfig, error) {
	defaultAction := ActionAsk
	if raw.DefaultAction != "" {
		a, err := parseAction(raw.DefaultAction)
		if err != nil {
			return nil, fmt.Errorf("default_action: %w", err)
		}
		defaultAction = a
	}

	defaultTimeout := raw.DefaultTimeout
	if defaultTimeout <= 0 {
		defaultTimeout = DefaultTimeoutSeconds
	}

	defaultMaxTokens := DefaultMaxTokens
	if raw.AI != nil && raw.AI.MaxTokens > 0 {
		defaultMaxTokens = raw.AI.MaxTokens
	}

	defaultRetries := DefaultRetries
	if raw.AI != nil && raw.AI.Retries > 0 {
		defaultRetries = raw.AI.Retries
	}

	rules := make([]ValidatedRule, 0, len(raw.Rules))
	for i, r := range raw.Rules {
		vr, err := validateRule(i, r, "", defaultTimeout, defaultMaxTokens, defaultRetries, false)
		if err != nil {
			return nil, err
		}
		rules = append(rules, *vr)
	}

	if raw.AI != nil && raw.AI.DefaultProvider != "" {
		if _, ok := raw.AI.Providers[raw.AI.DefaultProvider]; !ok {
			return nil, fmt.Errorf("default_provider %q not found in providers", raw.AI.DefaultProvider)
		}
	}

	return &ValidatedConfig{
		DefaultAction:  defaultAction,
		DefaultTimeout: defaultTimeout,
		Rules:          rules,
		AI:             raw.AI,
		Log:            raw.Log,
	}, nil
}

// generateRuleName creates a name from the rule's action and match pattern
// when the user omits the name field. Format: "action:tool_name(key:value)"
func generateRuleName(r rawRule) string {
	base := r.Action
	if r.Match.ToolName != "" {
		base += ":" + r.Match.ToolName
	} else if r.Match.Action != "" {
		base += ":" + r.Match.Action
	}
	if len(r.Match.ToolInput) > 0 {
		// Sort keys for deterministic output
		keys := make([]string, 0, len(r.Match.ToolInput))
		for k := range r.Match.ToolInput {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		base += "(" + keys[0] + ":" + r.Match.ToolInput[keys[0]] + ")"
	}
	return base
}

// validateRule validates a single rule. parentName is used for error context in nested rules.
// nested=true relaxes tool_name requirement and enables match.action.
func validateRule(idx int, r rawRule, parentName string, defaultTimeout, defaultMaxTokens, defaultRetries int, nested bool) (*ValidatedRule, error) {
	if r.Name == "" {
		r.Name = generateRuleName(r)
	}
	rulePath := r.Name
	if parentName != "" {
		rulePath = parentName + " > " + r.Name
	}

	if !nested && r.Match.ToolName == "" {
		return nil, fmt.Errorf("rule %q: missing match.tool_name", rulePath)
	}

	if !nested && r.Match.Action != "" {
		return nil, fmt.Errorf("rule %q: match.action is only allowed in nested rules", rulePath)
	}

	action, err := parseAction(r.Action)
	if err != nil {
		return nil, fmt.Errorf("rule %q: %w", rulePath, err)
	}

	if action == ActionCommand && r.Command == "" {
		return nil, fmt.Errorf("rule %q: command action requires 'command' field", rulePath)
	}
	if action == ActionAI && r.AI == nil {
		return nil, fmt.Errorf("rule %q: ai action requires 'ai' field", rulePath)
	}

	// tool_name: required for top-level, optional for nested (nil = match any)
	var toolNameRe *regexp.Regexp
	if r.Match.ToolName != "" {
		toolNameRe, err = regexp.Compile(r.Match.ToolName)
		if err != nil {
			return nil, fmt.Errorf("rule %q: invalid tool_name regex %q: %w", rulePath, r.Match.ToolName, err)
		}
	}

	var inputFields []MatchField
	for field, pattern := range r.Match.ToolInput {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("rule %q: invalid tool_input.%s regex %q: %w", rulePath, field, pattern, err)
		}
		inputFields = append(inputFields, MatchField{Name: field, Pattern: re})
	}

	// match.action: only for nested rules, regex matching parent decision
	var actionMatch *regexp.Regexp
	if r.Match.Action != "" {
		actionMatch, err = regexp.Compile(r.Match.Action)
		if err != nil {
			return nil, fmt.Errorf("rule %q: invalid match.action regex %q: %w", rulePath, r.Match.Action, err)
		}
	}

	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	// Resolve AI settings: rule > ai global > default constant
	ai := r.AI
	if ai != nil {
		if ai.Retries < 0 {
			return nil, fmt.Errorf("rule %q: ai.retries must be >= 0", rulePath)
		}
		maxTokens := ai.MaxTokens
		if maxTokens <= 0 {
			maxTokens = defaultMaxTokens
		}
		retries := ai.Retries
		if retries == 0 {
			retries = defaultRetries
		}
		ai = &RuleAI{
			Provider:  ai.Provider,
			Prompt:    ai.Prompt,
			Model:     ai.Model,
			MaxTokens: maxTokens,
			Retries:   retries,
		}
	}

	// Resolve rule-level retries for command action
	if r.Retries < 0 {
		return nil, fmt.Errorf("rule %q: retries must be >= 0", rulePath)
	}
	retries := r.Retries
	if retries == 0 {
		retries = defaultRetries
	}

	// Validate and resolve reason_ai settings
	var reasonAI *ReasonAI
	if r.ReasonAI != nil {
		if action != ActionDeny {
			return nil, fmt.Errorf("rule %q: reason_ai is only supported for deny action", rulePath)
		}
		if r.ReasonAI.Prompt == "" {
			return nil, fmt.Errorf("rule %q: reason_ai.prompt is required", rulePath)
		}
		maxTokens := r.ReasonAI.MaxTokens
		if maxTokens <= 0 {
			maxTokens = defaultMaxTokens
		}
		reasonAI = &ReasonAI{
			Provider:  r.ReasonAI.Provider,
			Prompt:    r.ReasonAI.Prompt,
			Model:     r.ReasonAI.Model,
			MaxTokens: maxTokens,
		}
	}

	// Validate nested rules (recursive)
	var nestedRules []ValidatedRule
	for i, nr := range r.Rules {
		vr, err := validateRule(i, nr, rulePath, defaultTimeout, defaultMaxTokens, defaultRetries, true)
		if err != nil {
			return nil, err
		}
		nestedRules = append(nestedRules, *vr)
	}

	return &ValidatedRule{
		Name:        r.Name,
		ToolName:    toolNameRe,
		InputFields: inputFields,
		Action:      action,
		Reason:      r.Reason,
		Command:     r.Command,
		Timeout:     timeout,
		Retries:     retries,
		AI:          ai,
		ReasonAI:    reasonAI,
		ActionMatch: actionMatch,
		Rules:       nestedRules,
	}, nil
}
