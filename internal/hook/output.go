package hook

import "encoding/json"

// Output represents the JSON output for Claude Code's hook system.
type Output struct {
	HookSpecificOutput HookSpecificOutput `json:"hookSpecificOutput"`
}

// HookSpecificOutput contains the hook decision and optional modifications.
type HookSpecificOutput struct {
	HookEventName          string                 `json:"hookEventName"`
	PermissionDecision     string                 `json:"permissionDecision"`
	PermissionDecisionReason string               `json:"permissionDecisionReason,omitempty"`
	UpdatedInput           map[string]interface{} `json:"updatedInput,omitempty"`
	AdditionalContext      string                 `json:"additionalContext,omitempty"`
}

// NewOutput creates a new Output with the given decision and reason.
func NewOutput(decision, reason string) *Output {
	return &Output{
		HookSpecificOutput: HookSpecificOutput{
			HookEventName:          "PreToolUse",
			PermissionDecision:     decision,
			PermissionDecisionReason: reason,
		},
	}
}

// Marshal serializes the output to JSON.
func (o *Output) Marshal() ([]byte, error) {
	return json.Marshal(o)
}
