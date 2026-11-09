#!/usr/bin/env bash
#
# driver.sh — build, launch, and drive onexai locally.
#
# Everything here runs on the host OS (no container, no xvfb): the CLI is a
# plain binary, the agent apiserver is an HTTP server, and the MCP server is
# the CLI exposing itself over Streamable HTTP.
#
# State (pid files, logs, per-instance skills dir) lives in $ONEXAI_RUN_STATE
# (default /tmp/onexai-run). Ports are overridable: AGENT_PORT (19181),
# MCP_PORT (18090).

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../../.." && pwd)"
STATE="${ONEXAI_RUN_STATE:-/tmp/onexai-run}"
AGENT_PORT="${AGENT_PORT:-19181}"
MCP_PORT="${MCP_PORT:-18090}"
SECURE_AGENT_PORT="${SECURE_AGENT_PORT:-}"  # set only if the config enables HTTPS
AGENT_CONFIG="${ONEXAI_AGENT_CONFIG:-$HOME/.onexai/oai-agent-apiserver.yaml}"

AGENT_BIN="$STATE/bin/oai-agent-apiserver"
CLI_BIN="$STATE/bin/onexai"

mkdir -p "$STATE/bin" "$STATE/skills"

# Pid and log files are per port, so an instance started with AGENT_PORT=19183
# does not clobber the records of the default one.
AGENT_PID="$STATE/agent-$AGENT_PORT.pid"
AGENT_LOG="$STATE/agent-$AGENT_PORT.log"
MCP_PID="$STATE/mcp-$MCP_PORT.pid"
MCP_LOG="$STATE/mcp-$MCP_PORT.log"

die() { printf 'error: %s\n' "$*" >&2; exit 1; }
log() { printf '%s\n' "$*"; }

# ── build ────────────────────────────────────────────────────────────────────

