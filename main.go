// agent-bridge is a local MCP server (stdio) that lets an
// orchestrator (Antigravity / Gemini) delegate work to two worker
// pools:
//
//   - delegate_agy: Antigravity CLI workers over ACP (Neon/Carbon/Hydrogen)
//   - delegate_kiro / kiro_continue / kiro_models: kiro-cli workers
//
// Cost guardrails are enforced in code: agy Opus models and the kiro
// model gpt-5.6-sol are last-resort only — rejected before any
// process is spawned unless the call sets allow_expensive=true.
//
// Configuration (environment):
//
//	AGY_BIN                 path to the agy binary (default: "agy" from PATH)
//	KIRO_BIN                path to the kiro-cli binary (default: "kiro-cli")
//	AGENT_BRIDGE_STATE_DIR  delegation log directory
//	                        (default: ~/.local/share/agent-bridge)
//	AGENT_BRIDGE_CONFIG     bridge config file: the MCP server allowlist
//	                        for delegate_agy (default:
//	                        ~/.config/agent-bridge/config.json)
//	AGENT_BRIDGE_SKILLS_DIR skills directory served as MCP prompts
//	                        (default: skills/ next to the binary, else
//	                        ~/.config/agent-bridge/skills)
//	AGY_MODEL_NEON / AGY_MODEL_CARBON / AGY_MODEL_HYDROGEN
//	                        pin exact agy modelIds for the codenames
//
// stdout is the MCP transport: nothing but protocol messages may be
// written there. All diagnostics go to stderr.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/samdgea/agent-bridge/internal/config"
	"github.com/samdgea/agent-bridge/internal/kiro"
	"github.com/samdgea/agent-bridge/internal/logx"
	"github.com/samdgea/agent-bridge/internal/mcp"
	"github.com/samdgea/agent-bridge/internal/skills"
	"github.com/samdgea/agent-bridge/internal/tools"
)

// version is stamped at release time via -ldflags "-X main.version=<semver>".
var version = "0.2.3-dev"

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println("agent-bridge", version)
		return
	}
	// Bridge config: the MCP server allowlist for delegate_agy. A
	// config that fails to load must fail closed (empty allowlist),
	// never open: warn on stderr and continue with no servers.
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "agent-bridge: config: %v (continuing with an empty MCP allowlist)\n", err)
		cfg, _ = config.LoadEmpty()
	}

	skillsDir := skills.DefaultDir()
	store, err := skills.Load(skillsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "agent-bridge: skills: %v (continuing with no skills)\n", err)
		store = skills.Empty()
	}

	deps := &tools.Deps{
		AgyBin:  envOr("AGY_BIN", "agy"),
		KiroBin: envOr("KIRO_BIN", "kiro-cli"),
		Logger:  logx.New(logx.StateDir()),
		Config:  cfg,
	}
	deps.Models = &kiro.ModelLister{Bin: deps.KiroBin}

	srv := mcp.New("agent-bridge", version, tools.All(deps))
	srv.SetPrompts(skills.PromptProvider{Store: store})
	fmt.Fprintf(os.Stderr, "agent-bridge %s ready (agy=%s, kiro=%s, state=%s, mcp_allowlist=%v, skills=%d from %s)\n",
		version, deps.AgyBin, deps.KiroBin, logx.StateDir(), cfg.Names(), store.Len(), skillsDir)
	if err := srv.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "agent-bridge: serve: %v\n", err)
		os.Exit(1)
	}
}
