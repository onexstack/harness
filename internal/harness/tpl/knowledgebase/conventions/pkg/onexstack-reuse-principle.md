---
use: onexstack-reuse
title: OneXStack Reuse-First Principle
short: 'MANDATORY RULE: Always check and reuse onexstack/onexstack packages BEFORE writing any new code'
group: Core Principles
---



The specification documents have been processed into AI-friendly content

# OneXStack Reuse-First Principle

> **Level**: Mandatory | **Scope**: All code generation | **Rule**: Always check `onexstack` before implementing

## Core Rule

**Before writing ANY new code, you MUST first check whether `onexstack/onexstack` already provides the capability you need.**

The `onexstack` monorepo (`github.com/onexstack/onexstack`) contains a comprehensive set of production-grade Go packages covering application framework, authentication, data storage, middleware, observability, CLI utilities, and more. These packages are battle-tested, maintained by the OneX team, and designed to work together.

---

## Decision Flow

When asked to implement a feature, follow this decision tree:

```
1. IDENTIFY the capability needed
        ↓
2. CHECK the onexstack catalog (RAG-search "onexstack.md" in the knowledge base)
        ↓
   ┌─ MATCH FOUND? ──→ YES ──→ USE IT. Import and configure, do NOT reimplement.
   │
   └─ NO ──→ Is it general-purpose infra code?
                │
           ┌─── YES ──→ Consider adding it to onexstack first, then use it.
           │
           └─── NO ──→ It's project-specific business logic → implement in project.
```

---

## What You MUST Do

1. **Before writing any new code, search the knowledge base** for the required capability — the `onexstack.md` catalog (in RAG/knowledgebase) lists all available packages with full API signatures.

2. **Always import from `github.com/onexstack/onexstack/pkg/...`** for the following categories — do NOT implement your own:
   - Application bootstrap (`pkg/app`)
   - Server lifecycle (`pkg/server`)
   - Error handling (`pkg/errorsx`)
   - Logging (`log/slog` — standard library; onexstack provides `pkg/otelslog`, `pkg/logger/slog` adapters)
   - Database connections (`pkg/options` — MySQLOptions, PostgreSQLOptions, etc.)
   - HTTP/gRPC middleware (`pkg/middleware`)
   - Authentication & authorization (`pkg/auth`, `pkg/token`)
   - Observability (`pkg/otel`)
   - CLI utilities (`pkg/util/...`)
   - Configuration management, health checks, graceful shutdown

3. **Use the full import path** in generated code:
   ```go
   import "github.com/onexstack/onexstack/pkg/errorsx"
   import "log/slog"
   import "github.com/onexstack/onexstack/pkg/app"
   ```

---

## What You MUST NOT Do

1. **DO NOT** write a custom error type — use `onexstack/onexstack/pkg/errorsx`.
2. **DO NOT** write a custom logger wrapper — use `log/slog` (or `k8s.io/klog/v2` in K8s components), with onexstack slog adapters (`pkg/otelslog`, `pkg/logger/slog`).
3. **DO NOT** write custom middleware (auth, logging, recovery, CORS) — use `onexstack/onexstack/pkg/middleware`.
4. **DO NOT** write custom DB connection helpers — use `onexstack/onexstack/pkg/options`.
5. **DO NOT** write custom token/JWT logic — use `onexstack/onexstack/pkg/token`.
6. **DO NOT** vendor or copy onexstack code into the project — always import as a Go module dependency.
7. **DO NOT** assume something doesn't exist without checking the catalog first.

---

## Package Categories & Import Paths

| Category | Import Path | Key Types/Functions |
|----------|-------------|---------------------|
| App bootstrap | `onexstack/onexstack/pkg/app` | `NewApp`, `App`, `RunFunc`, `WithOptions` |
| Server | `onexstack/onexstack/pkg/server` | `NewGRPCServer`, `NewHTTPServer`, `Serve` |
| Errors | `onexstack/onexstack/pkg/errorsx` | `ErrorX`, `WithMessage`, `WithMetadata`, `Code` |
| Logging | `log/slog` + `onexstack/pkg/otelslog` | `slog.Info`, `slog.ErrorContext`, OTel bridge |
| Options | `onexstack/onexstack/pkg/options` | `MySQLOptions`, `PostgreSQLOptions`, `EtcdOptions` |
| Middleware | `onexstack/onexstack/pkg/middleware` | Auth, logging, recovery, CORS, rate-limiting |
| Auth | `onexstack/onexstack/pkg/auth` | Authentication strategies, authorization |
| Token | `onexstack/onexstack/pkg/token` | JWT creation, validation, refresh |
| Observability | `onexstack/onexstack/pkg/otel` | Tracing, metrics, OpenTelemetry integration |
| Utilities | `onexstack/onexstack/pkg/util/*` | String utils, ID generation, networking |

> For the complete catalog with every type, function signature, and usage example, search the knowledge base for `onexstack.md` or consult the `pkg/onexstack.md` reference document.

---

## Real-World Examples

### Scenario: User asks "add JWT authentication to the API"

```
WRONG: Write a custom JWT middleware from scratch.
WRONG: Import a third-party JWT library directly.

RIGHT:
  1. Check onexstack catalog → pkg/token and pkg/middleware exist
  2. Import "github.com/onexstack/onexstack/pkg/token"
  3. Import "github.com/onexstack/onexstack/pkg/middleware"
  4. Use existing auth middleware; configure token options
```

### Scenario: User asks "add structured logging"

```
WRONG: Import "github.com/sirupsen/logrus".
WRONG: Write a custom logging wrapper from scratch.

RIGHT:
  1. Business code uses the standard library "log/slog" (see harness convention slog)
  2. Kubernetes components use "k8s.io/klog/v2" (see harness convention klog)
  3. onexstack provides slog adapters: pkg/otelslog (OTel bridge),
     pkg/logger/slog, pkg/watch/logger/slog, pkg/store/logger/slog
  4. Use slog.Info() / slog.ErrorContext(ctx, ...) etc.
```

### Scenario: User asks "add MySQL database support"

```
WRONG: Write custom sql.Open + connection pool logic.

RIGHT:
  1. Import "github.com/onexstack/onexstack/pkg/options"
  2. Use MySQLOptions with NewDB() method
  3. Add to app options with WithOptions()
```

---

## Related Resources

- **Full package catalog**: Search the knowledge base for `onexstack.md` — complete list of all available `onexstack/onexstack` packages with API signatures and usage examples
- **Code quality**: `harness convention code-quality` — pointer rules (`ptr.From`/`ptr.FromOr`/`ptr.To`), redundant defensive checks, `strings.TrimSpace`, generated API consistency
- **Error package**: `harness convention errorsx` — ErrorX type design and usage
- **Project scaffold**: `harness convention scaffold` — project generation and structure
