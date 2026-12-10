# Vendored: github.com/feizaonet/cobrax

Upstream version: **v0.0.1** (the only release). The whole module is vendored
with its `*_test.go` files, `docs/`, `examples/`, `test/` and `makefile`
dropped — nothing in this repository runs them.

`go.mod` replaces the upstream module with this directory:

```
replace github.com/feizaonet/cobrax => ./third_party/cobrax
```

## Why patch it at all

`redirect_unix.go` redirected stdio with `syscall.Dup2`. That symbol does not
exist on linux/arm64 (the platform exposes `dup3` only), so `make
build.multiarch` failed on `linux_arm64` and `windows_*` never got to build:

```
../../../../pkg/mod/github.com/feizaonet/cobrax@v0.0.1/redirect_unix.go:26:20: undefined: syscall.Dup2
```

That file now uses `golang.org/x/sys/unix` `Dup` / `Dup2` / `Close`, which
shims `Dup2` onto `dup3` where the kernel lacks it. Behaviour on darwin and
linux/amd64 is unchanged (`dup3` with `flags == 0` is `dup2`).

## Second patch: explicit `false` for boolean MCP arguments

`execute.go`'s `parseFlagArgValue` used to emit nothing for a `false` boolean.
That is wrong for every flag whose CLI default is `true` (`--with-otel`,
`--with-ws`, `--with-healthz`, `--with-preloader`, ...): an MCP caller asking
for `false` silently got the default instead, and there was no way to turn the
feature off over MCP. It now always emits `--flag=true` / `--flag=false`.

Reproduced with `harness mcp` + `tools/call create_webserver`:
`{"with-ws": false}` still generated `internal/<name>/handler/websocket.go`.

## Third patch: reject unknown MCP parameters

`execute.go` now validates the incoming flat parameter map against the tool's
flag and positional-argument names before building the command line; the
subprocess handler in `server.go` and the HTTP handler in `rest.go` do the same.
Previously
an unknown key (a typo such as `with_otel` instead of `with-otel`, or
`binary_nam`) was silently dropped, the command ran with defaults, and the tool
reported success. It now fails with:

```
unknown parameter(s) with_otel; accepted parameters: ..., with-otel, ...
```

The published `inputSchema` already sets `additionalProperties: false`; this
makes the server enforce the same contract for clients that do not validate it.

Drop this fork once upstream ships all three changes.
