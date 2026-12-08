#!/bin/sh
# End-to-end MCP smoke test for agent-bridge.
#
# Builds the binary, points KIRO_BIN at the stub in testdata/stub/ and
# AGY_BIN at a nonexistent path, then drives the server over stdio with
# raw JSON-RPC and asserts on the responses:
#
#   1. initialize          -> serverInfo agent-bridge
#   2. tools/list          -> all four tools present
#   3. kiro_models         -> stub model list JSON
#   4. delegate_kiro       -> parsed stub text + session_id
#   5. kiro_continue       -> --resume-id forwarded to the stub
#   6. delegate_agy opus   -> cost guardrail rejection, no spawn
#   7. delegate_agy carbon -> clean spawn error (agy binary missing)
#   8. delegations.jsonl   -> ok + rejected entries were logged
#
# Phase 2 (v0.2) swaps AGY_BIN for the stub agy (testdata/stub/agy,
# a small python ACP speaker) and adds a bridge config allowlist:
#
#   9.  initialize         -> prompts capability advertised
#   10. prompts/list       -> the three bundled skills
#   11. prompts/get        -> code-review rendered, no frontmatter
#   12. delegate_kiro      -> --agent reviewer forwarded to the stub
#   13. delegate_agy       -> mcp_servers ["dummy"] resolved from the
#                             allowlist and forwarded in session/new
#                             (asserted on the stub's capture file)
#   14. delegate_agy       -> mcp_servers ["tidak-ada"] rejected by
#                             the allowlist; the stub is never spawned
#                             (no capture file)
#
# Usage: scripts/mcp_smoke.sh   (from anywhere; paths are repo-relative)
set -eu
cd "$(dirname "$0")/.."
ROOT="$(pwd)"
export PATH="/home/hatch/workspace/gosdk/go/bin:$PATH"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

go build -o "$TMP/agent-bridge" .

export KIRO_BIN="$ROOT/testdata/stub/kiro-cli"
export AGY_BIN="$TMP/definitely-not-agy"
export AGENT_BRIDGE_STATE_DIR="$TMP/state"
chmod +x "$KIRO_BIN"

{
    printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'
    printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
    printf '%s\n' '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
    printf '%s\n' '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"kiro_models","arguments":{}}}'
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_kiro\",\"arguments\":{\"prompt\":\"halo stub\",\"cwd\":\"$ROOT\"}}}"
    printf '%s\n' '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"kiro_continue","arguments":{"session_id":"sess-stub-123","prompt":"lanjutkan","cwd":"'"$ROOT"'"}}}'
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":6,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_agy\",\"arguments\":{\"prompt\":\"halo\",\"model\":\"opus\",\"cwd\":\"$ROOT\"}}}"
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":7,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_agy\",\"arguments\":{\"prompt\":\"halo\",\"model\":\"carbon\",\"cwd\":\"$ROOT\"}}}"
} | "$TMP/agent-bridge" > "$TMP/out.jsonl" 2> "$TMP/err.log"

fail() { echo "SMOKE FAIL: $1" >&2; echo "--- server output ---" >&2; cat "$TMP/out.jsonl" >&2; echo "--- server stderr ---" >&2; cat "$TMP/err.log" >&2; exit 1; }

grep -q '"name":"agent-bridge"' "$TMP/out.jsonl"        || fail "initialize did not return serverInfo"
grep -q '"name":"delegate_agy"' "$TMP/out.jsonl"         || fail "tools/list missing delegate_agy"
grep -q '"name":"delegate_kiro"' "$TMP/out.jsonl"        || fail "tools/list missing delegate_kiro"
grep -q '"name":"kiro_continue"' "$TMP/out.jsonl"        || fail "tools/list missing kiro_continue"
grep -q '"name":"kiro_models"' "$TMP/out.jsonl"          || fail "tools/list missing kiro_models"
grep -q 'claude-sonnet-5.5' "$TMP/out.jsonl"             || fail "kiro_models did not return stub models"
grep -q 'jawaban selesai' "$TMP/out.jsonl"               || fail "delegate_kiro did not return parsed stub text"
grep -q 'session_id=sess-stub-123' "$TMP/out.jsonl"      || fail "delegate_kiro did not surface session_id"
grep -q -- '--resume-id sess-stub-123' "$TMP/out.jsonl"  || fail "kiro_continue did not forward --resume-id"
grep -q 'cost guardrail' "$TMP/out.jsonl"                || fail "delegate_agy opus was not rejected by guardrail"
grep -q 'delegate_agy failed' "$TMP/out.jsonl"           || fail "delegate_agy with missing binary did not error cleanly"

LOG="$AGENT_BRIDGE_STATE_DIR/delegations.jsonl"
[ -f "$LOG" ]                                            || fail "delegations.jsonl was not written"
grep -q '"status":"ok"' "$LOG"                           || fail "no ok entry in delegations.jsonl"
grep -q '"status":"rejected"' "$LOG"                     || fail "no rejected entry in delegations.jsonl"

# ---------------- Phase 2 (v0.2): stub agy, allowlist, prompts ----------------

STUB_AGY="$ROOT/testdata/stub/agy"
chmod +x "$STUB_AGY"
CAPTURE="$TMP/agy-session-new.json"
BRIDGE_CONFIG="$TMP/bridge-config.json"
cat > "$BRIDGE_CONFIG" <<'EOF'
{"mcpServers":{"dummy":{"command":"/bin/echo","args":["halo"],"env":{"DUMMY_KEY":"dummy-value"}}}}
EOF

