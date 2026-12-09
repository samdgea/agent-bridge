package acp

import (
	"context"
	"testing"
)

func fakeList(models []string) func(context.Context, string) []string {
	return func(context.Context, string) []string { return models }
}

func TestResolveModelID(t *testing.T) {
	ctx := context.Background()

	// Full model ids pass through unchanged (wrapper behaviour).
	if got := ResolveModelID(ctx, "agy", "gemini-3.8-flash-high", fakeList(nil)); got != "gemini-3.8-flash-high" {
		t.Errorf("passthrough: got %q", got)
	}
	// Exact codename match in the live list.
	if got := ResolveModelID(ctx, "agy", "Carbon", fakeList([]string{"neon", "carbon", "hydrogen"})); got != "carbon" {
		t.Errorf("exact match: got %q", got)
	}
	// Single substring match wins.
	if got := ResolveModelID(ctx, "agy", "neon", fakeList([]string{"gemini-neon-1", "gemini-carbon-1"})); got != "gemini-neon-1" {
		t.Errorf("substring match: got %q", got)
	}
	// Several candidates, none -medium: first in list order wins.
	if got := ResolveModelID(ctx, "agy", "hydrogen", fakeList([]string{"gemini-hydrogen-a", "gemini-hydrogen-b"})); got != "gemini-hydrogen-a" {
		t.Errorf("ambiguous: got %q", got)
	}
	if got := ResolveModelID(ctx, "agy", "hydrogen", fakeList(nil)); got != "hydrogen" {
		t.Errorf("no list: got %q", got)
	}
	// Env override beats the list.
	t.Setenv("AGY_MODEL_NEON", "pinned-neon-id")
	if got := ResolveModelID(ctx, "agy", "neon", fakeList([]string{"gemini-neon-1"})); got != "pinned-neon-id" {
		t.Errorf("env override: got %q", got)
	}
}

// realAgyModels is the verbatim `agy models` output from the owner's
// Mac (agy 1.5.10, 2026-12-09). Each codename has several tier
// variants (-high/-xhigh/-medium/-low) plus orchestrator entries
// that also contain the codename as a substring.
const realAgyModels = `gemini-4-neon-high             Gemini 4 Neon (High)
gemini-4-neon-xhigh            Gemini 4 Neon (XHigh)
gemini-4-neon-medium           Gemini 4 Neon (Medium)
gemini-4-neon-low              Gemini 4 Neon (Low)
gemini-4-carbon-medium         Gemini 4 Carbon (Medium)
gemini-4-carbon-high           Gemini 4 Carbon (High)
gemini-4-carbon-low            Gemini 4 Carbon (Low)
gemini-4-hydrogen-high         Gemini 4 Hydrogen (High)
gemini-4-hydrogen-xhigh        Gemini 4 Hydrogen (XHigh)
gemini-4-hydrogen-medium       Gemini 4 Hydrogen (Medium)
gemini-4-hydrogen-low          Gemini 4 Hydrogen (Low)
gemini-pro-orchestrator-neon   Orchestrator (Neon)
gemini-pro-orchestrator        Orchestrator (Carbon)
gemini-pro-orchestrator-argon  Orchestrator (Argon)
claude-opus-5-5-low            Claude Opus 5.5 (Low)
claude-opus-5-5-medium         Claude Opus 5.5 (Medium)
claude-opus-5-5-high           Claude Opus 5.5 (High)
claude-sonnet-5-5-low          Claude Sonnet 5.5 (Low)
claude-sonnet-5-5-medium       Claude Sonnet 5.5 (Medium)
claude-sonnet-5-5-high         Claude Sonnet 5.5 (High)
`

func TestResolveModelIDRealAgyModels(t *testing.T) {
	ctx := context.Background()
	list := fakeList(ParseModelsOutput(realAgyModels))

	// Each codename resolves to its balanced -medium tier variant,
	// never to an orchestrator entry.
	for codename, want := range map[string]string{
		"neon":     "gemini-4-neon-medium",
		"carbon":   "gemini-4-carbon-medium",
		"hydrogen": "gemini-4-hydrogen-medium",
	} {
		if got := ResolveModelID(ctx, "agy", codename, list); got != want {
			t.Errorf("%s: got %q, want %q", codename, got, want)
		}
	}

	// An orchestrator entry alone must not resolve a codename:
	// with no other candidates the codename passes through.
	orchOnly := fakeList([]string{"gemini-pro-orchestrator-neon"})
	if got := ResolveModelID(ctx, "agy", "neon", orchOnly); got != "neon" {
		t.Errorf("orchestrator-only: got %q, want passthrough %q", got, "neon")
	}

	// Env override still wins over the real list.
	t.Setenv("AGY_MODEL_CARBON", "pinned-carbon-id")
	if got := ResolveModelID(ctx, "agy", "carbon", list); got != "pinned-carbon-id" {
		t.Errorf("env override over real list: got %q", got)
	}
}

func TestParseModelsOutput(t *testing.T) {
	out := "Fetching available models...\ngemini-3.8-flash-high\ngemini-3.8-flash-high\n\nclaude-sonnet-4-6\textra\nError: something\n"
	got := ParseModelsOutput(out)
	want := []string{"gemini-3.8-flash-high", "claude-sonnet-4-6"}
	if len(got) != len(want) {
		t.Fatalf("ParseModelsOutput = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseModelsOutput = %v, want %v", got, want)
		}
	}
}
