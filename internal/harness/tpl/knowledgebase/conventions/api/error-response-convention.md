---
use: error-return
title: Error Return Conventions
short: 'Get error return conventions: HTTP response patterns, semantic error codes, and error message security rules'
group: API & Error Handling
---



The specification documents have been processed into AI-friendly content

# Error Response Conventions (错误返回规范)

> **Level**: Mandatory | **Scope**: All HTTP/gRPC APIs | **Packages**: `onexstack/onexstack/pkg/errorsx` + project `internal/pkg/errno`

## Quick Reference

| Rule | Requirement |
|------|-------------|
| HTTP status code | Use actual status codes (200, 400, 404, 500, etc.), NOT always-200 |
| Error type | All errors must be `ErrorX` from `onexstack/onexstack/pkg/errorsx` |
| Error code format | `PlatformError.SpecificError` (e.g., `NotFound.UserNotFound`) |
| Response body | `{ "code": "...", "message": "..." }` — flat object, NOT array |
| Error origin | Use `errno.ErrXXX` at the error source; transparently pass through elsewhere |
| Security | `message` MUST NOT contain sensitive data (IDs, IPs, usernames, internal paths) |

---

## 1. Response Format

### Decision: Use HTTP Status Codes + Semantic Error Codes

**DO NOT** return HTTP 200 for errors. **ALWAYS** return the appropriate HTTP status code.

**Correct response pattern:**

```json
// Success (HTTP 200)
{
  "data": { ... }
}

// Error (HTTP 4xx/5xx)
{
  "code": "NotFound.UserNotFound",
  "message": "User not found."
}
```

**Rationale**: Clients should not need to inspect the response body to determine success/failure. HTTP status codes provide this signal at the transport layer.

### Response Body Schema

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `code` | string | Yes | Semantic error code: `"PlatformError.SpecificError"` |
| `message` | string | Yes | Human-readable error description. MUST be safe for end-user display — NO internal data. |
| `details` | object | No | Optional: additional structured error info (field violations, doc URL, request ID) |

### Anti-Pattern: Always-200

```json
// DO NOT DO THIS — forces clients to parse body for every request
HTTP/1.1 200 OK
{
  "error": {
    "code": 2500,
    "message": "Something went wrong"
  }
}
```

### Anti-Pattern: Error Array

```json
// DO NOT DO THIS — adds unnecessary indirection
HTTP/1.1 400 Bad Request
{
  "errors": [
    { "code": 215, "message": "Bad Authentication data." }
  ]
}
```

---

## 2. Error Code Specification

### Format

```
PlatformError.SpecificError
```

- **PlatformError**: Fixed category, one of the predefined codes below. Used for client-side generic error handling.
- **SpecificError**: Free-form sub-code for precise error location. PascalCase recommended.

### Predefined Platform Error Codes

| Code | HTTP Status | Error Type | Description |
|------|-------------|------------|-------------|
| `OK` | 200 | - | Success (not an error) |
| `InternalError` | 500 | Server (1) | Unexpected internal failure |
| `NotFound` | 404 | Client (0) | Requested resource does not exist |
| `BindError` | 400 | Client (0) | Request body parsing/validation failed |
| `InvalidArgument` | 400 | Client (0) | Parameter type/format/value error |
| `Unauthenticated` | 401 | Client (0) | Missing or invalid credentials |
| `PermissionDenied` | 403 | Client (0) | Authenticated but not authorized |
| `OperationFailed` | 409/500 | Client+Server (2) | Operation could not be completed |

**Error type legend:**
- `0` = Client error (caller can fix)
- `1` = Server error (operator must fix)
- `2` = Can be either client or server

### Error Code Naming Convention

- Use PascalCase: `NotFound.UserNotFound`, `InvalidArgument.EmailFormat`
- Descriptive and grep-friendly: the code alone should indicate the problem
- Default error codes are defined in `internal/pkg/errno/` using the `errno` package

---

## 3. Implementation Rules

### 3.1 Error Origin Rule

**At the error source** (where the error first occurs), wrap with a specific `errno` code:

```go
import "github.com/onexstack/miniblog/internal/pkg/errno"

func validatePassword(password string) error {
    if len(password) < 6 {
        // Option A: Bare error code (preferred when context is obvious)
        return errno.ErrPasswordInvalid

        // Option B: With custom message (when additional context helps)
        // return errno.ErrPasswordInvalid.WithMessage("Password must be at least 6 characters")
    }
    return nil
}
```

### 3.2 Error Propagation Rule

**At upper layers**: you may wrap with `fmt.Errorf("...: %w", err)` to add location/parameter context, but do NOT re-assign a new `errno.ErrXXX` semantic code — the code is fixed at the source:

