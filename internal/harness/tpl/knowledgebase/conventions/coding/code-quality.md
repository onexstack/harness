---
use: code-quality
title: Code Quality & Signal Hygiene
short: 'MANDATORY: ptr.From/FromOr instead of nil guards, no redundant defensive checks, no meaningless strings.TrimSpace, protobuf @gotags and thin handlers'
group: Coding Standards
---

The specification documents have been processed into AI-friendly content

# Code Quality & Signal Hygiene (代码质量与有效信号)

> **Level**: 强制 (Mandatory) | **Scope**: All Go services and generated projects | **Rule**: Every branch must be able to decide something.

Code that checks a condition which cannot be false is not defensive — it is noise. It hides the checks that matter, inflates review time, and makes readers believe a contract is weaker than it is. These rules keep only the checks that carry information.

## Scope and Vocabulary

- **信任边界 (trust boundary)**: user input (HTTP/CLI), external API/SDK responses, configuration files, and database reads. Values crossing a trust boundary get validated.
- **内部契约 (internal contract)**: values validated by the constructor, produced in the same function, or guaranteed by the store/biz layer. These do not get re-validated at every call site.
- **归一化一次 (normalize once)**: when free-form text must tolerate surrounding spaces, call `strings.TrimSpace` once at the entry point, write the normalized value back, and use it everywhere afterwards.

`safety` stays responsible for runtime hazards (nil interface, slice aliasing, defer in loops, numeric overflow). This convention decides **whether a check should exist at all**.

## Rule 1 (Mandatory): No Nil Guards Around Dereference

Use `github.com/onexstack/onexstack/pkg/ptr` instead of hand-written guards. `ptr.From` returns the zero value when the pointer is nil; `ptr.FromOr` returns the supplied default. Both are nil-safe.

```go
// ✗ nil guard that only re-implements ptr.From
var reasoning bool
if req.Generation.Reasoning != nil {
    reasoning = *req.Generation.Reasoning
}

// ✓
reasoning = ptr.From(req.Generation.Reasoning)
```

```go
// ✗ nil guard that only re-implements ptr.FromOr
reasoning := b.deps.DefaultReasoning
if req.Generation.Reasoning != nil {
    reasoning = *req.Generation.Reasoning
}

// ✓
reasoning = ptr.FromOr(req.Generation.Reasoning, b.deps.DefaultReasoning)
```

**A pointer the contract guarantees non-nil is dereferenced directly.** Do not wrap it in `ptr.From` to look safe; that erases the contract.

```go
// ✓ svc is built by the constructor and is never nil
name := svc.Name
```

### PATCH semantics are the exception

A nil optional field in an update request means “not provided — keep the old value”. That is a real decision, not a redundant guard, and must stay:

```go
// ✓ PATCH: only overwrite when the caller supplied the field
if p.Name != nil {
    room.Name = *p.Name
}

// ✓ PATCH: only write the map key when the caller supplied the column
if p.Name != nil {
    updates["name"] = *p.Name
}
```

Replacing these with `room.Name = ptr.From(p.Name)` would clear the old value on every partial update. The same applies to map keys: writing the zero value creates a key that did not exist before.

## Rule 2 (Mandatory): Pointer Construction and Comparison

Do not hand-roll pointer helpers. Use the package:

| Need | Use |
|---|---|
| Create a pointer | `ptr.To(v)` |
| Dereference, nil → zero value | `ptr.From(p)` |
| Dereference, nil → default | `ptr.FromOr(p, def)` |
| Compare two pointers | `ptr.Equal(a, b)` |
| Compare pointer with value | `ptr.EqualTo(p, v)` |
| Map a non-nil value | `ptr.Map(p, f)` |
| Shallow copy | `ptr.Clone(p)` / `ptr.CloneBy(p, f)` |
| Nil test when a test is genuinely needed | `ptr.IsNil(p)` / `ptr.IsNotNil(p)` |

```go
// ✗ temporary variable just to take its address
params := model.JobParams(*rq.Params)
jobM.Params = &params

// ✓
jobM.Params = ptr.To(model.JobParams(*rq.Params))
```

The full API table lives in `convention onexstack` (`pkg/ptr`).

## Rule 3 (Mandatory): Delete Redundant Defensive Checks

> **Only write a nil/empty check when the data source can genuinely produce nil/empty.**

Whether a field “might be empty” depends on its **source**, not its type. A `string` field fed by a loader that guarantees non-empty values needs no check.

| Data source | Check needed? | Why |
|---|---|---|
| External API response, optional field | Yes | The remote contract permits nil/empty at any time |
| User input / HTTP / CLI parameters | Yes | Parameter validation is business logic |
| Public function parameters | Yes | The function does not control its callers |
| External API response, required field | No | The contract guarantees a value |
| Internal store/biz returned data | Usually no | The lower layer owns data completeness |
| Value constructed in the current function | No | Its fields are fully controlled here |
| Assigning a default to an optional field | Yes | Defaulting is real behavior, not a guard |

