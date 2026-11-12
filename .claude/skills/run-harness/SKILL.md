---
name: run-harness
description: Build, run, and exhaustively test harness locally — the harness CLI, every `harness create` subcommand end to end, and the `harness mcp` server over stdio / Streamable HTTP / SSE. Use when asked to build or run harness, test scaffolding, drive or inspect MCP tools, or reproduce a template or generation bug.
---

# run-harness

This repo builds exactly one binary: `cmd/harness`. The six services
(`oai-agent-apiserver`, `oai-chat-apiserver`, jobserver, mqserver, mcpserver,
declserver) are separate `ox-*` binaries that `harness compose`/`cmp` starts from
a catalog; they are **not** built here. Everything below targets the CLI and the
MCP server it starts — the two surfaces an agent can exercise without external
credentials.

All commands go through one script:

    .claude/skills/run-harness/driver.sh

Run it from the repo root. Every command exits non-zero on failure, so trust the
exit code instead of scraping output.

## Quick start

```bash
./.claude/skills/run-harness/driver.sh doctor    # env + template-decrypt preflight
./.claude/skills/run-harness/driver.sh build     # make build -> /tmp/harness-run/bin/harness
./.claude/skills/run-harness/driver.sh smoke     # build + version + help matrix + MCP (stdio & HTTP)
```

`smoke` takes ~25 s warm. State lives in `/tmp/harness-run` (`bin/`, `reports/`,
`e2e/`, `mcp-work/`); override with `HARNESS_RUN_STATE`.

## Commands