```go
func validateUser() error {
    if err := validatePassword("test"); err != nil {
        // CORRECT: add context without changing the semantic error code
        return fmt.Errorf("validate user: %w", err)
        // WRONG: re-assigning a new errno code at an upper layer
        // return errno.ErrInternal.WithMessage("validate user failed")
    }
    return nil
}
```

The `errorsx.ErrorX.Is(target error)` method traverses the `%w` chain via `errors.As` and compares only `Code` + `Reason`, so adding context with `%w` does not break `errors.Is` category matching.

### 3.3 Error Type Rule

All functions return the `error` interface; the concrete value is a `*errorsx.ErrorX` (from `onexstack/onexstack/pkg/errorsx`). The `errno.ErrXXX` variables defined in the project's `internal/pkg/errno/` are already of this type and implement `error`. Functions that receive errors for inspection use the `error` interface too — `errorsx.Code(err error)` / `errorsx.Reason(err error)` / `errorsx.FromError(err error)` all accept `error`.

```go
import (
    "github.com/onexstack/onexstack/pkg/errorsx"
    "{module}/internal/pkg/errno"  // project-local errno package
)
```

### 3.4 Error Checking Rule

Use `errors.Is()` for category-based branching:

```go
import (
    "errors"
    "github.com/onexstack/miniblog/internal/pkg/errno"
)

if errors.Is(err, errno.ErrInternal) {
    // Handle server errors
}
if errors.Is(err, errno.ErrNotFound) {
    // Handle not-found errors
}
```

---

## 4. Security Constraints

### The `message` field MUST NOT contain:

| Forbidden | Example |
|-----------|---------|
| Database IDs | `"user_id: 12345 not found"` |
| Internal IPs | `"10.0.1.5 connection refused"` |
| Usernames/emails | `"admin@example.com login failed"` |
| Internal paths | `"/var/lib/mysql/data corrupt"` |
| Stack traces | Any Go stack trace text |
| SQL queries | Any raw SQL |

### Safe vs Unsafe Examples

```go
// UNSAFE
errno.ErrUserNotFound.WithMessage(fmt.Sprintf("User %d not found in database %s", userID, dbName))

// SAFE
errno.ErrUserNotFound.WithMessage("User not found.")
```

### Low-Cardinality Error Messages (低基数错误消息)

错误 `message` 应保持**静态模板**（低基数），变量数据放入 `metadata`/结构化属性（用 `errorsx` 的 `WithMetadata`/`KV`），而非拼进 message。原因：日志聚合系统按 message 分组，若 message 含用户 ID、时间戳等变量，会产生高基数分组、破坏聚合与告警。

```go
// ✗ WRONG — message 含变量，高基数
errno.ErrUserNotFound.WithMessage(fmt.Sprintf("user %d not found", userID))

// ✓ GOOD — message 静态模板，变量放 metadata
errno.ErrUserNotFound.WithMetadata(map[string]any{"user_id": userID})
// 或经 slog 结构化属性输出变量
slog.ErrorContext(ctx, "failed to get user", "error", err, "user_id", userID)
```

---

## 5. Code Generation Template

When generating a new API handler, use this pattern:

```go
package handler

import (
    "log/slog"
    "net/http"

    "github.com/gin-gonic/gin"
    "github.com/onexstack/onexstack/pkg/errorsx"
    "github.com/onexstack/miniblog/internal/pkg/errno"  // project-local errno package
)

func (h *Handler) GetUser(c *gin.Context) {
    userID := c.Param("id")

    user, err := h.biz.GetUser(c.Request.Context(), userID)
    if err != nil {
        // Log the full error internally (may contain sensitive details)
        slog.ErrorContext(c.Request.Context(), "failed to get user", "error", err, "user_id", userID)

        // Return only safe error info to the client
        c.JSON(http.StatusNotFound, gin.H{
            "code":    errno.ErrUserNotFound.Code(),
            "message": "User not found.",
        })
        return
    }

    c.JSON(http.StatusOK, gin.H{
        "data": user,
    })
}
```

### gRPC Variant

```go
import (
    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/status"
)

func (s *Server) GetUser(ctx context.Context, req *pb.GetUserRequest) (*pb.GetUserResponse, error) {
    user, err := s.biz.GetUser(ctx, req.Id)
    if err != nil {
        st := status.New(codes.NotFound, "User not found.")
        // Attach the business error code via gRPC metadata/details if needed
        return nil, st.Err()
    }
    return &pb.GetUserResponse{User: user}, nil
}
```

---

## 6. Related Resources

- **errorsx package**: `onexstack/onexstack/pkg/errorsx` — provides `ErrorX` type, `WithMessage()`, `Code()`, and error wrapping; use `harness convention errorsx` to view full design
- **Project errno**: generated into `internal/pkg/errno/` per project — defines `errno.ErrXXX` sentinel errors
- Reference: [Tencent Cloud API 3.0 error code specification](https://github.com/onexstack/miniblog/blob/feature/s08/docs/devel/zh-CN/conversions/error_code.md)
