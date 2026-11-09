---
name: run-onexai
description: Build, run, and drive onexai locally — the onexai CLI, oai-agent-apiserver, and the onexai MCP server. Use when asked to run, start, build, or test onexai, ask the agent a question, exercise the /v1/skills API, or call onexai's MCP tools.
---

onexai is one repo with one CLI plus six services. This skill drives the three
surfaces an agent can actually reach without external credentials: the `onexai`
CLI, `oai-agent-apiserver` (HTTP + LLM), and `onexai mcp` (MCP over Streamable
HTTP). Everything goes through one script:

    .claude/skills/run-onexai/driver.sh

All paths below are relative to the repo root
(`.../zcloud/onexai`). Run everything from there.

## Prerequisites

Already present on this machine; reinstall only if missing:

```bash
go version          # go1.27.x
make --version
curl --version
python3 --version   # the driver uses python3 only to build and parse JSON
lsof -v
```

The agent apiserver additionally needs:

- a reachable PostgreSQL — the local config points at `fz-prod-gz-vm-05:5432`
- `~/.onexai/oai-agent-apiserver.yaml` (symlink to the `.local.yaml`; holds
  secrets — never print it). Override the path with `ONEXAI_AGENT_CONFIG`.
- the LLM endpoint that config names, for `ask` (skill CRUD and `/healthz` work
  without it).

Free ports: `19181` (agent apiserver), `18090` (MCP). The operator's own
instances already hold `:9181`, `:8091`, `:9180` — do not reuse those.

## Build

```bash
./.claude/skills/run-onexai/driver.sh build
# -> ===========> Building binary onexai ...
#    ===========> Building binary oai-agent-apiserver ...
#    binaries: /tmp/onexai-run/bin
```

It runs `make build BINS="onexai oai-agent-apiserver"` (≈9s when warm) and then
copies the binaries to `/tmp/onexai-run/bin/`, so a later rebuild never pulls
the file out from under a running process. Pass names to build a subset:

```bash
./.claude/skills/run-onexai/driver.sh build oai-agent-apiserver
```

## Run (agent path)

```bash
./.claude/skills/run-onexai/driver.sh smoke
# agent apiserver ready on http://127.0.0.1:19181 (pid 32244, log /tmp/onexai-run/agent-19181.log)
# ask -> 收到
# skill CRUD ok: create/get/update/delete driver-smoke-1792929818
```

`smoke` is the whole loop: start the apiserver, run one real LLM turn, then
create/get/update/delete a throwaway skill. It takes ~18s, most of it the
apiserver's database connection.

Individual commands:

| command | what it does |
|---|---|
| `agent-up` | start `oai-agent-apiserver` on `:$AGENT_PORT` (19181), auth bypassed, logs to `/tmp/onexai-run/agent-19181.log` |
| `agent-status` | `GET /healthz` + the status code of `GET /v1/skills` |
| `agent-down` | stop it (uses the pid file, not `pkill`) |
| `ask "prompt" [session]` | one OpenAI-compatible turn on `/v1/chat/completions`, prints the answer |
| `skill-smoke` | full CRUD against `/v1/skills`, asserts each step |
| `mcp-up` / `mcp-tools` / `mcp-call <tool> [json]` / `mcp-down` | drive `onexai mcp` |
| `chat-health` | probe a running chat apiserver (`CHAT_PORT`, default 9180) |
| `cli <args...>` | run the built `onexai` binary |
| `test <pkg> <TestName>` | `CGO_ENABLED=0 go test -run <Test> -v <pkg>` |

Examples:

```bash
./.claude/skills/run-onexai/driver.sh agent-up
./.claude/skills/run-onexai/driver.sh ask "只回复两个字：收到"
./.claude/skills/run-onexai/driver.sh cli version
./.claude/skills/run-onexai/driver.sh mcp-up
./.claude/skills/run-onexai/driver.sh mcp-tools | head -5
./.claude/skills/run-onexai/driver.sh mcp-call version
./.claude/skills/run-onexai/driver.sh mcp-call convention_architecture | head -20
./.claude/skills/run-onexai/driver.sh mcp-down
./.claude/skills/run-onexai/driver.sh agent-down
```

State and artifacts: `/tmp/onexai-run/` — `agent-<port>.log`, `agent-<port>.pid`,
`mcp-<port>.log`, `mcp-<port>.pid`, `skills/`, plus the JSON bodies of the last
smoke run. Pid and log names follow the port, so several instances can coexist.
Override the location with `ONEXAI_RUN_STATE`, the ports with `AGENT_PORT` /
`MCP_PORT`.

### Talking to the agent apiserver by hand

The driver always starts it with `--auth.bypass-aksk`, which is what makes plain
`curl` work — without it every `/v1` call answers `401 Unauthenticated
"missing required auth headers"`:

```bash
curl -s http://127.0.0.1:19181/healthz
curl -s http://127.0.0.1:19181/v1/skills | head -c 300
curl -s -X POST http://127.0.0.1:19181/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"agent":"default","messages":[{"role":"user","content":"只回复两个字：收到"}],"stream":false}'
```

