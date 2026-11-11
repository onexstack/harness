---
use: misc
title: Miscellaneous Conventions
short: 'Get miscellaneous coding conventions: pointer handling with ptr package, avoiding unnecessary nil/empty checks'
group: Platform & Development
---



The specification documents have been processed into AI-friendly content

# Miscellaneous Code Conventions

## nil Pointer Dereference

The project uniformly uses `github.com/onexstack/onexstack/pkg/ptr` for nil-pointer operations. Hand-written pointer helper functions are prohibited. If a pointer is guaranteed to have a value, dereference directly with `*Name` — do not use the `ptr` package.

### ptr.To — Create a pointer

```go
// Correct
jobM.Params = ptr.To(model.JobParams(*rq.Params))

// Wrong: no hand-written temp-variable address-taking
params := model.JobParams(*rq.Params)
jobM.Params = &params
```

### ptr.From — Safe dereference (returns zero value when nil)

```go
// Correct: reads optional field, uses zero value when nil
name := ptr.From(job.Name)

// Wrong: direct dereference may panic
name := *job.Name
```

### ptr.FromOr — Dereference with custom default

```go
// Returns custom default when pointer is nil
limit := ptr.FromOr(rq.Limit, 10)
```

### ptr.Map — Apply a function to a pointer value

```go
// Applies transform when pointer is non-nil; returns nil when nil
result := ptr.Map(rq.Params, func(p v1.JobParams) model.JobParams {
    return model.JobParams(p)
})
```

### ptr.Equal — Safe comparison of two pointers

```go
if ptr.Equal(a, b) { ... }  // true when both nil or both point to equal values
```

### ptr.Clone — Shallow copy of a pointer

```go
cloned := ptr.Clone(original)  // nil-safe
```

### ptr Package Function Quick Reference

| Function | Signature | Purpose |
|---|---|---|
| `ptr.To` | `func To[T any](v T) *T` | Create a pointer |
| `ptr.From` | `func From[T any](v *T) T` | Safe dereference (nil → zero value) |
| `ptr.FromOr` | `func FromOr[T any](ptr *T, def T) T` | Safe dereference (nil → custom default) |
| `ptr.Map` | `func Map[F, T any](p *F, f func(F) T) *T` | Nil-safe function mapping |
| `ptr.Equal` | `func Equal[T comparable](a, b *T) bool` | Nil-safe equality comparison |
| `ptr.IsNil` | `func IsNil[T any](p *T) bool` | Check if pointer is nil |
| `ptr.IsNotNil` | `func IsNotNil[T any](p *T) bool` | Check if pointer is non-nil |
| `ptr.Clone` | `func Clone[T any](p *T) *T` | Shallow copy (nil → nil) |

### Common Anti-Patterns (Prohibited)

| Anti-Pattern | Explanation | Correct Approach |
|---|---|---|
| Direct `*ptr` without nil check | May panic | Check `if ptr != nil` first |
| Hand-written `&value` instead of `ptr.To()` | Inconsistent | Use `ptr.To(value)` |
| Direct access of proto field `.Name` | Not nil-safe | Use `.GetName()` |
| Passing proto message by value | Violates project convention | Always use pointer |
| Using `&item` inside a loop | Variable address reuse causes bugs | Use `ptr.To(item)` or index access |
| Hand-written temp-variable address-taking | `t := x; p = &t` | `p = ptr.To(x)` |

## Avoid Unnecessary nil/Empty-String Checks

### Problem Description

The codebase contains many `if field == ""` or `if field != ""` checks scattered throughout business logic. Many of these are redundant — the fields being checked are already guaranteed non-empty at their data source. These defensive checks never actually trigger, yet they bloat the code and increase cognitive load.

**Typical code smell:**

```go
for _, a := range res.Agents {
    if a.Name != "" {          // ← a.Name is guaranteed non-empty by the loader
        names = append(names, a.Name)
    }
}

for _, w := range watchers {
    if w.UserName != "" {      // ← on-call system guarantees UserName is non-empty
        names = append(names, w.UserName)
    }
}
```

### Core Principle

> **Only write a nil/empty check when the data source can genuinely produce nil/empty.**
>
> Whether a field "might be empty" depends on its **data source**, not its type. Even a `string` type field does not need checking if its source guarantees non-empty values.

### Decision Table

| Data Source | Check Needed? | Explanation |
|---|---|---|
| **External API response (optional fields)** | Yes | External services may return nil/empty; `*string` + `omitempty` fields can be empty at any time |
| **User input / HTTP request params** | Yes | Valid parameter validation is part of business logic |
| **Function parameters (public functions)** | Yes | Public functions do not control callers; must defend against invalid input |
| **External API response (required fields)** | No | If the API contract guarantees the field has a value, checking is redundant |
| **Internal system returned data** | Usually no | Store/Biz layers should guarantee data completeness |
| **Data just constructed in the current function** | No | Self-constructed structs have fully controlled field values |
| **Assigning default values to optional fields** | Yes | `if x == "" { x = "default" }` is legitimate default-value logic |

### Decision Flowchart

Before writing `if field == ""`, ask three questions:

```text
1. Where does this field's data come from?
   ├── External API / SDK response → Check field definition: is it *string/omitempty?
   ├── User HTTP request → Needs validation
   ├── Internal store/loader/service → Continue below
   └── Just constructed here → No check needed

2. Does the data source have a contract guaranteeing non-empty?
   ├── Yes → No check needed
   └── No / uncertain → Depends on context

3. If I skip the check, what's the worst case?
   ├── Empty string gets concatenated into output (blank display) → Acceptable, no check
   ├── Empty string causes business logic error → Check needed
   └── Empty string causes panic/nil pointer → Check needed
```

### Common Anti-Patterns

| Anti-Pattern | Explanation |
|---|---|
| `for _, x := range list { if x.Name != "" { use(x.Name) } }` | If list comes from internal system and Name always has a value, the if is redundant |
| `if result != "" { use(result) } else { return err }` | If result comes from pure computation and cannot be empty, the else branch is dead code |
| `if obj.Field == "" && obj.OtherField == "" { ... }` | Compound checks on multiple fields that cannot be empty doubles the noise |
| Defensive nil checks on loop iteration variables inside `for` | If slice elements cannot be zero-valued, the check only adds indentation |

### Supplementary Notes

1. **Compile-time safety beats runtime checks.** If a field truly cannot be empty, express it through the type system (e.g., `Name string` rather than `Name *string`) instead of checking at runtime.

2. **Internal API contracts should be enforced at the source.** If a store/loader returns data missing required fields, fix the store/loader rather than adding nil checks at every call site.

3. **Defensive checks on public APIs are reasonable.** Functions exposed to external callers (e.g., HTTP handlers) should validate input — this is normal parameter validation.

4. **The "just to be safe" trap.** Every "just in case" nil check adds a branch that will never execute. Over time, readers cannot distinguish checks that are business-critical from redundant defensive ones, making the code harder to understand and maintain.

5. **切片/映射的声明与字段空值判断是两回事。** 本节针对的是业务字段（`string`/`*string`）的**空值判断**；切片/映射声明遵循 `harness convention coding`——slice 用 `var s []T`（nil 是合法零值），map 仅在写入前 `make`。二者互不冲突。
