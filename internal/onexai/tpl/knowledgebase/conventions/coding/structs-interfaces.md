---
use: structs-interfaces
title: Structs & Interfaces Design
short: 'Get struct & interface design conventions: small interfaces, consumer-side definition, and abstraction'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Structs & Interfaces Conventions (Go 结构体与接口设计规范)

Structs and interfaces are the fundamental building blocks of Go programs. Their design determines abstraction quality, testability, and maintainability. Go's interface model is unique — implicit satisfaction, small interfaces, and consumer-side definition — and following these idioms is essential.

## Why Structs & Interfaces Conventions Matter

| Problem | Description |
|---|---|
| Bloated interfaces | Large interfaces create tight coupling and make mocking impossible |
| Premature interfaces | Interfaces defined before a real need exists add indirection without value |
| Wrong interface ownership | Producer-defined interfaces force all consumers into one pattern |
| Incorrect receiver choice | Pointer vs value receiver choice affects correctness and performance |
| Missing compile-time checks | Without `var _ Interface = (*Type)(nil)`, interface compliance is unverified |

---

## Core Principles (建议)

| # | Rule | Details |
|---|---|---|
| 1 | Accept interfaces, return structs | Functions accept abstractions, return concrete types |
| 2 | Define interfaces on the consumer side | The package USING the interface defines it, not the package implementing it |
| 3 | Keep interfaces small | 1-3 methods; compose larger interfaces from smaller ones |
| 4 | Avoid premature interfaces | Only extract an interface when you have at least two implementations or a clear testing need |
| 5 | Design useful zero values | A struct's zero value should be immediately usable |
| 6 | Use compile-time interface checks | `var _ MyInterface = (*MyType)(nil)` |
| 7 | Don't embed interfaces from external packages | Define your own small interface with only the methods you actually call |
| 8 | Always use comma-ok type assertions | `v, ok := x.(T)` — never `v := x.(T)` unless you want a panic |
| 9 | Prefer generics over `any` | When the type set is known and finite, generics preserve type safety |

---

## Accept Interfaces, Return Structs

```go
// ✓ Good — accepts interface, returns concrete type
func NewUserService(repo UserRepository) *UserService {
    return &UserService{repo: repo}
}

// ✓ Good — consumer defines the interface it needs
type UserRepository interface {
    FindByID(ctx context.Context, id string) (*User, error)
}
```

---

## Consumer-Side Interface Definition

The package that USES the interface should define it — not the package that implements it:

```go
// ✓ Good — package 'orderservice' defines what it needs
package orderservice

type userRepository interface { // unexported — package-scoped
    FindByID(ctx context.Context, id string) (*User, error)
}

type OrderService struct {
    users userRepository // any type with FindByID works
}

// ✗ Bad — package 'userstore' defines an interface that consumers must use
package userstore

type UserRepository interface { // exported — forces all consumers
    FindByID(ctx context.Context, id string) (*User, error)
    Create(ctx context.Context, u *User) error
    Update(ctx context.Context, u *User) error
    Delete(ctx context.Context, id string) error
    List(ctx context.Context) ([]*User, error) // bloated interface
}
```

---

## Small Interfaces & Composition

```go
// ✓ Good — small, focused interfaces compose naturally
type Reader interface {
    Read(p []byte) (n int, err error)
}

type Writer interface {
    Write(p []byte) (n int, err error)
}

type ReadWriter interface {
    Reader
    Writer
}

// ✗ Bad — one large interface
type FileHandler interface {
    Read(p []byte) (n int, err error)
    Write(p []byte) (n int, err error)
    Close() error
    Seek(offset int64, whence int) (int64, error)
    Stat() (os.FileInfo, error)
    Sync() error
}
```

---

## Compile-Time Interface Checks

```go
// ✓ Good — compile-time verification that *Handler implements HandlerInterface
var _ HandlerInterface = (*Handler)(nil)

// This produces a compile error if Handler doesn't satisfy the interface.
// Use this pattern for all exported interface implementations.
```

---

## Pointer vs Value Receivers — Decision Table

| Situation | Use | Why |
|---|---|---|
| Method must modify receiver | Pointer `*T` | Value receivers cannot mutate |
| Receiver is large struct | Pointer `*T` | Avoid copying large structs |
| Receiver contains mutex/channel | Pointer `*T` | These types must not be copied |
| Receiver is small and immutable | Value `T` | Safe and allocation-free |
| Type is `map`, `func`, `chan` | Value `T` | These are already reference types |
| Consistency across method set | Pointer `*T` | Don't mix pointer and value receivers on the same type |

---

## Struct Embedding

```go
// ✓ Good — embedding for interface composition
type ReadWriter struct {
    io.Reader // embedded
    io.Writer // embedded
}

// ✓ Good — embedding for default implementations
type AdminUser struct {
    User              // inherits User fields and methods
    Permissions []string
}

// ⚠️ Caution — use named fields when semantics are ambiguous
type Order struct {
    CreatedBy User   // clear: the user who created this order
    AssignedTo User  // clear: assigned to a different user
}
```

---

## Type Assertions & Type Switches

```go
// ✓ Good — comma-ok type assertion (safe)
if s, ok := v.(fmt.Stringer); ok {
    fmt.Println(s.String())
}

// ✗ Bad — unguarded type assertion (panics on mismatch)
s := v.(fmt.Stringer) // PANIC if v doesn't implement Stringer

// ✓ Good — type switch
switch v := x.(type) {
case nil:
    // handle nil
case int:
    fmt.Println("integer:", v)
case string:
    fmt.Println("string:", v)
default:
    fmt.Printf("unknown type: %T\n", v)
}
```

---

## Generics vs `any`

```go
// ✓ Good — generics preserve type safety
func First[T any](slice []T) (T, bool) {
    if len(slice) == 0 {
        var zero T
        return zero, false
    }
    return slice[0], true
}

// ✗ Bad — any loses type information, requiring assertion
func FirstAny(slice []any) (any, bool) {
    // caller must type-assert the result
    if len(slice) == 0 {
        return nil, false
    }
    return slice[0], true
}
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Interface defined with implementer | Define interface on consumer side |
| Large interface (>5 methods) | Split into smaller, focused interfaces |
| Returning unexported type from exported interface | Export the type or return the interface |
| Mixing pointer and value receivers | Be consistent; prefer pointer receivers for mutable types |
| Missing compile-time interface check | Add `var _ MyInterface = (*MyType)(nil)` |
| Using `any` when type is known | Use generics for type-safe APIs |
| Embedding external interfaces | Define your own small interface |

> **Level:** 建议 (Recommended). Following these patterns leads to decoupled, testable Go code. Deviations are allowed with documented justification.
