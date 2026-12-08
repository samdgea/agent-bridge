package acp

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Codenames are the model names the owner uses in Antigravity
// (Neon / Carbon / Hydrogen). Antigravity's ACP `session/set_model`
// takes a modelId, so a codename must be resolved to a modelId before
// the session is configured. Resolution order:
//
//  1. Env override: AGY_MODEL_NEON / AGY_MODEL_CARBON /
//     AGY_MODEL_HYDROGEN (lets the owner pin exact ids on his machine
//     without a code change — the exact ids are account-dependent).
//  2. Live `agy models` list: an entry equal to the codename, or the
//     single entry containing the codename (case-insensitive).
//  3. Passthrough: the codename itself is handed to session/set_model
//     and agy validates it; its error is surfaced to the caller.
//
// A requested name that is not a codename (e.g. a full modelId such as
// "gemini-3.8-flash-high") is passed through unchanged, mirroring how
// agy-cli-wrapper forwards model ids.
func ResolveModelID(ctx context.Context, bin, requested string, listFn func(context.Context, string) []string) string {
	key := strings.ToLower(strings.TrimSpace(requested))
	if !IsCodename(key) {
		return requested
	}
	if v := os.Getenv("AGY_MODEL_" + strings.ToUpper(key)); strings.TrimSpace(v) != "" {
		return v
	}
	if listFn == nil {
		listFn = ListModels
	}
	models := listFn(ctx, bin)
	for _, m := range models {
		if strings.EqualFold(m, key) {
			return m
		}
	}
	var contains []string
	for _, m := range models {
		if strings.Contains(strings.ToLower(m), key) {
			contains = append(contains, m)
		}
	}
	if len(contains) == 1 {
		return contains[0]
	}
	return key
}

// IsCodename reports whether name is one of the Antigravity codenames
// this bridge knows about.
func IsCodename(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "neon", "carbon", "hydrogen":
		return true
	}
	return false
}

// ListModels returns the model ids reported by `agy models`, parsed the
// same way agy-cli-wrapper parses them. It returns nil when the list
// cannot be read (for example before sign-in).
func ListModels(ctx context.Context, bin string) []string {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "models")
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseModelsOutput(string(out))
}

// ParseModelsOutput extracts model ids from `agy models` text output:
// first whitespace-delimited token of each non-empty line, skipping
// status lines such as "Fetching available models..." and errors.
func ParseModelsOutput(out string) []string {
	var models []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "fetching") || strings.HasPrefix(lower, "error") {
			continue
		}
		tok := strings.FieldsFunc(line, func(r rune) bool { return r == '\t' || r == ' ' })[0]
		if tok != "" && !seen[tok] {
			seen[tok] = true
			models = append(models, tok)
		}
	}
	return models
}
