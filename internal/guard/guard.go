// Package guard enforces agent-bridge's cost guardrails in code.
//
// The orchestrator (Gemini) is never trusted to police itself: expensive
// models are rejected here, before any worker process is spawned.
//
// Rules (decided by the owner, 2026-12-08):
//   - agy pool: any model whose name contains "opus" is banned (too
//     expensive / "boros"). Allowed codenames: neon, carbon, hydrogen.
//   - kiro pool: the exact model "gpt-5.6-sol" is banned (rate 4.4x, the
//     most expensive model in the account). Lookalikes such as
//     "gpt-5.6-solace" are NOT banned: the match is exact.
package guard

import (
	"fmt"
	"strings"
)

// CheckAgyModel rejects agy model names containing "opus"
// (case-insensitive). It returns nil for allowed models.
func CheckAgyModel(model string) error {
	if strings.Contains(strings.ToLower(model), "opus") {
		return fmt.Errorf("cost guardrail: agy model %q is banned because it is an Opus model (too expensive). Use neon, carbon or hydrogen instead", model)
	}
	return nil
}

// CheckKiroModel rejects the exact kiro model "gpt-5.6-sol"
// (case-insensitive). It returns nil for allowed models.
func CheckKiroModel(model string) error {
	if strings.EqualFold(strings.TrimSpace(model), "gpt-5.6-sol") {
		return fmt.Errorf("cost guardrail: kiro model %q is banned because it is the most expensive model in the account (4.4x rate). Use another model, e.g. claude-sonnet-5.5 or gpt-5.6-terra", model)
	}
	return nil
}
