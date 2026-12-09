# Example kiro agent profiles

These are **starting-point examples** of kiro-cli agent profiles for
use with agent-bridge's `delegate_kiro` / `kiro_continue` `agent`
parameter:

```sh
# after installing a profile where kiro-cli looks for agents,
# the orchestrator can call:
delegate_kiro { "agent": "reviewer", "prompt": "...", "cwd": "..." }
# which makes the bridge spawn: kiro-cli chat ... --agent reviewer ...
```

| File | Role | Model | MCP servers |
|---|---|---|---|
| `reviewer.json` | Read-only code review, findings over edits | `claude-sonnet-5.5` | a GitHub MCP server (example) |
| `bulk-coder.json` | Mechanical bulk coding, no MCP | `qwen3-coder-next` | none |
| `researcher.json` | Read-only research & summaries | `claude-haiku-5.5` | a fetch MCP server (example) |

## Schema status

**Verified 2026-12-09** on a live kiro-cli 3.9.0 install: all three
example files pass `kiro-cli agent validate --path <file>` (exit 0,
silent on success). The field names used here (`name`, `description`,
`prompt`, `model`, `tools`, `allowedTools`, `mcpServers`,
`resources`) are accepted by the real validator.

Still worth knowing:

- Copy the profiles where your kiro-cli discovers agents (the global
  agent directory, or a workspace `.kiro/agents/` folder for
  project-local agents) and confirm with `kiro-cli agent list`.
- The MCP server entries inside the profiles (`github-mcp-server`,
  `mcp-server-fetch`) are illustrative: install/configure those
  servers the way kiro expects, or replace them with your own.
  Validation checks the profile schema, not whether those MCP
  servers exist on your machine.

The bridge side needs no schema knowledge: it only forwards the
profile **name** via `--agent`, and kiro-cli validates the profile.
