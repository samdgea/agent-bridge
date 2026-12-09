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
| `delegate_agy` | Spawns `agy acp --sandbox` in `cwd`, opens an ACP session with the requested model (`neon` \| `carbon` \| `hydrogen`, default `carbon`), sends the prompt, returns the final text + model + duration. Permission requests from the agent are rejected (same policy as agy-cli-wrapper). Accepts `mcp_servers`: names of MCP servers to forward to the worker, resolved against the bridge config allowlist (see below). |
| `delegate_kiro` | Spawns `kiro-cli chat --no-interactive --output-format stream-json --model <id>`, parses the ACP event stream, returns the final text + session_id + duration. Restricted trust set by default (see below). Accepts `agent`: a kiro agent profile name, forwarded as `--agent <name>`. |
| `kiro_continue` | Continues a kiro session via `--resume-id <session_id>`. Unknown ids are passed through; kiro validates them. Also accepts `agent`. |
| `kiro_models` | Returns `kiro-cli chat --list-models --format json`, cached in memory for the life of the process. |

The server also advertises the MCP **prompts** capability: the
skills in the skills directory (see "Skills as MCP prompts") are
served via `prompts/list` / `prompts/get`.

## Cost guardrails (hard, in code)

Checked **before any process is spawned**, in `internal/guard`:

- `delegate_agy`: any model name containing `opus` (case-insensitive)
  is rejected — Opus is a **last resort** (research, planning, heavy
  reasoning), not an everyday model.
- `delegate_kiro` / `kiro_continue`: the exact model `gpt-5.6-sol`
  (case-insensitive) is rejected — at 4.4x it is the most expensive
  model in the kiro account. Lookalikes (`gpt-5.6-solace`) are allowed:
  the match is exact.

Both last-resort models can be unlocked for a single call with
`allow_expensive: true` — a deliberate per-call escape hatch for when
cheaper models genuinely cannot handle the task (policy refined
2026-12-09; see ORCHESTRATOR-RULES.md). The guardrail still fires in
code before anything spawns; the flag is never a default.

Every delegation — success, guardrail rejection, or failure — is logged
as one JSON line to `<stateDir>/delegations.jsonl`. Only the first 120
characters of each prompt are recorded. Kiro calls also record the
`agent` profile used; `delegate_agy` calls record the **names** of
any forwarded MCP servers — never their definitions or env values.
Calls made with `allow_expensive: true` are logged with
`"expensive": true` and their result header carries
`expensive=last-resort`, so last-resort usage is auditable.

## Worker permissions (kiro)

Default `--trust-tools`: `fs_read,fs_write,grep,glob,code`. Shell
execution is only trusted when the caller passes `allow_shell=true`,
which adds the `execute_bash` tool (constant `kiro.ShellToolName`,
overridable via `AGENT_BRIDGE_KIRO_SHELL_TOOL`). Workers always run
inside a git repository, so their changes are reviewable via `git diff`.

## Per-role workers: agent profiles, forwarded MCP, skills (v0.2)

Each layer keeps its own responsibilities:

- The **orchestrator** plans and reviews (see ORCHESTRATOR-RULES.md).
- **kiro workers** run under **agent profiles**: a profile pins the
  worker's own prompt, model, tools and MCP servers. Pass
  `agent: "<name>"` to `delegate_kiro` / `kiro_continue`; the bridge
  forwards `--agent <name>` and kiro-cli loads the profile.
- **agy workers** receive **MCP servers forwarded by the bridge**
  over ACP (`session/new` `mcpServers`), chosen per delegation from
  an owner-controlled allowlist.
- **Skills** are shared instruction packs served by the bridge as
  MCP prompts, so one definition can be attached to a delegation to
  either pool.

### Kiro agent profiles

Examples live in [`examples/kiro-agents/`](examples/kiro-agents/):
`reviewer` (read-only review, GitHub MCP), `bulk-coder` (cheap bulk
coding, no MCP), `researcher` (read-only research, fetch MCP).

> ✅ Verified 2026-12-09: all three examples pass
> `kiro-cli agent validate --path <file>` on a live kiro-cli 3.9.0
> install. Copy them where your kiro-cli loads profiles from and
> confirm with `kiro-cli agent list`. See
> `examples/kiro-agents/README.md`.

### Forwarding MCP servers to agy workers (allowlist)

`delegate_agy` accepts `mcp_servers: ["name", ...]`. Names are
resolved against the **bridge config** — the only place server
definitions may live:

