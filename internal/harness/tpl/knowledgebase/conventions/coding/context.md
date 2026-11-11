---
use: context
title: Context Usage Conventions
short: 'Get Go context conventions: cancellation, deadlines, and value propagation'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Context Conventions (Context 使用规范)

`context.Context` is Go's mechanism for propagating cancellation signals, deadlines, and request-scoped values across API boundaries and between goroutines. It ties together every operation that belongs to the same unit of work — from HTTP handler to service to database to external API calls.

## Why Context Conventions Matter

| Problem | Description |
|---|---|
| Context leaks | Not calling `cancel()` causes resource leaks in `WithCancel`/`WithTimeout` |
| Cancellation not propagated | Breaking the context chain means downstream work is uncancelable |
| Wrong context type | Using `context.Background()` mid-request breaks trace correlation and timeouts |
| Key collisions | Using exported string keys causes namespace conflicts between packages |
| Nil contexts | Passing `nil` context causes panics or undefined behavior |

---

## Best Practices Summary (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Same context MUST propagate through entire request lifecycle | HTTP handler → service → DB → external APIs |
| 2 | `ctx` MUST be the first parameter | Always named `ctx context.Context` |
| 3 | NEVER store context in a struct | Pass explicitly through function parameters |
| 4 | NEVER pass `nil` context | Use `context.TODO()` if unsure |
| 5 | `cancel()` MUST be called on all paths | For `WithCancel`/`WithTimeout`/`WithDeadline`, unless ownership of cancel is explicitly returned |
| 6 | `context.Background()` ONLY at top level | `main`, `init`, tests only — never mid-request |
| 7 | Context value keys MUST be unexported types | Prevents collisions between packages |
| 8 | Context values ONLY for request-scoped metadata | Never function parameters disguised as context values |
| 9 | Use `context.WithoutCancel` for background work | Go 1.21+: when work must outlive parent request |
| 10 | Use `context.TODO()` as placeholder | When you know context is needed but caller doesn't provide one yet |

---

## Creating Contexts — Decision Table

| Situation | Use |
|---|---|
| Entry point (main, init, test) | `context.Background()` |
| Function needs context but caller doesn't provide one yet | `context.TODO()` |
| Inside an HTTP handler | `r.Context()` |
| Need cancellation control | `context.WithCancel(parentCtx)` |
| Need a deadline/timeout | `context.WithTimeout(parentCtx, duration)` |
| Background work that must outlive request | `context.WithoutCancel(parentCtx)` |

---

## Context Propagation — The Core Principle

The most important rule: **propagate the same context through the entire call chain**. Cancelling the parent cancels all downstream work automatically.

```go
// ✗ Bad — creates a new context, breaking the chain
func (s *OrderService) Create(ctx context.Context, order Order) error {
    return s.db.ExecContext(context.Background(), "INSERT INTO orders ...", order.ID)
}

// ✓ Good — propagates the caller's context
func (s *OrderService) Create(ctx context.Context, order Order) error {
    return s.db.ExecContext(ctx, "INSERT INTO orders ...", order.ID)
}
```

---

## Cancellation & Timeouts

```go
// ✓ Good — WithCancel with guaranteed cleanup
func ProcessRequest(ctx context.Context) error {
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel() // always called, even on error paths

    return doWork(ctx)
}

// ✓ Good — WithCancel with explicit ownership transfer
func NewWorker(parent context.Context) (func(), error) {
    ctx, cancel := context.WithCancel(parent)
    go s.run(ctx)
    return cancel, nil // caller owns cleanup
}
```

---

## Context Values — Safe Patterns

```go
// ✓ Good — unexported key type prevents collisions
type userIDKey struct{}

func WithUserID(ctx context.Context, id string) context.Context {
    return context.WithValue(ctx, userIDKey{}, id)
}

func UserIDFromContext(ctx context.Context) (string, bool) {
    id, ok := ctx.Value(userIDKey{}).(string)
    return id, ok
}

// ✗ Bad — exported string key can collide
const userIDKey = "userID" // collision risk with other packages
```

---

## HTTP Handler Context Usage

```go
// ✓ Good — propagate r.Context() to all downstream calls
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context() // request-scoped, auto-cancels on client disconnect

    order, err := h.service.GetOrder(ctx, extractOrderID(r))
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(order)
}

// ✗ Bad — discarding the request context
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
    order, err := h.service.GetOrder(context.Background(), extractOrderID(r))
    // lost: cancellation, deadlines, trace context
}
```

---

## Database and External Calls

```go
// ✓ Good — always use *Context variants
rows, err := db.QueryContext(ctx, "SELECT * FROM users WHERE id = ?", userID)
resp, err := httpClient.Do(req.WithContext(ctx))
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Using `context.Background()` mid-request | Propagate the caller's context |
| Forgetting `defer cancel()` | Always call cancel; use `defer` immediately after WithCancel/WithTimeout |
| Storing context in struct | Pass as first function parameter instead |
| Passing `nil` context | Use `context.TODO()` as placeholder |
| Using string type for context keys | Use unexported struct type to prevent collisions |
| Putting business parameters in context | Context is for request metadata only; use function parameters for business data |

---

## Linter Enforcement

Many context pitfalls are caught automatically: `govet`, `staticcheck`. Configure golangci-lint to catch context-related issues.

> **Level:** 强制 (Mandatory). Context is the backbone of request lifecycle management. Incorrect use breaks cancellation, timeouts, and observability across the entire stack.