| command | what it does |
|---|---|
| `doctor` | checks go/make/python3/perl/curl/lsof, `~/.harness/harness.yaml`, and that the template container decrypts |
| `build [BINS...]` | `make build BINS=...` (default `harness`), then copies to `$STATE/bin` via rename (a running binary's inode must not be overwritten) |
| `help-matrix` | walks the entire cobra tree via `__complete`, runs `--help` on every command; one FAIL line per broken command |
| `cli <args...>` | run the built binary |
| `e2e <create-sub> [args...]` | scaffold into a fresh dir, run the full build pipeline, smoke `--help`, clean up (keep with `KEEP=1`) |
| `create-in <dir> <sub> ...` | append resources to an existing generated project |
| `verify <dir>` | run the generated-project pipeline only |
| `mcp-up [--transport T] [--port P] [--token TOK] [--workdir DIR]` | start `harness mcp` (stdio/sse/streamable-http; default 18090) |
| `mcp-status` / `mcp-down` | inspect / stop it |
| `mcp-rpc METHOD [JSON]` | one JSON-RPC call (initialize + notifications/initialized, reuses the session id) |
| `mcp-tools [--json\|--names]` | `tools/list` |
| `mcp-call <tool> [JSON]` | `tools/call`; prints text, exits non-zero on `isError` |
| `mcp-test` | contract suite: inventory, ping, version/options, unknown tool, missing required arg, 404 path, token 401, SSE probe |
| `mcp-stdio-test` | same wiring over stdio — the transport Claude Code uses |
| `test <pkg> <Test>` | `CGO_ENABLED=0 go test -count=1 -run <Test> -v <pkg>` |

## Testing playbook

Work cheapest first; stop and fix at the first failure.

### Tier 0 — static coverage (no network, ~20 s)

```bash
driver.sh build
driver.sh help-matrix
```

130 commands currently (83 when the convention catalog cannot be decrypted —
`harness convention <sub>` is generated from it, so the count is also a key-health
check). This catches a command that was registered but whose flag set panics or
whose `--help` fails; it does not execute anything.

### Tier 1 — `create` end to end

`e2e` encodes the pipeline a generated Go project actually needs, in order:

```bash
driver.sh e2e clitool   --binary-name e2e-cli
driver.sh e2e webserver --binary-name e2e-apiserver --module-path github.com/e2e/ws
driver.sh e2e mcpserver --binary-name e2e-mcp
```

`quickstart` does not fit `e2e`: its positional argument is a project *name*
(`harness create quickstart [PROJECT_NAME]`), while `e2e` always passes the
isolated directory. Drive it directly and verify separately:

```bash
( cd /tmp/harness-run/e2e && harness create quickstart qs-demo --module-name github.com/e2e/demo )
driver.sh verify /tmp/harness-run/e2e/qs-demo
```

The pipeline is `make protoc` → `go mod tidy` → `go generate ./...` (wire) →
`make build` → `<binary> --help`. Order matters:

- **protoc first**: without it, `pkg/api/apiserver/v1` does not exist and
  `go mod tidy` tries to fetch your module path from GitHub.
- **wire before build**: the generated `wire_gen.go` is a stub holding only
  `//go:generate`; skipping `go generate` fails the build with
  `undefined: NewServer`.
- Frontends (`console`, `micro`) are detected by `package.json` and go through
  `pnpm install && pnpm run build` instead.

Always pass `--module-path` (or `--module-name` for quickstart): the default is
derived from the directory, and a fake path makes `go mod tidy` reach the network.

Append-style subcommands need an existing project:

```bash
driver.sh e2e webserver --binary-name mb-apiserver --module-path github.com/e2e/blog   # KEEP=1
KEEP=1 driver.sh e2e webserver ...        # keep it
driver.sh create-in /tmp/harness-run/e2e/<dir> api --kinds post --binary-name mb-apiserver
driver.sh verify /tmp/harness-run/e2e/<dir>
```

### Tier 2 — MCP

Start the server with the repo as its working directory:

```bash
driver.sh mcp-up --workdir "$(pwd)"
driver.sh mcp-tools --names
driver.sh mcp-test
driver.sh mcp-call version
driver.sh mcp-call convention_error-return | head -20
driver.sh mcp-down
```

Transport and auth matrix:

```bash
driver.sh mcp-up --transport streamable-http --port 18090
driver.sh mcp-up --transport sse --port 18093
driver.sh mcp-up --port 18092 --token test-token-123
MCP_PORT=18092 MCP_TOKEN=test-token-123 driver.sh mcp-test
driver.sh mcp-stdio-test          # stdio, what Claude Code/Desktop launches
```

Facts that make the difference between a shallow and a real test:

- **`--workdir` decides the tool list.** Tools scoped to a project are registered
  from the cwd. From the repo root the server exposes **76 tools** (including
  `convention_db-patterns` and ~50 `convention_*` cards); from an empty
  directory it exposes **75** — the convention catalog is embedded, so
  `convention_db-patterns` (which reads `.harness/conventions/`) is the only
  project-scoped tool. The inventory assertion uses exactly this.
- **A broken asset key silently shrinks the list.** The server still starts, but
  the convention catalog collapses. `mcp-test` requires
  `convention_coding`, `convention_error-return`, `convention_architecture` —
  if they are missing, fix the keys before blaming a template.
- **Tool names are command paths joined by `_`, hyphens preserved**:
  `create_webserver`, `create_controller-manager`, `convention_error-return`,
  `cleanup-zombies`. Never rewrite `-` to `_`.
- **Each call runs a subprocess and is billed separately** (no argv state leaks
  between calls; long-running commands survive client timeouts). The gate needs
  AK/SK, which `~/.harness/harness.yaml` supplies here.
- **Excluded on purpose**: `mcp`, `upgrade`, `auth`, `chat login/logout`,
  `asset-keyd`, `ide`, `code`, `standard`, `prd run`. `mcp-test` asserts these
  never leak into the tool list.
- **Paths**: Streamable HTTP is `POST /mcp`; SSE is `GET /sse` plus
  `POST /message?sessionId=...`; anything else is 404 (the mux is deliberate).
- **Session id**: spec-compliant clients echo `Mcp-Session-Id` after
  `initialize`; this mcp-go version generates but does not validate it, so a
  missing header is not an error here — do not write a test that assumes it is.

Cartesian coverage of tools and arguments: enumerate with `mcp-tools --json`,
then call each tool with (a) no arguments, (b) one invalid enum value, (c) one
valid non-default argument set. Do not fire a full product across 76 tools ×
every flag; pair the axes that change code paths (`web-framework × storage-type`,
`app-framework × deployment-method`) and single-shot the rest. The scaffolding
tests belong in Tier 1 — the MCP layer only forwards to the same commands, so
prove the arguments at the CLI and prove marshalling here.

### Tier 3 — local services (not built here)

```bash
harness cmp list
harness cmp start declserver controller-manager agent chat
harness cmp logs agent
harness cmp stop chat
```

Binaries come from the catalog's `bin_dir`; none of the `ox-*`/`oai-*` services
are installed on this machine, so these fail until they are. Treat service
start-up as out of scope for template testing.

## Environment gotchas

- **`HARNESS_ASSET_KEYS` pointing at a stale file** is the most common local
  failure: `asset: decrypt manifest: cipher: message authentication failed`. The
  driver unsets it by default (dev builds carry the correct built-in development
  keys); set `HARNESS_ASSET_KEYS_STRICT=1` to keep an explicitly configured key
  source (release binaries). `doctor` diagnoses it.
- **Template changes need regeneration**: after editing `internal/harness/tpl/`,
  run `TPL_GENERATE=1 driver.sh build` (or
  `go generate ./internal/harness/tplgen/...`). A stale `assets.bin` produces
  broken or missing files, not a build error.
- **Release builds use garble**: text/template resolves `{{.Web}}` by field name,
  and garble renames struct fields unless they are anchored for reflection
  (`internal/harness/types/types.go`, `templateDataReflectAnchor`). `make
  test.garble` renders a full project through a garble-built binary, offline and
  without quota; run it after changing template data types or render helpers.
- **Templates can be textually valid and still fail**: the generated
  `wire_gen.go` stub and the missing `*.pb.go` are the two classics. Tier 1
  exists to catch that class.
- **`go test ./...` is forbidden** in this repo; name one package.
  `CGO_ENABLED=0` is mandatory — with cgo on, `go-m1cpu` segfaults during init
  on darwin.
- **`harness sysload` fails on darwin** (`failed to get CPU times: not
  implemented yet`). Use `version` as the model-free smoke tool instead.
- **Do not `cp` over a running binary** — macOS refuses to exec the inode
  (`Killed: 9`, exit 137, empty log). The driver copies to `*.tmp` and renames.
- **Ports**: the operator's own processes hold `:8090`, `:8091`, `:8092`,
  `:9180`, `:9181`. Use 18090+.
- **`compose run -- args`** is not a shell; it validates service names against
  the catalog. Completion output (`:4`, `:0`) is a directive, not a command.

## Troubleshooting

| symptom | cause |
|---|---|
| `cipher: message authentication failed` | stale `HARNESS_ASSET_KEYS`; unset it or rerun `go generate ./internal/harness/tplgen/...` |
| `undefined: NewServer` in a generated project | `go generate ./...` was skipped (wire stub) |
| `go mod tidy` fetches your module from GitHub | `make protoc` was skipped, or `--module-path` is not a real-looking path |
| `no Mcp-Session-Id in initialize response` | SSE transport; use Streamable HTTP or stdio for JSON-RPC |
| `401 unauthorized` on every MCP call | server started with `--mcp-token`; export `MCP_TOKEN` or restart with `--mcp-insecure` |
| `mcp-test` reports fewer tools than expected | stale asset keys (catalog degraded) or a `--workdir` without `.harness/` |
| `port 18090 is taken` | another driver run is still up — `mcp-down`, or pass `--port` |
| `read shared config partial: ... decrypt manifest` | same as the first row |

## Extending

New test = new `*_test.sh`-style case inside `driver.sh`, or a one-off:

```bash
driver.sh build && driver.sh e2e <sub> <flags>      # reproduce
driver.sh cli create <sub> ./tmp --flag=...         # iterate by hand
./.claude/skills/run-harness/driver.sh test ./internal/harness/cmd/create TestX
```

When a failure is a real defect, fix the template under `internal/harness/tpl/`
or the generator under `internal/harness/cmd/create/`, regenerate the container,
rebuild, and re-run the same case before moving on.