```json
// ~/.config/agent-bridge/config.json  (or $AGENT_BRIDGE_CONFIG)
{
  "mcpServers": {
    "github": {
      "command": "github-mcp-server",
      "args": ["stdio"],
      "env": { "GITHUB_TOKEN": "..." }
    }
  }
}
```

The resolved definitions are sent in the ACP `session/new` request
in ACP shape (`env` becomes an array of `{"name", "value"}` pairs).

Security invariant, enforced in code and covered by tests: **a name
that is not in the config is an error before anything is spawned** —
the orchestrator cannot inject an arbitrary MCP server (i.e. an
arbitrary command) into a worker session. With no config file, the
allowlist is empty and nothing is ever forwarded (the v0.1
behavior). A config that fails to parse also fails closed (empty
allowlist) with a warning on stderr. The delegation log records only
the forwarded servers' **names**, never their env values.

### Skills as MCP prompts

A skill is a Markdown file with a small frontmatter header:

```markdown
---
name: code-review
description: Review kode fokus bug & keamanan
pool: kiro
model: claude-sonnet-5.5
---
Review the changes in {{target}} ...
```

`pool` / `model` are advisory routing hints: `prompts/get` prepends
them as a header line so the orchestrator can route accordingly.
`{{placeholders}}` in the body become prompt arguments and are
substituted from `prompts/get` arguments. Files without frontmatter
still work (named after the file). Three examples ship in
[`skills/`](skills/): `code-review`, `test-writer`, `bulk-refactor`.

Skills directory resolution: `$AGENT_BRIDGE_SKILLS_DIR`, else a
`skills/` folder next to the binary when one exists, else
`~/.config/agent-bridge/skills/`.

## Configuration (environment variables)

| Variable | Default | Purpose |
|---|---|---|
| `AGY_BIN` | `agy` (PATH) | Path to the agy binary |
| `KIRO_BIN` | `kiro-cli` (PATH) | Path to the kiro-cli binary |
| `AGENT_BRIDGE_STATE_DIR` | `~/.local/share/agent-bridge` | Where `delegations.jsonl` is written |
| `AGENT_BRIDGE_CONFIG` | `~/.config/agent-bridge/config.json` | Bridge config: the MCP server allowlist for `delegate_agy` |
| `AGENT_BRIDGE_SKILLS_DIR` | `skills/` next to the binary, else `~/.config/agent-bridge/skills` | Skills served as MCP prompts |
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
Phase 2 swaps in a stub `agy` (`testdata/stub/agy`, a small python
ACP speaker) and asserts the v0.2 surface: the prompts capability,
`prompts/list` / `prompts/get` over the bundled skills, `--agent`
forwarding, `mcp_servers` allowlist resolution into the captured
`session/new` params, and allowlist rejection without a spawn.

## Layout

```
main.go                 wiring: env config -> MCP server
internal/mcp/           minimal MCP-over-stdio server (JSON-RPC 2.0),
                        tools + prompts
internal/tools/         the four tools; guardrails + logging applied here
internal/acp/           ACP client for `agy acp` (ported from
                        samdgea/agy-cli-wrapper v0.1.0) + model mapping
internal/agy/           delegate_agy backend (one agy process per call)
internal/kiro/          delegate_kiro backend: subprocess runner +
                        defensive stream-json (ACP event) parser
internal/guard/         cost guardrails (+ unit tests)
internal/config/        bridge config: MCP server allowlist (+ tests)
internal/skills/        skill files -> MCP prompts (+ tests)
internal/logx/          delegations.jsonl audit log
skills/                 bundled example skills (code-review, ...)
examples/kiro-agents/   example kiro agent profiles (see caveat there)
scripts/mcp_smoke.sh    end-to-end smoke test (two phases)
testdata/stub/          stub kiro-cli + stub agy used by the smoke test
```

## Verification status

Verified in the build VM: MCP protocol end-to-end against the
stubs, guardrails, kiro arg forwarding (incl. `--agent`), the
delegation log, the full ACP delegation path against the stub agy
(incl. forwarded `mcpServers` in `session/new`), the allowlist
rejection path, prompts/list + prompts/get, and the ACP path against
the real `agy` binary up to its sign-in boundary (`session/new` →
`Authentication required`, surfaced cleanly — the VM's agy is not
signed in, and kiro-cli is not installed there).

**Not yet verified** (needs the owner's Mac, where both tools are
signed in): a live `delegate_agy` turn, a live `delegate_kiro` turn
against the real kiro stream-json schema, Antigravity's MCP config
location/format for registration, the exact kiro agent-profile
schema, whether agy 1.5.10 accepts client-supplied `mcpServers` as
expected, and whether Antigravity surfaces prompts from a custom
MCP server.
