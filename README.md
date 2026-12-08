# agent-bridge

A local **MCP server** (stdio, JSON-RPC 2.0) that lets an orchestrator —
Antigravity / Gemini — delegate work to **two worker pools** through one
door:

```
┌──────────────────────────── your Mac ────────────────────────────┐
│  Antigravity / agy                                               │
│  Gemini (Neon / Carbon — never Opus) = ORCHESTRATOR              │
│        │  MCP (stdio)                                            │
│        ▼                                                         │
│  agent-bridge  (Go, standard library only)                       │
│        ├── delegate_agy ──► `agy acp` over ACP                   │
│        │      Pool A: Gemini Neon / Carbon / Hydrogen            │
│        └── delegate_kiro ─► `kiro-cli chat` headless subprocess  │
│               Pool B: Claude / GPT / Grok / DeepSeek / GLM / …   │
└──────────────────────────────────────────────────────────────────┘
```

Design 2 from [PLAN.md](PLAN.md): one bridge, two backends, with the
cost guardrails enforced **in code**, not in prompt text.

## Tools

| Tool | What it does |
|---|---|
| `delegate_agy` | Spawns `agy acp --sandbox` in `cwd`, opens an ACP session with the requested model (`neon` \| `carbon` \| `hydrogen`, default `carbon`), sends the prompt, returns the final text + model + duration. Permission requests from the agent are rejected (same policy as agy-cli-wrapper). |
| `delegate_kiro` | Spawns `kiro-cli chat --no-interactive --output-format stream-json --model <id>`, parses the ACP event stream, returns the final text + session_id + duration. Restricted trust set by default (see below). |
| `kiro_continue` | Continues a kiro session via `--resume-id <session_id>`. Unknown ids are passed through; kiro validates them. |
| `kiro_models` | Returns `kiro-cli chat --list-models --format json`, cached in memory for the life of the process. |

## Cost guardrails (hard, in code)

Checked **before any process is spawned**, in `internal/guard`:

- `delegate_agy`: any model name containing `opus` (case-insensitive)
  is rejected — Opus is banned as too expensive.
- `delegate_kiro` / `kiro_continue`: the exact model `gpt-5.6-sol`
  (case-insensitive) is rejected — at 4.4x it is the most expensive
  model in the kiro account. Lookalikes (`gpt-5.6-solace`) are allowed:
  the match is exact.

Every delegation — success, guardrail rejection, or failure — is logged
as one JSON line to `<stateDir>/delegations.jsonl`. Only the first 120
characters of each prompt are recorded.

## Worker permissions (kiro)

Default `--trust-tools`: `fs_read,fs_write,grep,glob,code`. Shell
execution is only trusted when the caller passes `allow_shell=true`,
which adds the `execute_bash` tool (constant `kiro.ShellToolName`,
overridable via `AGENT_BRIDGE_KIRO_SHELL_TOOL`). Workers always run
inside a git repository, so their changes are reviewable via `git diff`.

## Configuration (environment variables)

| Variable | Default | Purpose |
|---|---|---|
| `AGY_BIN` | `agy` (PATH) | Path to the agy binary |
| `KIRO_BIN` | `kiro-cli` (PATH) | Path to the kiro-cli binary |
| `AGENT_BRIDGE_STATE_DIR` | `~/.local/share/agent-bridge` | Where `delegations.jsonl` is written |
| `AGY_MODEL_NEON` / `AGY_MODEL_CARBON` / `AGY_MODEL_HYDROGEN` | — | Pin the exact agy `modelId` for a codename |
| `AGENT_BRIDGE_KIRO_SHELL_TOOL` | `execute_bash` | Kiro tool name trusted when `allow_shell=true` |

### How agy codenames map to modelIds

`session/set_model` takes a modelId, not a codename. Resolution order:
env override → the live `agy models` list (exact match, else the single
entry containing the codename) → the codename itself, which agy then
validates. If delegation fails with a model error on your machine, run
`agy models`, find the real id, and pin it with the env vars above.

## Build

Requires Go (standard library only, no external dependencies):

```sh
go build ./...
go vet ./...
go test ./...
```

Cross-compile for macOS (what the owner runs):

```sh
GOOS=darwin GOARCH=arm64 go build -o dist/agent-bridge-darwin-arm64 .
GOOS=darwin GOARCH=amd64 go build -o dist/agent-bridge-darwin-amd64 .
```

## Install on the Mac

```sh
# Apple Silicon:
cp dist/agent-bridge-darwin-arm64 ~/.local/bin/agent-bridge
# Intel:
cp dist/agent-bridge-darwin-amd64 ~/.local/bin/agent-bridge
chmod +x ~/.local/bin/agent-bridge
```

Make sure `agy` is signed in (`agy` once, interactively) and `kiro-cli`
is signed in (`kiro-cli whoami`) — the bridge uses each tool's own
credentials and never handles tokens itself.

## Register in Antigravity (MCP)

Add the bridge to Antigravity's MCP configuration
(`mcp_config.json`; exact location varies by Antigravity version —
check its MCP settings panel):

```json
{
  "mcpServers": {
    "agent-bridge": {
      "command": "/Users/<you>/.local/bin/agent-bridge",
      "args": [],
      "env": {
        "AGY_BIN": "/Users/<you>/.local/bin/agy",
        "KIRO_BIN": "/Users/<you>/.local/bin/kiro-cli"
      }
    }
  }
}
```

Then give the orchestrator its routing rules: see
[ORCHESTRATOR-RULES.md](ORCHESTRATOR-RULES.md).

## Smoke test

```sh
scripts/mcp_smoke.sh
```

Builds the bridge, drives it over stdio with raw JSON-RPC against a
stub `kiro-cli` (`testdata/stub/kiro-cli`), and asserts: initialize,
tools/list, `kiro_models`, `delegate_kiro` (incl. session id),
`kiro_continue` (`--resume-id` forwarding), the Opus guardrail, clean
failure when the agy binary is missing, and the delegation log.

## Layout

```
main.go                 wiring: env config -> MCP server
internal/mcp/           minimal MCP-over-stdio server (JSON-RPC 2.0)
internal/tools/         the four tools; guardrails + logging applied here
internal/acp/           ACP client for `agy acp` (ported from
                        samdgea/agy-cli-wrapper v0.1.0) + model mapping
internal/agy/           delegate_agy backend (one agy process per call)
internal/kiro/          delegate_kiro backend: subprocess runner +
                        defensive stream-json (ACP event) parser
internal/guard/         cost guardrails (+ unit tests)
internal/logx/          delegations.jsonl audit log
scripts/mcp_smoke.sh    end-to-end smoke test
testdata/stub/          stub kiro-cli used by the smoke test
```

## Verification status

Verified in the build VM: MCP protocol end-to-end against the stub,
guardrails, kiro arg forwarding, the delegation log, and the ACP path
against the real `agy` binary up to its sign-in boundary
(`session/new` → `Authentication required`, surfaced cleanly — the VM's
agy is not signed in, and kiro-cli is not installed there).

**Not yet verified** (needs the owner's Mac, where both tools are
signed in): a live `delegate_agy` turn, a live `delegate_kiro` turn
against the real kiro stream-json schema, and Antigravity's MCP config
location/format for registration.
