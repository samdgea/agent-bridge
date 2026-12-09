package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/samdgea/agent-bridge/internal/config"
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
