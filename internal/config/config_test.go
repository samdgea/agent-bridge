package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samdgea/agent-bridge/internal/acp"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_BRIDGE_CONFIG", p)
	return p
}

func TestLoadMissingFileIsEmptyAllowlist(t *testing.T) {
	t.Setenv("AGENT_BRIDGE_CONFIG", filepath.Join(t.TempDir(), "nope.json"))
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Names()) != 0 {
		t.Fatalf("expected empty allowlist, got %v", cfg.Names())
	}
	if _, err := cfg.Resolve([]string{"anything"}); err == nil {
		t.Fatal("Resolve on empty allowlist must fail")
	}
}

func TestResolveKnownAndUnknownNames(t *testing.T) {
	writeConfig(t, `{"mcpServers":{"dummy":{"command":"/bin/echo","args":["hi"],"env":{"B":"2","A":"1"}}}}`)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, err := cfg.Resolve([]string{"dummy"})
	if err != nil {
		t.Fatalf("Resolve known: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 server, got %d", len(got))
	}
	want := acp.MCPServer{
		Name:    "dummy",
		Command: "/bin/echo",
		Args:    []string{"hi"},
		Env:     []acp.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}},
	}
	if got[0].Name != want.Name || got[0].Command != want.Command ||
		len(got[0].Args) != 1 || got[0].Args[0] != "hi" ||
		len(got[0].Env) != 2 || got[0].Env[0] != want.Env[0] || got[0].Env[1] != want.Env[1] {
		t.Fatalf("resolved server mismatch: %+v", got[0])
	}
	// Unknown name: hard error, and the known prefix must not leak
	// through as a partial resolution.
	if _, err := cfg.Resolve([]string{"dummy", "tidak-ada"}); err == nil {
		t.Fatal("Resolve with unknown name must fail")
	} else if !strings.Contains(err.Error(), `"tidak-ada"`) || !strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("error should name the server and the allowlist: %v", err)
	}
}

func TestEnvArraySortedAndEmpty(t *testing.T) {
	if got := EnvArray(nil); got == nil || len(got) != 0 {
		t.Fatalf("EnvArray(nil) = %v, want empty non-nil slice", got)
	}
	got := EnvArray(map[string]string{"Z": "z", "A": "a", "M": "m"})
	if len(got) != 3 || got[0].Name != "A" || got[1].Name != "M" || got[2].Name != "Z" {
		t.Fatalf("EnvArray not sorted: %+v", got)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	writeConfig(t, `{not json`)
	if _, err := Load(); err == nil {
		t.Fatal("Load of invalid JSON must fail")
	}
}
