---
use: scaffold
title: Scaffold Post-Creation Steps
short: Mandatory post-creation build steps after harness create commands
group: Scaffold & Tooling
---



The specification documents have been processed into AI-friendly content

# OneX Scaffold Post-Creation Steps (项目生成后的必要步骤)

> **Level**: 强制 (Mandatory) | **Scope**: All `harness create` commands | **Rule**: After any `harness create` command, ALWAYS run these post-creation steps

## Core Rule

**After using any `harness create` command (`create webserver`, `create jobserver`, `create mqserver`, `create mcpserver`, `create clitool`, or `create project`), you MUST perform the following two steps before the project can compile successfully:**

---

## Mandatory Post-Creation Steps

### Step 1: Generate Wire Dependency Injection Code

After scaffolding, the `wire_gen.go` file contains only a stub. Run `go generate` to populate it with the actual dependency injection functions (`NewServer`, `NewFactory`, etc.):

```bash
go generate ./internal/...
```

Or, for a specific component:
```bash
go generate ./internal/apiserver/...
go generate ./internal/jobserver/...
go generate ./internal/mqserver/...
go generate ./internal/mcpserver/...
```

**Why this is necessary**: The `wire_gen.go` template in the scaffold is a placeholder that only contains a `//go:generate` directive. Without running `go generate`, the `NewServer()` function (and other Wire-injected functions) do not exist, causing compilation errors like:
```
undefined: NewServer
undefined: NewFactory
```

### Step 2: Generate Protobuf Code

Proto files (`.proto`) must be compiled into Go code (`.pb.go`) before the project can build:

```bash
make protoc
```

This compiles all `.proto` files under `pkg/api/` into `.pb.go` files and injects struct tags via `protoc-go-inject-tag`.

**Why this is necessary**: All generated projects include `.proto` files under `pkg/api/` that define the gRPC/API message types. Without compiling them, the Go packages `pkg/api/<component>/v1` will be missing, causing:
```
cannot find module providing package .../pkg/api/apiserver/v1
```

---

## Complete Post-Creation Workflow

```bash
# 1. Generate protobuf code
make protoc

# 2. Generate Wire dependency injection code
go generate ./internal/...

# 3. Tidy dependencies (required after adding new resources)
go mod tidy

# 4. Verify compilation
go build ./cmd/...
```

---

## What OneX AI Generates vs. What You Must Run

| What harness creates | What you must run | Why |
|---|---|---|
| `.proto` files under `pkg/api/` | `make protoc` | Compiles proto → `.pb.go` Go code |
| `wire.go` (injection config) + stub `wire_gen.go` | `go generate ./internal/...` | Runs `wire` to generate actual DI code |
| `wire_gen.go` placeholder | `go generate` (same as above) | Stub needs `wire` to produce real `NewServer()` |
| `go.mod` with dependencies | `go mod tidy` | Resolves transitive deps for newly-added resource imports |

---

## When to Re-run These Steps

- **After every `harness create` command** — new resources add proto files and store/biz imports
- **After `create api`** — adds `.proto` files, handler/biz/store code
- **After `create job`** — adds watcher/model/store code with new dependencies
- **After `create mq`** — adds handler/biz/store code with new imports
- **After `create cmd`** — adds command files with Wire injection

---

## Common Errors If These Steps Are Skipped

| Error | Cause | Fix |
|---|---|---|
| `undefined: NewServer` | `wire_gen.go` is stub, Wire not run | `go generate ./internal/...` |
| `cannot find module providing package .../pkg/api/.../v1` | `.proto` not compiled | `make protoc` |
| `undefined: promhttp` / `undefined: prometheus` | OTel disabled but metrics endpoint still in code | Remove the `/metrics` registration from `httpserver.go` |
| `undefined: cfg` | Template uses wrong variable name | Change `cfg.JWTKey` to `s.cfg.JWTKey` in `server.go` |
| `cannot use known.XUserID (type headerKey) as string` | Type mismatch in generated code | Wrap with `string(known.XUserID)` |
