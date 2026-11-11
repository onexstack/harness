---
use: slog
title: Slog Conventions
short: 'Get log/slog conventions: context-aware logging, flat key-value pairs, snake_case keys, sensitive data protection'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# slog Logging Convention (slog 日志规范)

Standard Go `log/slog` logging rules for the project.

## 1. Context-Aware Methods (上下文日志方法)

- **When `context.Context` is available** in the function/method signature:
  - Prefer: `slog.InfoContext`, `slog.ErrorContext`, `slog.WarnContext`, `slog.DebugContext`
- **When `context.Context` is NOT available**:
  - Fall back to: `slog.Info`, `slog.Error`, `slog.Warn`, `slog.Debug`

## 2. Flat Key-Value Pairs Only (扁平 key-value 对)

**All log calls must use flat key-value pairs.** Never use structured helpers like `slog.String()`, `slog.Int()`, or `slog.Any()`.

```go
// ✅ Correct: flat key-value pairs
slog.ErrorContext(ctx, "failed to handle event",
    "error", err,
    "event_id", event.Header.EventID,
    "event_type", event.Header.EventType,
)

// ❌ Wrong: using slog.String() helpers
slog.InfoContext(ctx, "[Tool Call]",
    slog.String("function_name", tc.Function.Name),  // FORBIDDEN
    slog.String("arguments", "..."),                   // FORBIDDEN
)
```

## 3. Error Key Convention (错误字段命名)

When logging an error, **always** use `"error"` as the key:

```go
// ✅ Correct
slog.ErrorContext(ctx, "some operation failed", "error", err)
slog.WarnContext(ctx, "soft failure", "error", err)
```

## 4. Key Naming (键命名)

All log key-value keys must use **snake_case** naming.

## 5. Key-Value Pair Count (键值对数量)

From 1 pair up to 10+ pairs is acceptable. The guiding principle: **provide enough context to locate the issue, but avoid excessive redundancy.**

```go
// Minimal: message only, no parameters (pure status notification)
slog.Info("shutting down server...")

// Standard: 2-4 pairs
slog.ErrorContext(ctx, "failed to create database connection", "error", err)

// Rich: 5+ pairs (critical paths need full context)
slog.ErrorContext(ctx, "settingstore.Init failed",
    "error", err,
    "bitable_app_token", cfg.SREBotOptions.BitableAppToken,
    "setting_table_id", cfg.SREBotOptions.SettingTableID,
)
```

## 6. Sensitive Data Protection (敏感信息保护)

Secrets, certificates, tokens, passwords, and other sensitive information **must never be logged in plaintext**. Use `secretutil.TruncateSecret()` from `onexstack/onexstack/pkg/util/secret` to redact before logging:

```go
import secretutil "onexstack/onexstack/pkg/util/secret"

// ✅ Correct: redacted before logging
slog.Info("use tls values from secret manager for test env",
    "ca", secretutil.TruncateSecret(ca),
    "cert", secretutil.TruncateSecret(cert),
    "key", secretutil.TruncateSecret(key),
)
```

**Rule**: Always call `secretutil.TruncateSecret()` on any secret material before passing it to a log call.
