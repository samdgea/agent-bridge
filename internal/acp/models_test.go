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
	// Ambiguous or unknown: codename passes through for agy to validate.
	if got := ResolveModelID(ctx, "agy", "hydrogen", fakeList([]string{"gemini-hydrogen-a", "gemini-hydrogen-b"})); got != "hydrogen" {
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