fail2() { echo "SMOKE FAIL (phase 2): $1" >&2; echo "--- server output ---" >&2; cat "$TMP/out2.jsonl" >&2; echo "--- server stderr ---" >&2; cat "$TMP/err2.log" >&2; echo "--- capture ---" >&2; cat "$CAPTURE" 2>/dev/null >&2; exit 1; }

rm -f "$CAPTURE"
{
    printf '%s\n' '{"jsonrpc":"2.0","id":101,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'
    printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
    printf '%s\n' '{"jsonrpc":"2.0","id":102,"method":"prompts/list"}'
    printf '%s\n' '{"jsonrpc":"2.0","id":103,"method":"prompts/get","params":{"name":"code-review","arguments":{"target":"internal/acp"}}}'
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":104,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_kiro\",\"arguments\":{\"prompt\":\"review ini\",\"cwd\":\"$ROOT\",\"agent\":\"reviewer\"}}}"
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":105,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_agy\",\"arguments\":{\"prompt\":\"halo agy\",\"model\":\"carbon\",\"cwd\":\"$ROOT\",\"mcp_servers\":[\"dummy\"]}}}"
} | AGY_BIN="$STUB_AGY" STUB_AGY_CAPTURE="$CAPTURE" AGENT_BRIDGE_CONFIG="$BRIDGE_CONFIG" AGENT_BRIDGE_SKILLS_DIR="$ROOT/skills" "$TMP/agent-bridge" > "$TMP/out2.jsonl" 2> "$TMP/err2.log"

grep -q '"prompts":{}' "$TMP/out2.jsonl"                 || fail2 "initialize did not advertise the prompts capability"
grep -q '"name":"code-review"' "$TMP/out2.jsonl"         || fail2 "prompts/list missing code-review"
grep -q '"name":"test-writer"' "$TMP/out2.jsonl"         || fail2 "prompts/list missing test-writer"
grep -q '"name":"bulk-refactor"' "$TMP/out2.jsonl"       || fail2 "prompts/list missing bulk-refactor"
grep -q 'Review the changes in internal/acp' "$TMP/out2.jsonl" || fail2 "prompts/get did not render code-review with arguments"
! grep -q 'name: code-review' "$TMP/out2.jsonl"          || fail2 "prompts/get leaked the skill frontmatter"
grep -q -- '--agent reviewer' "$TMP/out2.jsonl"          || fail2 "delegate_kiro did not forward --agent reviewer"
grep -q 'stub agy jawaban' "$TMP/out2.jsonl"             || fail2 "delegate_agy did not return the stub agy chunk text"
grep -q 'mcp_servers=dummy' "$TMP/out2.jsonl"            || fail2 "delegate_agy result header missing mcp_servers=dummy"
[ -f "$CAPTURE" ]                                        || fail2 "stub agy never received session/new (no capture file)"
grep -q '"dummy"' "$CAPTURE"                             || fail2 "session/new mcpServers missing the dummy server"
grep -q '/bin/echo' "$CAPTURE"                           || fail2 "session/new mcpServers missing the dummy command"
grep -q 'DUMMY_KEY' "$CAPTURE"                           || fail2 "session/new mcpServers missing the dummy env name"
grep -q 'dummy-value' "$CAPTURE"                         || fail2 "session/new mcpServers missing the dummy env value"
grep -q '"mcp_servers":\["dummy"\]' "$LOG"               || fail2 "delegations.jsonl does not record the forwarded server name"
! grep -q 'dummy-value' "$LOG"                           || fail2 "delegations.jsonl leaked an MCP env value"

# Unknown allowlist name: error, and the stub must never be spawned.
fail3() { echo "SMOKE FAIL (phase 2b): $1" >&2; echo "--- server output ---" >&2; cat "$TMP/out3.jsonl" >&2; echo "--- server stderr ---" >&2; cat "$TMP/err3.log" >&2; exit 1; }

rm -f "$CAPTURE"
{
    printf '%s\n' '{"jsonrpc":"2.0","id":201,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}'
    printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
    printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":202,\"method\":\"tools/call\",\"params\":{\"name\":\"delegate_agy\",\"arguments\":{\"prompt\":\"halo agy\",\"model\":\"carbon\",\"cwd\":\"$ROOT\",\"mcp_servers\":[\"tidak-ada\"]}}}"
} | AGY_BIN="$STUB_AGY" STUB_AGY_CAPTURE="$CAPTURE" AGENT_BRIDGE_CONFIG="$BRIDGE_CONFIG" AGENT_BRIDGE_SKILLS_DIR="$ROOT/skills" "$TMP/agent-bridge" > "$TMP/out3.jsonl" 2> "$TMP/err3.log"

grep -q 'allowlist' "$TMP/out3.jsonl"                    || fail3 "unknown mcp server was not rejected by the allowlist"
grep -q 'tidak-ada' "$TMP/out3.jsonl"                    || fail3 "allowlist error does not name the unknown server"
[ ! -f "$CAPTURE" ]                                      || fail3 "stub agy was spawned despite the allowlist rejection"

echo "SMOKE OK"
