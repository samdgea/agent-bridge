package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samdgea/agent-bridge/internal/config"
	"github.com/samdgea/agent-bridge/internal/logx"
	"github.com/samdgea/agent-bridge/internal/mcp"
)

func handlerByName(t *testing.T, d *Deps, name string) mcp.Handler {
	t.Helper()
	for _, tool := range All(d) {
		if tool.Def.Name == name {
			return tool.Handler
		}
	}
	t.Fatalf("tool %q not found", name)
	return nil
}

func call(t *testing.T, h mcp.Handler, args map[string]any) mcp.CallResult {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return h(context.Background(), raw)
}

// The allowlist invariant: an unknown mcp_servers name must fail
// BEFORE the agy binary is spawned. The deps point AGY_BIN at a
// nonexistent path — if resolution happened after (or during) the
// spawn attempt, the error would be about starting agy instead.
func TestDelegateAgyUnknownMCPServerFailsBeforeSpawn(t *testing.T) {
	cfg, err := config.LoadEmpty()
	if err != nil {
		t.Fatal(err)
	}
	d := &Deps{AgyBin: "/definitely/not/agy", KiroBin: "/definitely/not/kiro", Config: cfg}
	h := handlerByName(t, d, "delegate_agy")
	res := call(t, h, map[string]any{
		"prompt":      "halo",
		"model":       "carbon",
		"cwd":         t.TempDir(),
		"mcp_servers": []string{"tidak-ada"},
	})
	if !res.IsError {
		t.Fatalf("expected error, got %+v", res)
	}
	if !strings.Contains(res.Text, "allowlist") || !strings.Contains(res.Text, `"tidak-ada"`) {
		t.Fatalf("error should name the server and the allowlist, got: %s", res.Text)
	}
}

func TestResolveKiroModel(t *testing.T) {
	cases := []struct {
		name, model, agent, want string
	}{
		{"explicit model wins", "claude-haiku-5.5", "", "claude-haiku-5.5"},
		{"explicit model wins over agent", "claude-haiku-5.5", "reviewer", "claude-haiku-5.5"},
		{"empty without agent gets default", "", "", DefaultKiroModel},
		{"empty with agent stays empty (profile decides)", "", "bulk-coder", ""},
	}
	for _, c := range cases {
		if got := resolveKiroModel(c.model, c.agent); got != c.want {
			t.Errorf("%s: resolveKiroModel(%q, %q) = %q, want %q", c.name, c.model, c.agent, got, c.want)
		}
	}
	if got := modelLabel(""); got != "profile" {
		t.Errorf("modelLabel(\"\") = %q, want profile", got)
	}
	if got := modelLabel("claude-sonnet-5.5"); got != "claude-sonnet-5.5" {
		t.Errorf("modelLabel(set) = %q, want unchanged", got)
	}
}

// Last-resort escape hatch (v0.2.3): Opus via delegate_agy is
// rejected by the guardrail without allow_expensive, and passes the
// guardrail with it (then fails only at the spawn step, because the
// test deps point at a nonexistent agy binary).
func TestDelegateAgyOpusLastResort(t *testing.T) {
	d := &Deps{AgyBin: "/definitely/not/agy", KiroBin: "/definitely/not/kiro"}
	h := handlerByName(t, d, "delegate_agy")

	res := call(t, h, map[string]any{
		"prompt": "halo",
		"model":  "claude-opus-5-5-medium",
		"cwd":    t.TempDir(),
	})
	if !res.IsError || !strings.Contains(res.Text, "cost guardrail") {
		t.Fatalf("opus without allow_expensive should be guardrail-rejected, got %+v", res)
	}

	res = call(t, h, map[string]any{
		"prompt":          "halo",
		"model":           "claude-opus-5-5-medium",
		"cwd":             t.TempDir(),
		"allow_expensive": true,
	})
	if !res.IsError || strings.Contains(res.Text, "cost guardrail") || !strings.Contains(res.Text, "delegate_agy failed") {
		t.Fatalf("opus with allow_expensive should pass the guardrail and fail at spawn, got %+v", res)
	}
}

// Same hatch on the kiro side: gpt-5.6-sol is rejected without the
// flag and unlocked with it, for both delegate_kiro and kiro_continue.
func TestDelegateKiroSolLastResort(t *testing.T) {
	d := &Deps{AgyBin: "/definitely/not/agy", KiroBin: "/definitely/not/kiro"}

	h := handlerByName(t, d, "delegate_kiro")
	res := call(t, h, map[string]any{
		"prompt": "halo",
		"model":  "gpt-5.6-sol",
		"cwd":    t.TempDir(),
	})
	if !res.IsError || !strings.Contains(res.Text, "cost guardrail") {
		t.Fatalf("gpt-5.6-sol without allow_expensive should be guardrail-rejected, got %+v", res)
	}
	res = call(t, h, map[string]any{
		"prompt":          "halo",
		"model":           "gpt-5.6-sol",
		"cwd":             t.TempDir(),
		"allow_expensive": true,
	})
	if !res.IsError || strings.Contains(res.Text, "cost guardrail") || !strings.Contains(res.Text, "delegate_kiro failed") {
		t.Fatalf("gpt-5.6-sol with allow_expensive should pass the guardrail and fail at spawn, got %+v", res)
	}

	hc := handlerByName(t, d, "kiro_continue")
	res = call(t, hc, map[string]any{
		"session_id": "sess-x",
		"prompt":     "lanjut",
		"model":      "gpt-5.6-sol",
		"cwd":        t.TempDir(),
	})
	if !res.IsError || !strings.Contains(res.Text, "cost guardrail") {
		t.Fatalf("kiro_continue gpt-5.6-sol without allow_expensive should be guardrail-rejected, got %+v", res)
	}
}

// A last-resort call must be visible in the delegation log: the
// entry carries "expensive":true. A normal call omits the field.
func TestLastResortLoggedAsExpensive(t *testing.T) {
	stateDir := t.TempDir()
	logger := logx.New(stateDir)
	if logger == nil {
		t.Fatal("logx.New returned nil")
	}
	d := &Deps{AgyBin: "/definitely/not/agy", KiroBin: "/definitely/not/kiro", Logger: logger}
	h := handlerByName(t, d, "delegate_agy")

	call(t, h, map[string]any{
		"prompt":          "halo",
		"model":           "claude-opus-5-5-medium",
		"cwd":             t.TempDir(),
		"allow_expensive": true,
	})
	call(t, h, map[string]any{
		"prompt": "halo",
		"model":  "carbon",
		"cwd":    t.TempDir(),
	})

	b, err := os.ReadFile(filepath.Join(stateDir, "delegations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 log lines, got %d: %s", len(lines), b)
	}
	if !strings.Contains(lines[0], `"expensive":true`) {
		t.Errorf("last-resort entry missing expensive flag: %s", lines[0])
	}
	if strings.Contains(lines[1], `"expensive"`) {
		t.Errorf("normal entry should omit the expensive field: %s", lines[1])
	}
}

func TestDelegateAgyMCPServersWithoutConfig(t *testing.T) {
	d := &Deps{AgyBin: "/definitely/not/agy", KiroBin: "/definitely/not/kiro"}
	h := handlerByName(t, d, "delegate_agy")
	res := call(t, h, map[string]any{
		"prompt":      "halo",
		"model":       "carbon",
		"cwd":         t.TempDir(),
		"mcp_servers": []string{"dummy"},
	})
	if !res.IsError || !strings.Contains(res.Text, "no config allowlist") {
		t.Fatalf("expected no-config-allowlist error, got %+v", res)
	}
}