A model-free check of the whole HTTP stack is `/v1/skills` (list) — it exercises
gin, the store, and the DB without spending tokens.

## Run (human path)

```bash
./_output/platforms/$(go env GOOS)/$(go env GOARCH)/oai-agent-apiserver \
  --config ~/.onexai/oai-agent-apiserver.yaml
```

Blocks until Ctrl-C and listens on whatever `insecure.addr` the config says
(`:9181` here) — which collides with the operator's running instance, so the
driver overrides the port instead.

## Chat apiserver

`oai-chat-apiserver` is the Lark bot. The skill only probes it
(`chat-health`), on purpose:

- it opens a Feishu long connection with the app credentials in the config; a
  second instance using the same app fights the first for the event stream
- it binds `:9180` (HTTP), `:8091` (MCP) and `:443` (secure) by default
- driving it end-to-end means sending real Lark events, which is a separate
  exercise

Running a second one means moving all three listeners
(`--insecure.addr`, `--mcp.addr`, `--secure.addr`) and using a different Feishu
app. **This skill did not do that** — probe the instance that is already up.

## Other binaries

`oai-jobserver`, `oai-mqserver` and `oai-mcpserver` were not exercised here.
They start from the same `--config` / `--coredb.*` options; their own listeners
are `--watch.healthz-addr` (:8881) plus `--watch.metrics-addr` (:9090),
`--obs.bind-address` (:20250), and `--addr` (:8081) respectively.

## Test

```bash
./.claude/skills/run-onexai/driver.sh test ./internal/agent/model TestEnabledFollowsStatusForEveryResourceType
# === RUN   TestEnabledFollowsStatusForEveryResourceType
# --- PASS: TestEnabledFollowsStatusForEveryResourceType (0.00s)
# ok  	github.com/onexstack/onexai/internal/agent/model	0.380s
```

`CGO_ENABLED=0` is not optional: with cgo on, `go-m1cpu` segfaults in its init
on this machine, including for packages you did not touch. `go test ./...` is
against this repo's rules — always name one package.

## Gotchas

- **The apiserver takes ~15-18s to listen.** It connects to PostgreSQL before
  binding. Poll `/healthz`; a fixed `sleep 3` reports failure. The driver waits
  up to 90s.
- **`--insecure.addr` is the flag, not `--addr`.** Without overriding it the
  config's `:9181` is already taken by the operator's instance and startup dies
  with an address-in-use error.
- **Skip `go build ./cmd/<svc>/` in the repo root.** The binary lands in the
  working directory under the service's name, and viper then reads that file as
  the config. Use `make build` (or `-o /tmp/...`) like the driver does.
- **Never `cp` over a binary that is currently running.** macOS refuses to exec
  that inode afterwards — `Killed: 9`, exit 137, with an *empty* log — even
  though the bytes and the code signature are identical (a fresh copy of the
  same file runs fine). The driver copies to `.<name>.tmp` and renames it into
  place.
- **First `POST /v1/skills` can fail with `duplicate key value violates unique
  constraint "skill_pkey"`.** The `agent.skill` id sequence lags the rows that
  were seeded by hand; PostgreSQL still advances the sequence on the failed
  insert, so the retry succeeds. The driver retries once; if it happens outside
  the driver, just send the request again. The permanent fix is
  `SELECT setval(pg_get_serial_sequence('agent.skill','id'), (SELECT MAX(id) FROM agent.skill));`
- **MCP Streamable HTTP requires the session header.** `initialize` answers with
  `Mcp-Session-Id`; every later POST must send it back or you get the bare text
  `Invalid session ID` (no JSON error). The driver re-initializes per call.
- **`onexai sysload` fails on darwin** with `failed to collect system metrics:
  failed to get CPU times: not implemented yet`. Do not use it as a smoke test;
  `version` works.
- **Skills dir must be per-instance.** `--agent.skills-dir` defaults to the
  config's value; the driver points it at `/tmp/onexai-run/skills` so two
  instances never check out the same repository into one directory.
- **The config's Redis is shared with the running services.** Runs that pause for
  approval store checkpoints there; use distinct session ids when experimenting.

## Troubleshooting

- **`401 {"reason":"Unauthenticated","message":"missing required auth headers"}`**
  — you started the apiserver without `--auth.bypass-aksk`. Restart it through
  `driver.sh agent-up`.
- **`error: config not found: /Users/<you>/.onexai/oai-agent-apiserver.yaml`** —
  set `ONEXAI_AGENT_CONFIG=/path/to/config.yaml`.
- **`error: port 19181 is taken by another process`** — another driver run is
  still up (`agent-down`), or pick `AGENT_PORT=19182`.
- **`request failed: {"code":...}` from `ask`** — the request reached the server
  and was refused; the raw body is printed. Usually the config's model endpoint
  is unreachable, or authz rejected the run.
- **Startup exits immediately** — the last 5 log lines are printed automatically;
  `tail -50 /tmp/onexai-run/agent-19181.log` shows the full reason (most often the
  database address in the config).
