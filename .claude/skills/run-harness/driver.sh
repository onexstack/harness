#!/usr/bin/env bash
#
# driver.sh — build, drive, and test harness locally.
#
# Three surfaces, no containers and no external credentials required:
#
#   CLI    the `harness` binary (the only binary this repo builds)
#   MCP    `harness mcp` over stdio, Streamable HTTP, and SSE
#   E2E    `harness create <sub>` in an isolated directory, then protoc ->
#          go mod tidy -> go generate (wire) -> make build -> --help
#
# State (binaries, pid files, logs, reports, scratch projects) lives in
# $HARNESS_RUN_STATE (default /tmp/harness-run). Ports are overridable:
# MCP_PORT (18090). Transport: MCP_TRANSPORT (streamable-http).
#
# Every command exits non-zero on failure, so a caller can trust the exit code
# instead of scraping output.

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$HERE/../../.." && pwd)"
STATE="${HARNESS_RUN_STATE:-/tmp/harness-run}"

MCP_PORT="${MCP_PORT:-18090}"
MCP_TRANSPORT="${MCP_TRANSPORT:-streamable-http}"
MCP_TOKEN="${MCP_TOKEN:-${HARNESS_MCP_TOKEN:-}}"
MCP_TIMEOUT="${MCP_TIMEOUT:-120}"
# The server's cwd decides which project-scoped tools exist: `convention
# db-patterns`, for instance, is registered only when the cwd has
# .harness/conventions/db-patterns.yaml. Point it at the repo to see the full
# tool surface; keep it in $STATE when you want tool output confined.
MCP_WORKDIR="${MCP_WORKDIR:-$STATE/mcp-work}"

# Build cache: rebuild the template container only when asked. Names are the
# binaries in cmd/; this repo has exactly one.
TPL_GENERATE="${TPL_GENERATE:-0}"

# A key file in the environment wins over the binary's built-in development
# keys, and a stale one (the ~/.onexai -> ~/.harness rename left one behind on
# this machine) makes every template and RAG read fail with "cipher: message
# authentication failed". Driver-built binaries are not release builds, so the
# built-in keys are the correct source here. Set HARNESS_ASSET_KEYS_STRICT=1 to
# keep the environment's key file (e.g. when driving a release binary).
if [ "${HARNESS_ASSET_KEYS_STRICT:-0}" != 1 ]; then
  unset HARNESS_ASSET_KEYS
fi

CLI_BIN="$STATE/bin/harness"
REPORTS="$STATE/reports"
E2E_ROOT="$STATE/e2e"

mkdir -p "$STATE/bin" "$REPORTS" "$E2E_ROOT" "$STATE/mcp-work"

die()  { printf 'error: %s\n' "$*" >&2; exit 1; }
log()  { printf '%s\n' "$*"; }
note() { printf '  %s\n' "$*"; }

# timeout_cmd SECONDS cmd... — perl's alarm + exec gives a hard timeout on
# macOS, where coreutils' timeout(1) is not installed by default.
timeout_cmd() {
  local secs="$1"; shift
  perl -e 'alarm shift @ARGV; exec @ARGV or exit 127' "$secs" "$@"
}

cmd_goos_goarch() { go env GOOS GOARCH | tr '\n' '/' | sed 's:/$::'; }

# ── build ────────────────────────────────────────────────────────────────────

