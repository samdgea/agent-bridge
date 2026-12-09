// Package tools wires agent-bridge's four MCP tools to their
// backends, applying the cost guardrails and delegation logging
// uniformly.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/samdgea/agent-bridge/internal/acp"
	"github.com/samdgea/agent-bridge/internal/agy"
	"github.com/samdgea/agent-bridge/internal/config"
	"github.com/samdgea/agent-bridge/internal/guard"
	"github.com/samdgea/agent-bridge/internal/kiro"
	"github.com/samdgea/agent-bridge/internal/logx"
	"github.com/samdgea/agent-bridge/internal/mcp"
)

// Defaults.
const (
	DefaultAgyModel  = "carbon"
	DefaultKiroModel = "claude-sonnet-5.5"
	DefaultTimeout   = 900 * time.Second
)

// Deps carries everything the tool handlers need.
type Deps struct {
	AgyBin  string
	KiroBin string
	Logger  *logx.Logger
	Models  *kiro.ModelLister
	// Config is the bridge config carrying the MCP server allowlist
	// for delegate_agy. Nil means an empty allowlist: no MCP server
	// can be forwarded.
	Config *config.Config
}

// All returns the MCP tool set in tools/list order.
func All(d *Deps) []mcp.Tool {
	return []mcp.Tool{
		{
			Def: mcp.ToolDef{
				Name:        "delegate_agy",
				Description: "Delegate a task to an Antigravity (agy) worker via ACP. The worker runs `agy acp --sandbox` in cwd with the chosen Gemini model (codename neon, carbon or hydrogen; default carbon). Opus models are rejected by a hard cost guardrail unless unlocked as a last resort via allow_expensive. Optionally forward MCP servers to the worker with mcp_servers: names only, resolved against the owner's allowlist in the bridge config — unknown names are rejected before anything spawns. Returns the worker's final text. Routing: carbon/hydrogen suit regular coding and general tasks; Claude Opus (claude-opus-5-5-*) only as last resort for research, planning and heavy reasoning, and only with allow_expensive.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"prompt": {"type": "string", "description": "The task for the worker."},
						"model": {"type": "string", "default": "carbon", "description": "Antigravity model: a codename (neon, carbon, hydrogen) or a full modelId such as claude-opus-5-5-medium. Opus modelIds are last-resort only and require allow_expensive=true."},
						"cwd": {"type": "string", "description": "Working directory (repository) the worker runs in."},
						"mcp_servers": {"type": "array", "items": {"type": "string"}, "description": "Names of MCP servers to forward to the worker. Must exist in the bridge config allowlist."},
						"allow_expensive": {"type": "boolean", "default": false, "description": "Last-resort escape hatch: set true ONLY when cheaper models cannot handle the task. Unlocks the banned expensive model for this one call (agy: Claude Opus; kiro: gpt-5.6-sol). Usage is logged."},
						"timeout_seconds": {"type": "integer", "default": 900}
					},
					"required": ["prompt", "cwd"]
				}`),
			},
			Handler: d.delegateAgy,
		},
		{
			Def: mcp.ToolDef{
				Name:        "delegate_kiro",
				Description: "Delegate a task to a kiro-cli worker (headless). model is a kiro model_id (default claude-sonnet-5.5 when no agent profile is given; with an agent profile and no explicit model, the profile's pinned model applies); gpt-5.6-sol is rejected by a hard cost guardrail unless unlocked as a last resort via allow_expensive. The worker gets a restricted tool set (fs_read, fs_write, grep, glob, code); set allow_shell=true only when the task truly needs shell execution. Optionally run the worker under a kiro agent profile (agent) so it uses that profile's own prompt, tools and MCP servers. Returns the worker's final text and its session_id (usable with kiro_continue). Routing: prefer cheap coding models (qwen3-coder-next, claude-haiku-5.5, minimax-m2.1/m2.5, deepseek-3.2; amazon-ergo for huge context); escalate to claude-sonnet-5.5 when hard; gpt-5.6-sol only as last resort with allow_expensive.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"prompt": {"type": "string", "description": "The task for the worker."},
						"model": {"type": "string", "description": "Kiro model_id; see kiro_models. Omit to use the default, or the agent profile's pinned model when agent is set."},
						"cwd": {"type": "string", "description": "Working directory (repository) the worker runs in."},
						"effort": {"type": "string", "enum": ["low", "medium", "high", "xhigh", "max"], "description": "Optional effort level."},
						"agent": {"type": "string", "description": "Optional kiro agent profile name (--agent), e.g. reviewer, bulk-coder, researcher."},
						"allow_shell": {"type": "boolean", "default": false, "description": "Also trust the shell/execute tool."},
						"allow_expensive": {"type": "boolean", "default": false, "description": "Last-resort escape hatch: set true ONLY when cheaper models cannot handle the task. Unlocks the banned expensive model for this one call (agy: Claude Opus; kiro: gpt-5.6-sol). Usage is logged."},
						"timeout_seconds": {"type": "integer", "default": 900}
					},
					"required": ["prompt", "cwd"]
				}`),
			},
			Handler: d.delegateKiro,
		},
		{
			Def: mcp.ToolDef{
				Name:        "kiro_continue",
				Description: "Continue an existing kiro-cli session (from a previous delegate_kiro) with a follow-up prompt, via --resume-id. The same cost guardrail applies to model, including the allow_expensive last-resort escape hatch.",
				InputSchema: json.RawMessage(`{
					"type": "object",
					"properties": {
						"session_id": {"type": "string", "description": "Session id returned by delegate_kiro."},
						"prompt": {"type": "string", "description": "The follow-up task."},
						"cwd": {"type": "string", "description": "Working directory the session runs in."},
						"model": {"type": "string", "description": "Optional kiro model_id override."},
						"agent": {"type": "string", "description": "Optional kiro agent profile name (--agent)."},
						"allow_expensive": {"type": "boolean", "default": false, "description": "Last-resort escape hatch: set true ONLY when cheaper models cannot handle the task. Unlocks the banned expensive model for this one call (agy: Claude Opus; kiro: gpt-5.6-sol). Usage is logged."},
						"timeout_seconds": {"type": "integer", "default": 900}
					},
					"required": ["session_id", "prompt", "cwd"]
				}`),
			},
			Handler: d.kiroContinue,
		},
		{
			Def: mcp.ToolDef{
				Name:        "kiro_models",
				Description: "List the models available to kiro-cli on this machine (kiro-cli chat --list-models --format json), cached for the life of the bridge process.",
				InputSchema: json.RawMessage(`{"type": "object", "properties": {}}`),
			},
			Handler: d.kiroModels,
		},
	}
}

