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

## ⚠️ Schema caveat — read this first

The exact agent-profile schema of **kiro-cli 3.9.0 has not been
verified** against a live install by this project. These files use
the field names kiro documents for agent configs (`name`,
`description`, `prompt`, `model`, `tools`, `allowedTools`,
`mcpServers`, `resources`) as a conservative starting point, but
treat them as drafts to reconcile with your own kiro-cli:

- Run `kiro-cli agent --help` (and `kiro-cli agent create` /
  `kiro-cli agent list` if present) on your machine and compare the
  field names, the tool identifiers, and where profile files must
  live (typically a `.kiro/agents/` folder in the workspace or a
  user-level agents directory).
- Adjust the examples to whatever your kiro-cli reports, then copy
  them into that location.

The MCP server entries inside the profiles (`github-mcp-server`,
`mcp-server-fetch`) are illustrative too: install/configure those
servers the way kiro expects, or replace them with your own.

The bridge side needs no schema knowledge: it only forwards the
profile **name** via `--agent`, and kiro-cli validates the profile.