cmd_build() {
  local bins=("$@")
  [ ${#bins[@]} -gt 0 ] || bins=(harness)

  if [ "$TPL_GENERATE" = 1 ]; then
    log "regenerating the template container (TPL_GENERATE=1)"
    ( cd "$REPO_ROOT" && go generate ./internal/harness/tplgen/... )
  fi

  ( cd "$REPO_ROOT" && make build BINS="${bins[*]}" )

  local plat; plat="$(cmd_goos_goarch)"
  local b
  for b in "${bins[@]}"; do
    [ -x "$REPO_ROOT/_output/platforms/$plat/$b" ] \
      || die "build produced no $b under _output/platforms/$plat"
    # Copy then rename: copying over a binary that is currently running leaves
    # macOS with an inode it refuses to exec ("Killed: 9"), even when the bytes
    # are identical. Rename gives the next launch a fresh inode.
    cp "$REPO_ROOT/_output/platforms/$plat/$b" "$STATE/bin/.$b.tmp"
    chmod +x "$STATE/bin/.$b.tmp"
    mv -f "$STATE/bin/.$b.tmp" "$STATE/bin/$b"
  done
  log "binaries: $STATE/bin"
}

need_bin() { [ -x "$1" ] || die "$1 missing — run: $0 build"; }

# ── CLI passthrough ──────────────────────────────────────────────────────────

cmd_cli() { need_bin "$CLI_BIN"; "$CLI_BIN" "$@"; }

# help-matrix — walk the whole command tree and run `<cmd> --help` on each.
# This is the cheap tier: no network, no scaffolding, and it catches commands
# that were added without a working flag set or that panic on init.
cmd_help_matrix() {
  need_bin "$CLI_BIN"
  local report="$REPORTS/help-matrix-$(date +%Y%m%d%H%M%S).txt"
  : > "$report"
  local pass=0 fail=0
  # bash 3.2 treats "${empty[@]}" as an unbound variable under set -u, so the
  # root invocation is written as its own branch instead of an empty expansion.
  walk_help() {
    local depth="$1"; shift
    local -a path=("$@")
    local label="harness" out ok=1
    if [ ${#path[@]} -eq 0 ]; then
      out=$(timeout_cmd 20 "$CLI_BIN" --help 2>&1) || ok=0
    else
      label="harness ${path[*]}"
      out=$(timeout_cmd 20 "$CLI_BIN" "${path[@]}" --help 2>&1) || ok=0
    fi
    if [ "$ok" -eq 0 ]; then
      fail=$((fail + 1))
      printf 'FAIL  %s\n' "$label" | tee -a "$report"
      printf '%s\n' "$out" | sed 's/^/      /' | tee -a "$report"
      return 0
    fi
    pass=$((pass + 1))
    printf 'ok    %s\n' "$label" >> "$report"
    [ "$depth" -lt 3 ] || return 0

    # Ask cobra itself instead of scraping the grouped help headings ("Basic
    # Commands (Beginner):", "Available Commands:", ...). __complete prints
    # `name<TAB>description` and a trailing `:directive` line.
    local subs
    if [ ${#path[@]} -eq 0 ]; then
      subs=$(timeout_cmd 20 "$CLI_BIN" __complete "" 2>/dev/null | awk -F'\t' 'NF && $1 !~ /^[-:]/ && $1 != "help" {print $1}' || true)
    else
      subs=$(timeout_cmd 20 "$CLI_BIN" __complete "${path[@]}" "" 2>/dev/null | awk -F'\t' 'NF && $1 !~ /^[-:]/ && $1 != "help" {print $1}' || true)
    fi

    local s
    for s in $subs; do
      if [ ${#path[@]} -eq 0 ]; then
        walk_help $((depth + 1)) "$s"
      else
        walk_help $((depth + 1)) "${path[@]}" "$s"
      fi
    done
  }
  walk_help 0

  log "help matrix: $pass ok, $fail failed"
  log "report: $report"
  [ "$fail" -eq 0 ] || return 1
}

# ── MCP: server lifecycle ────────────────────────────────────────────────────

mcp_meta() { printf '%s/mcp-%s.meta' "$STATE" "$MCP_PORT"; }
mcp_pid()  { printf '%s/mcp-%s.pid' "$STATE" "$MCP_PORT"; }
mcp_log()  { printf '%s/mcp-%s.log' "$STATE" "$MCP_PORT"; }

mcp_effective_transport() {
  local meta; meta="$(mcp_meta)"
  if [ -f "$meta" ]; then head -1 "$meta"; else printf '%s' "$MCP_TRANSPORT"; fi
}

mcp_effective_workdir() {
  local meta; meta="$(mcp_meta)"
  if [ -f "$meta" ]; then sed -n 2p "$meta"; else printf '%s' "$MCP_WORKDIR"; fi
}

mcp_url() {
  if [ "$(mcp_effective_transport)" = "sse" ]; then
    printf 'http://127.0.0.1:%s/sse' "$MCP_PORT"
  else
    printf 'http://127.0.0.1:%s/mcp' "$MCP_PORT"
  fi
}

cmd_mcp_up() {
  local transport="$MCP_TRANSPORT" port="$MCP_PORT" token="$MCP_TOKEN" workdir="$MCP_WORKDIR"
  while [ $# -gt 0 ]; do
    case "$1" in
      --transport) transport="${2:?--transport needs a value}"; shift 2 ;;
      --port)      port="${2:?--port needs a value}"; shift 2 ;;
      --token)     token="${2:?--token needs a value}"; shift 2 ;;
      --workdir)   workdir="${2:?--workdir needs a value}"; shift 2 ;;
      *) die "mcp-up: unknown argument $1" ;;
    esac
  done
  MCP_PORT="$port"; MCP_TOKEN="$token"; MCP_TRANSPORT="$transport"; MCP_WORKDIR="$workdir"
  mkdir -p "$MCP_WORKDIR"
  need_bin "$CLI_BIN"

  case "$transport" in
    stdio) die "stdio has no listener — use: mcp-stdio-test" ;;
    sse|streamable-http) ;;
    *) die "unsupported transport $transport (stdio, sse, streamable-http)" ;;
  esac

  if lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
    log "MCP server already listening on :$port"
    return 0
  fi

  local -a args=(mcp -t "$transport" --addr ":$port" --workdir "$workdir")
  if [ -n "$token" ]; then
    args+=(--mcp-token "$token")
  else
    # Loopback only: the socket is the trust boundary here, and every tool
    # call can write files.
    args+=(--mcp-insecure)
  fi

  : > "$(mcp_log)"
  "$CLI_BIN" "${args[@]}" >>"$(mcp_log)" 2>&1 &
  echo $! > "$(mcp_pid)"
  printf '%s\n%s\n' "$transport" "$workdir" > "$(mcp_meta)"

  local i
  for i in $(seq 1 40); do
    if lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
      log "MCP $transport ready on $(mcp_url) (pid $(cat "$(mcp_pid)"), log $(mcp_log))"
      return 0
    fi
    if ! kill -0 "$(cat "$(mcp_pid)")" 2>/dev/null; then
      tail -5 "$(mcp_log)" >&2
      die "MCP server exited during startup (see $(mcp_log))"
    fi
    sleep 0.5
  done
  tail -5 "$(mcp_log)" >&2
  die "MCP server did not start in 20s (see $(mcp_log))"
}

cmd_mcp_status() {
  local port="$MCP_PORT"
  if lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
    log "up: :$port transport=$(mcp_effective_transport) workdir=$(mcp_effective_workdir) url=$(mcp_url)"
  else
    log "down: nothing listening on :$port"
    return 1
  fi
}

cmd_mcp_down() {
  local pidf; pidf="$(mcp_pid)"
  if [ -f "$pidf" ] && kill -0 "$(cat "$pidf")" 2>/dev/null; then
    kill "$(cat "$pidf")" && log "stopped MCP server (pid $(cat "$pidf"))"
  else
    local pid
    pid=$(lsof -nP -tiTCP:"$MCP_PORT" -sTCP:LISTEN 2>/dev/null | head -1 || true)
    if [ -n "${pid:-}" ]; then
      kill "$pid" && log "stopped the process that held :$MCP_PORT (pid $pid)"
    else
      log "MCP server not running"
    fi
  fi
  rm -f "$pidf" "$(mcp_meta)"
}

# ── MCP: JSON-RPC client (streamable-http) ───────────────────────────────────

# mcp_post BODY [SESSION] — writes the raw response to stdout, headers to
# $STATE/mcp.hdr. Handles both plain JSON and SSE-framed responses.
mcp_post() {
  local body="$1" sid="${2:-}"
  local -a args=(-s -m "$MCP_TIMEOUT"
    -D "$STATE/mcp.hdr"
    -X POST "$(mcp_url)"
    -H 'Content-Type: application/json'
    -H 'Accept: application/json, text/event-stream')
  [ -n "$MCP_TOKEN" ] && args+=(-H "Authorization: Bearer $MCP_TOKEN")
  [ -n "$sid" ] && args+=(-H "Mcp-Session-Id: $sid")
  curl "${args[@]}" -d "$body"
}

# mcp_parse — stdin: raw MCP response; stdout: the last JSON object, or a
# non-zero exit with the server's error on stderr. Both `data: {...}` frames
# and bare JSON are accepted.
mcp_parse() {
  python3 -I -c '
import json, sys
raw = sys.stdin.read()
objs = []
for line in raw.splitlines():
    line = line.strip()
    if line.startswith("data:"):
        line = line[5:].strip()
    if not line:
        continue
    try:
        objs.append(json.loads(line))
    except Exception:
        continue
if not objs:
    sys.stderr.write("non-JSON MCP response: " + raw[:500] + "\n")
    sys.exit(2)
for o in objs:
    if "error" in o and o["error"]:
        sys.stderr.write("mcp error: " + json.dumps(o["error"]) + "\n")
        sys.exit(3)
print(json.dumps(objs[-1]))
'
}

MCP_SID=""

mcp_initialize() {
  mcp_post '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"harness-driver","version":"1"}}}' \
    | mcp_parse >/dev/null
  MCP_SID=$(awk 'tolower($1)=="mcp-session-id:"{print $2}' "$STATE/mcp.hdr" 2>/dev/null | tr -d '\r' | tail -1 || true)
  if [ -n "$MCP_SID" ]; then
    mcp_post '{"jsonrpc":"2.0","method":"notifications/initialized"}' "$MCP_SID" >/dev/null 2>&1 || true
  fi
}

# mcp_rpc METHOD [PARAMS-JSON] — one call on a fresh session; prints the
# response object.
mcp_rpc() {
  local method="${1:?usage: mcp_rpc METHOD [PARAMS-JSON]}" params="${2:-}"
  [ -n "$params" ] || params='{}'
  local body
  body=$(python3 -I -c '
import json, sys
print(json.dumps({"jsonrpc": "2.0", "id": 2, "method": sys.argv[1],
                  "params": json.loads(sys.argv[2])}))' "$method" "$params")
  mcp_initialize
  mcp_post "$body" "${MCP_SID:-}" | mcp_parse
}

cmd_mcp_rpc() {
  [ $# -ge 1 ] || die "usage: mcp-rpc METHOD [PARAMS-JSON]"
  mcp_rpc "$@"
}

cmd_mcp_tools() {
  local mode="${1:-}"
  local resp; resp=$(mcp_rpc tools/list)
  printf '%s' "$resp" | python3 -I -c '
import json, sys
mode = sys.argv[1]
tools = json.load(sys.stdin)["result"]["tools"]
if mode == "--json":
    print(json.dumps(tools, indent=2, ensure_ascii=False))
elif mode == "--names":
    for t in tools:
        print(t["name"])
else:
    print(f"{len(tools)} tools")
    for t in tools:
        print("-", t["name"])' "$mode"
}

cmd_mcp_call() {
  local tool="${1:?usage: mcp-call <tool> [json-args]}"
  local args="${2:-}"
  [ -n "$args" ] || args='{}'
  local params
  params=$(python3 -I -c '
import json, sys
print(json.dumps({"name": sys.argv[1], "arguments": json.loads(sys.argv[2])}))' "$tool" "$args")
  local resp; resp=$(mcp_rpc tools/call "$params")
  printf '%s' "$resp" | python3 -I -c '
import json, sys
d = json.load(sys.stdin)
r = d.get("result", {})
texts = [c.get("text", "") for c in r.get("content", []) if c.get("type") == "text"]
out = "\n".join(texts)
if r.get("isError"):
    sys.stderr.write(out or "tool reported isError\n")
    sys.exit(1)
print(out)'
}

# ── MCP: contract suite ──────────────────────────────────────────────────────

PASS=0
FAIL=0
ok()  { PASS=$((PASS + 1)); log "  ok   $*"; }
bad() { FAIL=$((FAIL + 1)); log "  FAIL $*"; }

cmd_mcp_test() {
  need_bin "$CLI_BIN"
  local transport; transport="$(mcp_effective_transport)"
  if ! lsof -nP -iTCP:"$MCP_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
    # Auto-start from the repo so the project-scoped conventions register and
    # the inventory assertion covers the full tool surface.
    cmd_mcp_up --workdir "$REPO_ROOT"
  fi
  log "MCP contract suite against $(mcp_url) ($transport)"

  # SSE is a two-channel transport: a long-lived GET /sse stream carries
  # responses, while requests are POSTed to the /message?sessionId=... endpoint
  # that the stream advertises. Driving the whole suite through it needs a
  # concurrent reader, so this checks what curl can prove — the stream exists
  # and advertises an endpoint — and leaves JSON-RPC to streamable-http/stdio.
  if [ "$transport" = "sse" ]; then
    local body="$STATE/sse.probe" hdr="$STATE/sse.hdr"
    : > "$body"
    ( timeout_cmd 4 curl -sN -D "$hdr" "$(mcp_url)" > "$body" ) 2>/dev/null || true
    local endpoint
    endpoint=$(grep -o '/message?sessionId=[A-Za-z0-9._-]*' "$body" 2>/dev/null | head -1 || true)
    if grep -qi 'text/event-stream' "$hdr" 2>/dev/null && [ -n "$endpoint" ]; then
      ok "SSE stream + message endpoint ($endpoint)"
    else
      bad "SSE stream probe"
    fi

    local code
    code=$(curl -s -o /dev/null -w '%{http_code}' -m 5 "http://127.0.0.1:$MCP_PORT/healthz" || true)
    if [ "$code" = 404 ]; then ok "non-MCP path -> 404"; else bad "non-MCP path -> $code (want 404)"; fi

    if [ -n "$MCP_TOKEN" ]; then
      code=$(curl -s -o /dev/null -w '%{http_code}' -m 5 -H 'Accept: text/event-stream' "$(mcp_url)" || true)
      if [ "$code" = 401 ]; then ok "unauthenticated SSE request -> 401"; else bad "unauthenticated SSE request -> $code (want 401)"; fi
    fi

    log "mcp-test (sse): $PASS ok, $FAIL failed"
    [ "$FAIL" -eq 0 ]
    return
  fi

  # 1. initialize + tools/list
  local tools_json="$REPORTS/mcp-tools.json"
  if mcp_rpc tools/list > "$tools_json" 2>"$REPORTS/mcp-tools.err"; then
    ok "tools/list"
  else
    bad "tools/list: $(cat "$REPORTS/mcp-tools.err")"
    return 1
  fi

  # convention_db-patterns is project-scoped: it only exists when the server's
  # cwd carries the convention file. Expect it exactly when the workdir does.
  local want_db=0
  [ -f "$(mcp_effective_workdir)/.harness/conventions/db-patterns.yaml" ] && want_db=1

  local verdict
  verdict=$(python3 -I -c '
import json, sys
names = {t["name"] for t in json.load(open(sys.argv[1]))["result"]["tools"]}
want_db = sys.argv[2] == "1"
required = ["version", "options", "create", "create_webserver", "create_api",
            "create_quickstart", "convention_overview", "convention_check",
            # These three come from the embedded convention catalog. When the
            # asset container cannot be decrypted the server still starts, but
            # the catalog silently collapses to a handful of tools -- the
            # inventory check is what catches that.
            "convention_coding", "convention_error-return", "convention_architecture",
            "cleanup-zombies", "sysload"]
if want_db:
    required.append("convention_db-patterns")
forbidden = ["mcp", "upgrade", "auth", "chat_login", "chat_logout",
             "code", "standard", "ide", "prd_run"]
missing = [n for n in required if n not in names]
leaked = [n for n in forbidden if n in names]
print("count=%d" % len(names))
for n in missing: print("MISSING " + n)
for n in leaked:  print("FORBIDDEN " + n)' "$tools_json" "$want_db")
  if printf '%s\n' "$verdict" | grep -q '^MISSING\|^FORBIDDEN'; then
    printf '%s\n' "$verdict" | sed 's/^/       /'
    bad "tool inventory"
  else
    ok "tool inventory ($(printf '%s\n' "$verdict" | head -1))"
  fi

  # 2. ping
  if mcp_rpc ping >/dev/null 2>&1; then ok "ping"; else bad "ping"; fi

  # 3. a model-free, credential-free tool call
  local ver
  if ver=$(cmd_mcp_call version 2>&1) && [ -n "$ver" ]; then
    ok "tools/call version"
  else
    bad "tools/call version: $ver"
  fi

  # 4. options must list the inherited flags
  local opts
  if opts=$(cmd_mcp_call options 2>&1) && printf '%s' "$opts" | grep -q -- '--config'; then
    ok "tools/call options"
  else
    bad "tools/call options"
  fi

  # 5. unknown tool is an error, not a silent success
  if cmd_mcp_call harness_does_not_exist >/dev/null 2>&1; then
    bad "unknown tool should fail"
  else
    ok "unknown tool rejected"
  fi

  # 6. a tool called without its required flag reports isError
  local missing
  if missing=$(cmd_mcp_call create_webserver '{}' 2>&1); then
    bad "create_webserver without binary-name should fail"
  else
    ok "missing required argument reported"
  fi

  # 7. the mux only serves the MCP path
  local code
  code=$(curl -s -o /dev/null -w '%{http_code}' -m 5 "http://127.0.0.1:$MCP_PORT/healthz" || true)
  if [ "$code" = 404 ]; then ok "non-MCP path -> 404"; else bad "non-MCP path -> $code (want 404)"; fi

  # 8. token enforcement (only meaningful when the server was started with one)
  if [ -n "$MCP_TOKEN" ]; then
    code=$(curl -s -o /dev/null -w '%{http_code}' -m 5 -X POST "$(mcp_url)" \
      -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
      -d '{"jsonrpc":"2.0","id":9,"method":"ping"}' || true)
    if [ "$code" = 401 ]; then ok "unauthenticated request -> 401"; else bad "unauthenticated request -> $code (want 401)"; fi
  else
    log "  skip unauthenticated check (server started with --mcp-insecure)"
  fi

  log "mcp-test: $PASS ok, $FAIL failed"
  [ "$FAIL" -eq 0 ]
}

# mcp-stdio-test — the transport Claude Code and Claude Desktop use.
# A pipe is enough: the server reads newline-delimited JSON on stdin and writes
# one JSON object per line on stdout, then exits when stdin closes.
cmd_mcp_stdio_test() {
  need_bin "$CLI_BIN"
  local out
  out=$(printf '%s\n' \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"driver","version":"1"}}}' \
    '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
    '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
    '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"version","arguments":{}}}' \
    | timeout_cmd 60 "$CLI_BIN" mcp -t stdio 2>"$REPORTS/mcp-stdio.err")

  local count ver
  count=$(printf '%s\n' "$out" | python3 -I -c '
import json, sys
for line in sys.stdin:
    try: d = json.loads(line)
    except Exception: continue
    if d.get("id") == 2:
        print(len(d["result"]["tools"])); break' )
  ver=$(printf '%s\n' "$out" | python3 -I -c '
import json, sys
for line in sys.stdin:
    try: d = json.loads(line)
    except Exception: continue
    if d.get("id") == 3:
        r = d.get("result", {})
        print("".join(c.get("text", "") for c in r.get("content", []))); break' )

  if [ -n "$count" ] && [ "$count" -gt 0 ] && [ -n "$ver" ]; then
    log "stdio ok: $count tools, version -> $ver"
  else
    tail -5 "$REPORTS/mcp-stdio.err" >&2 || true
    die "stdio MCP test failed (see $REPORTS/mcp-stdio.err)"
  fi
}

# ── E2E: scaffold a generated project and build it ───────────────────────────

# verify DIR [create args...] — the pipeline every generated Go project needs,
# in the order that actually works:
#   protoc (proto -> pkg/api/*/v1/*.pb.go)
#   go mod tidy
#   go generate ./... (wireinject stub -> real wire_gen.go)
#   make build
# Skipping protoc or wire is what makes a fresh project fail with
# "undefined: NewServer" or an unresolvable self-import.
cmd_verify() {
  local dir="${1:?usage: verify <dir>}"; shift
  [ -d "$dir" ] || die "not a directory: $dir"

  if [ -f "$dir/package.json" ]; then
    need_bin_cmd pnpm
    ( cd "$dir" && log "  pnpm install" && timeout_cmd 600 pnpm install && log "  pnpm build" && timeout_cmd 600 pnpm run build )
    return 0
  fi

  ( cd "$dir"
    # -print -quit, not `| grep -q`: grep exits on the first match, find dies of
    # SIGPIPE, and `set -o pipefail` turns that into "no protos found".
    if [ -n "$(find . -name '*.proto' -not -path './vendor/*' -print -quit)" ]; then
      log "  make protoc"
      timeout_cmd 300 make protoc
    fi
    log "  go mod tidy"
    timeout_cmd 600 go mod tidy
    if grep -rq 'go:generate' --include='*.go' .; then
      log "  go generate ./..."
      timeout_cmd 600 go generate ./...
    fi
    if [ -f Makefile ]; then
      log "  make build"
      timeout_cmd 900 make build
    else
      log "  go build ./..."
      timeout_cmd 900 go build ./...
    fi
    # Smoke every artifact the build produced.
    local b
    for b in _output/platforms/*/*/*; do
      [ -f "$b" ] && [ -x "$b" ] || continue
      timeout_cmd 20 "$b" --help >/dev/null 2>&1 \
        || die "$(basename "$b") --help exited non-zero"
      log "  smoke ok: $(basename "$b") --help"
    done
  )
}

need_bin_cmd() { command -v "$1" >/dev/null 2>&1 || die "$1 not found in PATH"; }

# run_create ARGS... — run the CLI, retrying once with the built-in development
# keys when $HARNESS_ASSET_KEYS cannot decrypt the template container. A stale
# key file is the most common local failure ("cipher: message authentication
# failed"), and the fallback cannot widen access: decryption had already
# failed, so it reveals nothing a working key would not.
run_create() {
  local err="$REPORTS/create.err"
  mkdir -p "$REPORTS"
  if "$@" 2>"$err"; then return 0; fi
  if grep -q 'decrypt manifest' "$err" 2>/dev/null; then
    log "WARN \$HARNESS_ASSET_KEYS cannot decrypt the template container; using built-in development keys"
    # Unset and restore in this shell: `env -u ... "$@"` cannot run a shell
    # function, and the caller may pass timeout_cmd.
    local saved="${HARNESS_ASSET_KEYS:-}" rc=0
    unset HARNESS_ASSET_KEYS
    "$@" || rc=$?
    [ -z "$saved" ] || export HARNESS_ASSET_KEYS="$saved"
    return $rc
  fi
  cat "$err" >&2
  return 1
}

# e2e <create-sub> [args...] — scaffold into an isolated dir, verify, clean up
# unless KEEP=1. The directory is always new, so a stale module cache or a
# half-written project can never make a later run pass.
cmd_e2e() {
  local sub="${1:?usage: e2e <create-subcommand> [args...]}"; shift
  need_bin "$CLI_BIN"
  local id; id="$(date +%Y%m%d%H%M%S)-$sub"
  local dir="$E2E_ROOT/$id"
  mkdir -p "$E2E_ROOT"
  log "e2e: create $sub -> $dir"

  ( cd "$E2E_ROOT" && run_create timeout_cmd 300 "$CLI_BIN" create "$sub" "$dir" "$@" )
  cmd_verify "$dir"

  if [ "${KEEP:-0}" = 1 ]; then
    log "kept: $dir"
  else
    rm -rf "$dir"
    log "removed: $dir"
  fi
}

# create-in DIR SUB [args...] — append resources to an existing project, e.g.
#   create-in /tmp/x api --kinds post --binary-name mb-apiserver
cmd_create_in() {
  local dir="${1:?usage: create-in <dir> <sub> [args...]}"; shift
  local sub="${1:?usage: create-in <dir> <sub> [args...]}"; shift
  [ -d "$dir" ] || die "not a directory: $dir"
  need_bin "$CLI_BIN"
  ( cd "$dir" && run_create timeout_cmd 300 "$CLI_BIN" create "$sub" "$@" )
}

# ── unit tests ───────────────────────────────────────────────────────────────

cmd_test() {
  local pkg="${1:?usage: test ./internal/<pkg> TestName}"
  local run="${2:?usage: test ./internal/<pkg> TestName}"
  # CGO_ENABLED=0 is not optional: with cgo on, go-m1cpu segfaults during init
  # on darwin. And `go test ./...` is against this repo's rules.
  ( cd "$REPO_ROOT" && CGO_ENABLED=0 go test -count=1 -run "$run" -v "$pkg" )
}

# ── doctor ───────────────────────────────────────────────────────────────────

cmd_doctor() {
  local problems=0
  check() { if "$@" >/dev/null 2>&1; then log "ok   $*"; else log "FAIL $*"; problems=$((problems+1)); fi; }
  check command -v go
  check command -v make
  check command -v python3
  check command -v perl
  check command -v curl
  check command -v lsof

  if [ -n "${HARNESS_ASSET_KEYS:-}" ]; then
    if [ -f "$HARNESS_ASSET_KEYS" ]; then
      log "ok   HARNESS_ASSET_KEYS -> $HARNESS_ASSET_KEYS"
    else
      # A stale path here is the #1 cause of "asset: decrypt manifest: cipher:
      # message authentication failed" on create.
      log "WARN HARNESS_ASSET_KEYS points at a missing file ($HARNESS_ASSET_KEYS)"
      log "     unset it to use the binary's built-in development keys"
    fi
  else
    log "ok   HARNESS_ASSET_KEYS unset (built-in development keys)"
  fi

  if [ -f "$HOME/.harness/harness.yaml" ]; then
    log "ok   ~/.harness/harness.yaml"
  else
    log "WARN ~/.harness/harness.yaml missing — gated commands need AK/SK"
  fi

  if [ -x "$CLI_BIN" ]; then
    log "ok   $CLI_BIN"
  else
    log "WARN $CLI_BIN missing — run: $0 build"
  fi

  local tmp="$E2E_ROOT/doctor-$$"
  rm -rf "$tmp"
  if timeout_cmd 120 "$CLI_BIN" create clitool "$tmp" --binary-name doctor-cli >/dev/null 2>&1; then
    log "ok   template container decrypts (create clitool)"
  else
    if [ -n "${HARNESS_ASSET_KEYS:-}" ]; then
      log "FAIL template container does not decrypt with \$HARNESS_ASSET_KEYS"
      log "     the key file is stale — unset HARNESS_ASSET_KEYS (built-in dev keys)"
      log "     or regenerate the keys with: go generate ./internal/harness/tplgen/..."
    else
      log "FAIL template container does not decrypt — run: go generate ./internal/harness/tplgen/..."
    fi
    problems=$((problems+1))
  fi
  rm -rf "$tmp"

  [ "$problems" -eq 0 ] || return 1
}

# ── dispatch ─────────────────────────────────────────────────────────────────

usage() {
  cat <<EOF
usage: $0 <command> [args]

  doctor                     check tools, asset keys, config, template decrypt
  build [BINS...]            make build (default: harness); TPL_GENERATE=1 regenerates tpl
  help-matrix                run --help on every command in the tree
  cli <args...>              run the harness binary
  mcp-up [--transport T] [--port P] [--token TOK] [--workdir DIR]
                             start harness mcp (stdio|sse|streamable-http);
                             workdir decides which scoped tools are registered
  mcp-status                 is the MCP listener up, and on which transport
  mcp-down                   stop it
  mcp-rpc METHOD [JSON]      one JSON-RPC call (initialize + notifications/initialized)
  mcp-tools [--json|--names] tools/list
  mcp-call <tool> [JSON]     tools/call, prints text, non-zero on isError
  mcp-test                   contract suite over HTTP (inventory, errors, auth, 404)
  mcp-stdio-test             the same wiring over stdio (what Claude Code uses)
  e2e <create-sub> [args...] scaffold + protoc + tidy + generate + build + --help
  create-in <dir> <sub> ...  append resources to an existing project
  verify <dir>               run the generated-project pipeline only
  test <pkg> <Test>          CGO_ENABLED=0 go test -run <Test> -v <pkg>
  smoke                      build, version, help-matrix, mcp stdio + http suites

State: $STATE
EOF
}

cmd_smoke() {
  cmd_build
  cmd_cli version
  cmd_help_matrix
  cmd_mcp_stdio_test
  # The repo's cwd is what exposes the project-scoped convention tools, so the
  # smoke run sees the same tool list a developer's Claude session would.
  cmd_mcp_up --workdir "$REPO_ROOT"
  cmd_mcp_test
  cmd_mcp_down
}

case "${1:-}" in
  doctor)        cmd_doctor ;;
  build)         shift; cmd_build "$@" ;;
  help-matrix)   cmd_help_matrix ;;
  cli)           shift; cmd_cli "$@" ;;
  mcp-up)        shift; cmd_mcp_up "$@" ;;
  mcp-status)    cmd_mcp_status ;;
  mcp-down)      cmd_mcp_down ;;
  mcp-rpc)       shift; cmd_mcp_rpc "$@" ;;
  mcp-tools)     shift; cmd_mcp_tools "$@" ;;
  mcp-call)      shift; cmd_mcp_call "$@" ;;
  mcp-test)      cmd_mcp_test ;;
  mcp-stdio-test) cmd_mcp_stdio_test ;;
  e2e)           shift; cmd_e2e "$@" ;;
  create-in)     shift; cmd_create_in "$@" ;;
  verify)        shift; cmd_verify "$@" ;;
  test)          shift; cmd_test "$@" ;;
  smoke)         cmd_smoke ;;
  *)             usage; exit 1 ;;
esac