// --- argument shapes ---

type agyArgs struct {
	Prompt         string   `json:"prompt"`
	Model          string   `json:"model"`
	CWD            string   `json:"cwd"`
	MCPServers     []string `json:"mcp_servers"`
	AllowExpensive bool     `json:"allow_expensive"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

type kiroArgs struct {
	Prompt         string `json:"prompt"`
	Model          string `json:"model"`
	CWD            string `json:"cwd"`
	Effort         string `json:"effort"`
	Agent          string `json:"agent"`
	AllowShell     bool   `json:"allow_shell"`
	AllowExpensive bool   `json:"allow_expensive"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type continueArgs struct {
	SessionID      string `json:"session_id"`
	Prompt         string `json:"prompt"`
	CWD            string `json:"cwd"`
	Model          string `json:"model"`
	Agent          string `json:"agent"`
	AllowExpensive bool   `json:"allow_expensive"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// resolveKiroModel applies the kiro model defaulting rule: an
// explicit model always wins; with no model and no agent profile the
// bridge default applies; with an agent profile and no explicit model
// the result stays empty so the runner omits --model and the
// profile's own pinned model decides.
func resolveKiroModel(model, agent string) string {
	if model != "" {
		return model
	}
	if agent != "" {
		return ""
	}
	return DefaultKiroModel
}

// modelLabel renders the effective model for headers and logs: an
// empty model means the agent profile's pinned model was used.
func modelLabel(model string) string {
	if model == "" {
		return "profile"
	}
	return model
}

func timeoutOrDefault(sec int) time.Duration {
	if sec <= 0 {
		return DefaultTimeout
	}
	return time.Duration(sec) * time.Second
}

func checkCWD(cwd string) error {
	if cwd == "" {
		return fmt.Errorf("cwd is required")
	}
	info, err := os.Stat(cwd)
	if err != nil {
		return fmt.Errorf("cwd %q: %w", cwd, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("cwd %q is not a directory", cwd)
	}
	return nil
}

// --- handlers ---

func (d *Deps) delegateAgy(ctx context.Context, raw json.RawMessage) mcp.CallResult {
	start := time.Now()
	var a agyArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return errRes("invalid arguments: " + err.Error())
	}
	if a.Model == "" {
		a.Model = DefaultAgyModel
	}
	entry := logx.Entry{Tool: "delegate_agy", Pool: "agy", Model: a.Model, CWD: a.CWD, Prompt: logx.Preview(a.Prompt), Expensive: a.AllowExpensive}
	defer func() {
		entry.DurationMS = time.Since(start).Milliseconds()
		d.Logger.Log(entry)
	}()
	if a.Prompt == "" {
		entry.Status, entry.Error = "error", "prompt is required"
		return errRes(entry.Error)
	}
	if err := guard.CheckAgyModel(a.Model, a.AllowExpensive); err != nil {
		entry.Status, entry.Error = "rejected", err.Error()
		return errRes(err.Error())
	}
	if err := checkCWD(a.CWD); err != nil {
		entry.Status, entry.Error = "error", err.Error()
		return errRes(err.Error())
	}
	// Resolve forwarded MCP servers against the allowlist BEFORE
	// spawning anything: an unknown name fails here, and only the
	// server names (never env values) go to the delegation log.
	entry.MCPServers = a.MCPServers
	var mcpServers []acp.MCPServer
	if len(a.MCPServers) > 0 {
		if d.Config == nil {
			entry.Status, entry.Error = "error", "mcp_servers requested but the bridge has no config allowlist"
			return errRes(entry.Error)
		}
		resolved, err := d.Config.Resolve(a.MCPServers)
		if err != nil {
			entry.Status, entry.Error = "error", err.Error()
			return errRes(err.Error())
		}
		mcpServers = resolved
	}
	res, err := agy.Delegate(ctx, d.AgyBin, agy.Request{
		Prompt:     a.Prompt,
		Model:      a.Model,
		CWD:        a.CWD,
		Timeout:    timeoutOrDefault(a.TimeoutSeconds),
		MCPServers: mcpServers,
	})
	if err != nil {
		entry.Status, entry.Error = "error", err.Error()
		return errRes("delegate_agy failed: " + err.Error())
	}
	entry.Status = "ok"
	header := fmt.Sprintf("[delegate_agy model=%s model_id=%s stop_reason=%s duration=%s",
		res.Model, res.ModelID, res.StopReason, res.Duration.Round(time.Millisecond))
	if len(a.MCPServers) > 0 {
		header += fmt.Sprintf(" mcp_servers=%s", strings.Join(a.MCPServers, ","))
	}
	if a.AllowExpensive {
		header += " expensive=last-resort"
	}
	header += "]"
	return mcp.CallResult{Text: header + "\n" + res.Text}
}

func (d *Deps) delegateKiro(ctx context.Context, raw json.RawMessage) mcp.CallResult {
	var a kiroArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return errRes("invalid arguments: " + err.Error())
	}
	a.Model = resolveKiroModel(a.Model, a.Agent)
	return d.runKiro(ctx, "delegate_kiro", "", a)
}

func (d *Deps) kiroContinue(ctx context.Context, raw json.RawMessage) mcp.CallResult {
	var a continueArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return errRes("invalid arguments: " + err.Error())
	}
	if a.SessionID == "" {
		return errRes("session_id is required")
	}
	return d.runKiro(ctx, "kiro_continue", a.SessionID, kiroArgs{
		Prompt:         a.Prompt,
		Model:          a.Model,
		CWD:            a.CWD,
		Agent:          a.Agent,
		AllowExpensive: a.AllowExpensive,
		TimeoutSeconds: a.TimeoutSeconds,
	})
}

func (d *Deps) runKiro(ctx context.Context, tool, resumeID string, a kiroArgs) mcp.CallResult {
	start := time.Now()
	a.Model = resolveKiroModel(a.Model, a.Agent)
	entry := logx.Entry{Tool: tool, Pool: "kiro", Model: modelLabel(a.Model), CWD: a.CWD, Prompt: logx.Preview(a.Prompt), Agent: a.Agent, Expensive: a.AllowExpensive}
	defer func() {
		entry.DurationMS = time.Since(start).Milliseconds()
		d.Logger.Log(entry)
	}()
	if a.Prompt == "" {
		entry.Status, entry.Error = "error", "prompt is required"
		return errRes(entry.Error)
	}
	// The guardrail only applies to a model the bridge actually
	// chose: an empty model defers to the agent profile's pinned
	// model, which is the owner's own configuration.
	if a.Model != "" {
		if err := guard.CheckKiroModel(a.Model, a.AllowExpensive); err != nil {
			entry.Status, entry.Error = "rejected", err.Error()
			return errRes(err.Error())
		}
	}
	if err := checkCWD(a.CWD); err != nil {
		entry.Status, entry.Error = "error", err.Error()
		return errRes(err.Error())
	}
	res, err := kiro.Run(ctx, d.KiroBin, kiro.Request{
		Prompt:     a.Prompt,
		Model:      a.Model,
		CWD:        a.CWD,
		Effort:     a.Effort,
		Agent:      a.Agent,
		AllowShell: a.AllowShell,
		ResumeID:   resumeID,
		Timeout:    timeoutOrDefault(a.TimeoutSeconds),
	})
	if err != nil && res == nil {
		entry.Status, entry.Error = "error", err.Error()
		return errRes(tool + " failed: " + err.Error())
	}
	entry.Status = "ok"
	header := fmt.Sprintf("[%s model=%s duration=%s", tool, modelLabel(res.Model), res.Duration.Round(time.Millisecond))
	if a.Agent != "" {
		header += " agent=" + a.Agent
	}
	if res.SessionID != "" {
		header += " session_id=" + res.SessionID
	}
	if len(res.ToolCalls) > 0 {
		header += fmt.Sprintf(" tool_calls=%d", len(res.ToolCalls))
	}
	if res.RawFallback {
		header += " note=unparsed_raw_stdout"
	}
	if a.AllowExpensive {
		header += " expensive=last-resort"
	}
	header += "]"
	text := header + "\n" + res.Text
	if err != nil {
		entry.Error = err.Error()
		text += "\n[warning: " + err.Error() + "]"
	}
	return mcp.CallResult{Text: text}
}

func (d *Deps) kiroModels(ctx context.Context, raw json.RawMessage) mcp.CallResult {
	start := time.Now()
	entry := logx.Entry{Tool: "kiro_models", Pool: "kiro", Model: "-"}
	defer func() {
		entry.DurationMS = time.Since(start).Milliseconds()
		d.Logger.Log(entry)
	}()
	out, err := d.Models.List(ctx)
	if err != nil {
		entry.Status, entry.Error = "error", err.Error()
		return errRes(err.Error())
	}
	entry.Status = "ok"
	return mcp.CallResult{Text: string(out)}
}

func errRes(msg string) mcp.CallResult {
	return mcp.CallResult{Text: msg, IsError: true}
}
