// Package guard enforces agent-bridge's cost guardrails in code.
//
// The orchestrator (Gemini) is never trusted to police itself: the
// most expensive models are rejected here, before any worker process
// is spawned, unless the caller deliberately unlocks them for one
// call via the allow_expensive escape hatch.
//
// Rules (decided by the owner, 2026-12-08; refined 2026-12-09):
//   - agy pool: any model whose name contains "opus" is a LAST
//     RESORT (research, planning, heavy reasoning). It is rejected
//     unless allowExpensive is true. Everyday models are the
//     codenames neon, carbon and hydrogen.
//   - kiro pool: the exact model "gpt-5.6-sol" (rate 4.4x, the most
//     expensive model in the account) is a LAST RESORT, rejected
//     unless allowExpensive is true. Lookalikes such as
//     "gpt-5.6-solace" are NOT restricted: the match is exact.
package guard

import (
	"fmt"
	"strings"
)

// CheckAgyModel rejects agy model names containing "opus"
// (case-insensitive) unless allowExpensive is true — Opus is a
// last-resort model, unlocked per call only when cheaper models
// cannot handle the task. It returns nil for allowed models.
func CheckAgyModel(model string, allowExpensive bool) error {
	if strings.Contains(strings.ToLower(model), "opus") && !allowExpensive {
		return fmt.Errorf("cost guardrail: agy model %q is an Opus model, reserved as a last resort (too expensive). Use neon, carbon or hydrogen instead, or set allow_expensive=true if cheaper models genuinely cannot handle the task", model)
	}
	return nil
}

// CheckKiroModel rejects the exact kiro model "gpt-5.6-sol"
// (case-insensitive) unless allowExpensive is true — that model is
// a last-resort model, unlocked per call only when cheaper models
// cannot handle the task. It returns nil for allowed models.
func CheckKiroModel(model string, allowExpensive bool) error {
	if strings.EqualFold(strings.TrimSpace(model), "gpt-5.6-sol") && !allowExpensive {
		return fmt.Errorf("cost guardrail: kiro model %q is reserved as a last resort because it is the most expensive model in the account (4.4x rate). Use another model, e.g. claude-sonnet-5.5 or gpt-5.6-terra, or set allow_expensive=true if cheaper models genuinely cannot handle the task", model)
	}
	return nil
}