cmd_build() {
  local bins=("$@")
  if [ ${#bins[@]} -eq 0 ]; then
    bins=(onexai oai-agent-apiserver)
  fi
  ( cd "$REPO_ROOT" && make build BINS="${bins[*]}" )
  for b in "${bins[@]}"; do
    # Copy then rename. Copying straight over a binary that is currently
    # running leaves macOS with a modified inode it refuses to exec again
    # ("Killed: 9") even though the bytes are identical; rename gives the
    # next launch a fresh inode and leaves the running process on the old one.
    cp "$REPO_ROOT/_output/platforms/$(go env GOOS)/$(go env GOARCH)/$b" "$STATE/bin/.$b.tmp"
    chmod +x "$STATE/bin/.$b.tmp"
    mv -f "$STATE/bin/.$b.tmp" "$STATE/bin/$b"
  done
  log "binaries: $STATE/bin"
}

need_bin() {
  [ -x "$1" ] || die "$1 missing — run: $0 build"
}

# ── agent apiserver ──────────────────────────────────────────────────────────

agent_base() { printf 'http://127.0.0.1:%s' "$AGENT_PORT"; }

agent_alive() { curl -sf -m 2 "$(agent_base)/healthz" >/dev/null 2>&1; }

cmd_agent_up() {
  need_bin "$AGENT_BIN"
  [ -f "$AGENT_CONFIG" ] || die "config not found: $AGENT_CONFIG (override with ONEXAI_AGENT_CONFIG)"

  if agent_alive; then
    log "agent apiserver already answering on $(agent_base)"
    return 0
  fi
  if lsof -nP -iTCP:"$AGENT_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
    die "port $AGENT_PORT is taken by another process — set AGENT_PORT to a free port"
  fi

  local args=(
    --config "$AGENT_CONFIG"
    --insecure.addr ":${AGENT_PORT}"
    # Local development only: /v1 otherwise answers 401 "missing required auth
    # headers" because every request must carry AK/SK signature headers.
    --auth.bypass-aksk
    # A private skills checkout per instance, so two instances never share one.
    --agent.skills-dir "$STATE/skills"
  )
  if [ -n "$SECURE_AGENT_PORT" ]; then
    args+=(--secure.addr ":${SECURE_AGENT_PORT}")
  fi

  : > "$AGENT_LOG"
  "$AGENT_BIN" "${args[@]}" >>"$AGENT_LOG" 2>&1 &
  echo $! > "$AGENT_PID"

  # Startup connects to PostgreSQL before it listens; ~15s is normal, so the
  # wait is a poll, not a sleep.
  local i
  for i in $(seq 1 90); do
    if agent_alive; then
      log "agent apiserver ready on $(agent_base) (pid $(cat "$AGENT_PID"), log $AGENT_LOG)"
      return 0
    fi
    if ! kill -0 "$(cat "$AGENT_PID")" 2>/dev/null; then
      tail -5 "$AGENT_LOG" >&2
      die "agent apiserver exited during startup (see $AGENT_LOG)"
    fi
    sleep 1
  done
  tail -5 "$AGENT_LOG" >&2
  die "agent apiserver did not become ready in 90s (see $AGENT_LOG)"
}

cmd_agent_down() {
  local pidf="$AGENT_PID"
  if [ -f "$pidf" ] && kill -0 "$(cat "$pidf")" 2>/dev/null; then
    kill "$(cat "$pidf")" && log "stopped agent apiserver (pid $(cat "$pidf"))"
  else
    log "agent apiserver not running (no live pid in $pidf)"
  fi
  rm -f "$pidf"
}

cmd_agent_status() {
  if agent_alive; then
    log "up: $(agent_base)  healthz=$(curl -s "$(agent_base)/healthz")"
    log "    /v1/skills -> $(curl -s -o /dev/null -w '%{http_code}' "$(agent_base)/v1/skills")"
  else
    log "down: nothing answering on $(agent_base)"
  fi
}

# ask "prompt" [sessionId] — one OpenAI-compatible turn, prints the answer.
cmd_ask() {
  local prompt="${1:?usage: ask \"prompt\" [session]}"
  local session="${2:-driver-$(date +%s)}"
  local body
  body=$(python3 -I -c 'import json,sys
print(json.dumps({"agent":"default","messages":[{"role":"user","content":sys.argv[1]}],"stream":False,"sessionID":sys.argv[2]}))' "$prompt" "$session")
  curl -s -m 180 -X POST "$(agent_base)/v1/chat/completions" \
    -H 'Content-Type: application/json' -d "$body" \
  | python3 -I -c 'import json,sys
raw=sys.stdin.read()
try:
    d=json.loads(raw)
except Exception:
    sys.exit("non-JSON response: "+raw[:400])
if "choices" not in d:
    sys.exit("request failed: "+raw[:400])
print(d["choices"][0]["message"]["content"])'
}

# skill-smoke — full CRUD against /v1/skills, asserting every step.
cmd_skill_smoke() {
  local name="driver-smoke-$(date +%s)"
  local base; base="$(agent_base)"
  local code

  # The body is built by python3 rather than hand-escaped: params is itself a
  # JSON string, and getting two levels of quotes right in shell is not worth it.
  python3 -I -c 'import json,sys
name=sys.argv[1]
params=json.dumps({"repo_url":"https://github.com/feizaonet/probe","branch":"main"})
print(json.dumps({"skill":{"name":name,"displayName":"driver smoke","status":"enabled",
  "description":"driver smoke","provider":"github","params":params,
  "cacheTtlSeconds":60,"asCmd":"Yes","workspace":"driver","mode":"hosted",
  "tags":["driver"]}}))' "$name" > "$STATE/skill.json"

  create() {
    curl -s -o "$STATE/create.json" -w '%{http_code}' -X POST "$base/v1/skills" \
      -H 'Content-Type: application/json' --data-binary "@$STATE/skill.json"
  }

  code=$(create)
  # A stale id sequence (rows seeded by hand) makes the first insert collide
  # with skill_pkey even though the name is new; nextval advances on the failed
  # attempt, so one retry succeeds.
  if grep -q 'skill_pkey' "$STATE/create.json" 2>/dev/null; then
    log "retrying create (stale agent.skill id sequence)"
    code=$(create)
  fi
  [ "$code" = 200 ] || die "create failed ($code): $(cat "$STATE/create.json")"

  curl -sf "$base/v1/skills/$name" > "$STATE/get.json" || die "get failed"
  grep -q "$name" "$STATE/get.json" || die "get did not return $name"

  code=$(curl -s -o "$STATE/update.json" -w '%{http_code}' -X PUT "$base/v1/skills/$name" \
    -H 'Content-Type: application/json' \
    -d "{\"skill\":{\"name\":\"$name\",\"status\":\"enabled\",\"displayName\":\"driver smoke v2\",\"provider\":\"github\",\"params\":\"{}\",\"mode\":\"hosted\"}}")
  [ "$code" = 200 ] || die "update failed ($code): $(cat "$STATE/update.json")"
  grep -q 'driver smoke v2' "$STATE/update.json" || die "update did not stick"

  code=$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$base/v1/skills/$name")
  [ "$code" = 200 ] || die "delete failed ($code)"
  code=$(curl -s -o /dev/null -w '%{http_code}' "$base/v1/skills/$name")
  [ "$code" = 404 ] || die "skill still present after delete (got $code)"

  log "skill CRUD ok: create/get/update/delete $name"
}

# ── onexai MCP server ────────────────────────────────────────────────────────

mcp_url() { printf 'http://127.0.0.1:%s/mcp' "$MCP_PORT"; }

mcp_session() {
  # $1 = request body (initialize). Header file is written to $STATE/mcp.hdr.
  curl -s -D "$STATE/mcp.hdr" -X POST "$(mcp_url)" \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -d "$1" | sed 's/^data: //'
}

cmd_mcp_up() {
  need_bin "$CLI_BIN"
  if lsof -nP -iTCP:"$MCP_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
    log "MCP server already listening on :$MCP_PORT"
    return 0
  fi
  : > "$MCP_LOG"
  "$CLI_BIN" mcp -t streamable-http --addr ":$MCP_PORT" --mcp-insecure >>"$MCP_LOG" 2>&1 &
  echo $! > "$MCP_PID"
  local i
  for i in $(seq 1 20); do
    if lsof -nP -iTCP:"$MCP_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
      log "MCP server ready on $(mcp_url) (pid $(cat "$MCP_PID"), log $MCP_LOG)"
      return 0
    fi
    sleep 0.5
  done
  die "MCP server did not start (see $MCP_LOG)"
}

cmd_mcp_down() {
  if [ -f "$MCP_PID" ] && kill -0 "$(cat "$MCP_PID")" 2>/dev/null; then
    kill "$(cat "$MCP_PID")" && log "stopped MCP server"
  else
    log "MCP server not running"
  fi
  rm -f "$MCP_PID"
}

# mcp-rpc <method> <params-json-as-body> — initialize, then one call, reusing
# the Mcp-Session-Id. Every call after initialize MUST carry that header.
mcp_rpc() {
  local body="$1"
  mcp_session '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"driver","version":"0"}}}' > "$STATE/mcp.init.json"
  local sid
  sid=$(grep -i '^Mcp-Session-Id' "$STATE/mcp.hdr" | tr -d '\r' | awk '{print $2}')
  [ -n "$sid" ] || die "no Mcp-Session-Id in initialize response"
  curl -s -X POST "$(mcp_url)" \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -H "Mcp-Session-Id: $sid" \
    -d "$body"
}

cmd_mcp_tools() {
  local body='{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'
  mcp_rpc "$body" | python3 -I -c 'import json,sys
d=json.load(sys.stdin)
tools=d["result"]["tools"]
print(f"{len(tools)} tools")
for t in tools:
    print("-", t["name"])'
}

# mcp-call <tool> [json-args] — prints the tool's text result.
cmd_mcp_call() {
  local tool="${1:?usage: mcp-call <tool> [json-args]}"
  local args="${2:-}"
  [ -n "$args" ] || args='{}'
  local body
  body=$(python3 -I -c 'import json,sys
print(json.dumps({"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":sys.argv[1],"arguments":json.loads(sys.argv[2])}}))' "$tool" "$args")
  mcp_rpc "$body" | python3 -I -c 'import json,sys
d=json.load(sys.stdin)
if "error" in d:
    sys.exit("mcp error: "+json.dumps(d["error"]))
for c in d["result"].get("content", []):
    if c.get("type") == "text":
        print(c["text"])'
}

# ── chat apiserver (probe only) ──────────────────────────────────────────────

cmd_chat_health() {
  local port="${CHAT_PORT:-9180}"
  local code
  code=$(curl -s -o /dev/null -m 3 -w '%{http_code}' "http://127.0.0.1:$port/healthz" || true)
  if [ "$code" = 200 ]; then
    log "chat apiserver up on :$port"
  else
    log "chat apiserver not answering on :$port (HTTP ${code:-000})"
    return 1
  fi
}

# ── CLI / tests ──────────────────────────────────────────────────────────────

cmd_cli() { need_bin "$CLI_BIN"; "$CLI_BIN" "$@"; }

cmd_test() {
  local pkg="${1:?usage: test ./internal/agent/model TestName}"
  local run="${2:?usage: test ./internal/agent/model TestName}"
  ( cd "$REPO_ROOT" && CGO_ENABLED=0 go test -count=1 -run "$run" -v "$pkg" )
}

# ── dispatch ─────────────────────────────────────────────────────────────────

usage() {
  cat <<EOF
usage: $0 <command> [args]

  build [BINS...]        make build (default: onexai oai-agent-apiserver)
  agent-up               start oai-agent-apiserver on :$AGENT_PORT (auth bypassed, local only)
  agent-status           healthz + /v1/skills status code
  agent-down             stop it
  ask "prompt" [session] one OpenAI-compatible turn, prints the answer
  skill-smoke            create/get/update/delete a throwaway skill via /v1/skills
  mcp-up                 start \`onexai mcp\` Streamable HTTP server on :$MCP_PORT
  mcp-tools              initialize + tools/list
  mcp-call <tool> [json] initialize + tools/call, prints text content
  mcp-down               stop it
  chat-health            probe a running oai-chat-apiserver (CHAT_PORT, default 9180)
  cli <args...>          run the onexai CLI
  test <pkg> <TestName>  CGO_ENABLED=0 go test -run ...
  smoke                  agent-up; then ask; then skill-smoke
EOF
}

cmd_smoke() {
  cmd_agent_up
  local answer
  answer=$(cmd_ask "只回复两个字：收到")
  log "ask -> $answer"
  [ "$answer" = "收到" ] || die "unexpected answer: $answer"
  cmd_skill_smoke
}

case "${1:-}" in
  build)        shift; cmd_build "$@" ;;
  agent-up)     cmd_agent_up ;;
  agent-status) cmd_agent_status ;;
  agent-down)   cmd_agent_down ;;
  ask)          shift; cmd_ask "$@" ;;
  skill-smoke)  cmd_skill_smoke ;;
  mcp-up)       cmd_mcp_up ;;
  mcp-tools)    cmd_mcp_tools ;;
  mcp-call)     shift; cmd_mcp_call "$@" ;;
  mcp-down)     cmd_mcp_down ;;
  chat-health)  cmd_chat_health ;;
  cli)          shift; cmd_cli "$@" ;;
  test)         shift; cmd_test "$@" ;;
  smoke)        cmd_smoke ;;
  *)            usage; exit 1 ;;
esac