Before adding `if field == ""`, ask:

```text
1. Where does the value come from?
   ├── external API / SDK → optional? → check
   ├── user input → check
   └── internal store / just constructed → continue

2. Does the source contract guarantee a value?
   ├── yes → no check
   └── no / unknown → continue

3. If I remove the check, what is the worst case?
   ├── blank output → accept, remove the check
   ├── wrong business result → keep the check
   └── panic / nil dereference → keep the check, or fix the source
```

**Fix the source, not every call site.** If a store returns records missing required fields, repair the store. If a slice always contains names, express that in the type or the constructor instead of checking each element.

```go
// ✗ names come from a validated caller; Skills().Get guarantees a record on nil error
for _, name := range names {
    if name == "" {
        continue
    }
    if record, err := resources.Skills().Get(ctx, where.F("name", name)); err == nil && record != nil {
        out = append(out, record)
    }
}

// ✓
for _, name := range names {
    record, err := resources.Skills().Get(ctx, where.F("name", name))
    if err != nil {
        continue
    }
    out = append(out, record)
}
```

Keep `record != nil` only if the store contract allows `(nil, nil)`. Verify the contract before deleting it.

## Rule 4 (Mandatory): No Meaningless `strings.TrimSpace`

Identifiers, names, enums, IDs, and paths are matched verbatim. If the caller sends surrounding whitespace, that is invalid input — reject it, do not silently repair it.

```go
// ✗ hides a malformed identifier behind a trim
if strings.TrimSpace(name) == "" {
    continue
}

// ✓ whitespace is part of the value and makes it invalid
if name == "" || name != strings.TrimSpace(name) {
    return errInvalidName
}
```

When a field genuinely accepts free-form text, normalize it **once at the entry point** and reuse the result:

```go
// ✓ normalize once, then test the normalized value
trimmed := strings.TrimSpace(raw)
if trimmed == "" {
    return errEmptyInput
}
// use trimmed from here on
```

Do **not** replace `strings.TrimSpace(x) == ""` with `x == ""` mechanically: a whitespace-only value would then become valid. Do not scatter `TrimSpace` through business logic; the boundary owns normalization.

Rendering and parsing code that tests “is this line blank?” is presentation logic, not validation. Keep the trim and document the exception with a suppression comment:

```go
// harness:ignore code-quality-r04: blank-line detection in transcript rendering
if strings.TrimSpace(line) == "" {
    ...
}
```

## Rule 5 (Mandatory): Protobuf `@gotags` and Thin Handlers

Every new resource API is generated with `harness create api`; do not hand-write files the generator owns. Generated protobuf request fields used by an HTTP transport must carry binding tags:

```proto
message GetPostRequest {
  // @gotags: uri:"postID"
  string postID = 1;
}

message ListPostRequest {
  // @gotags: form:"offset"
  int64 offset = 1;
  // @gotags: form:"limit"
  int64 limit = 2;
}
```

`json` tags are added only when the default protobuf JSON mapping is not what the API needs.

Handlers stay thin and follow the generated template (`internal/harness/tpl/project/internal/apiserver/handler/gin`):

- `handler.go` defines `Handler{biz, val}` and registers routes from `init()`.
- Each method is a short pass-through to `core.HandleJSONRequest`, `core.HandleUriRequest`, `core.HandleQueryRequest`, or `core.HandleAllRequest`.
- Request binding, validation, and error rendering stay in `core`; do not hand-write `ShouldBind` or a response envelope in the handler.

`init()` is allowed **only** for route self-registration here. Resource initialization still follows `convention design-patterns`, which prohibits `init()`.

## Machine Checks and Suppression

Two rules are deterministic and run through `harness convention check`:

| Rule | Check | What it reports |
|---|---|---|
| `code-quality-r01` | `go_ast:ptr-if-deref` | `if p != nil { v = *p }` that can be replaced by `ptr.From`/`ptr.FromOr` |
| `code-quality-r04` | `go_ast:trimspace-empty` | `strings.TrimSpace(x) == ""` / `!= ""` used as an emptiness test |

The checks are deliberately conservative: they skip PATCH-style guards, `_test.go`, generated files, and non-comparable forms. A legitimate exception is documented in place:

```go
// harness:ignore code-quality-r04: blank-line detection
```

Run them locally (other conventions may have their own findings, so scope the run to these two rules):

```bash
harness convention check --rules code-quality-r01,code-quality-r04 --fail-on-findings ./internal ./cmd
```

## Migration Notes

1. **Never bulk-replace PATCH guards.** Nil means “keep the old value”; `ptr.From` writes a zero value.
2. **Never bulk-replace `TrimSpace(x) == ""` with `x == ""`.** Hoist the trim and reuse it, reject whitespace input, or suppress with a reason.
3. **Do not add checks to satisfy a reviewer.** If the source guarantees the value, the check is dead code; fix the source or the type.
4. **Proto changes are generated changes.** Update `harness create api` templates first, then regenerate the project.
