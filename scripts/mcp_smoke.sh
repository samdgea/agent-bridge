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

echo "SMOKE OK"
