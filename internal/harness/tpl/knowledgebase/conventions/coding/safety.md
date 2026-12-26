---
use: safety
title: Safety & Defensive Coding
short: 'Get Go safety conventions: nil traps, panic prevention, and defensive coding'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Safety Conventions (Go 防御性编码规范)

Safety prevents programmer mistakes — bugs, panics, and silent data corruption in normal code. Security handles attackers; safety handles ourselves.

## Why Safety Conventions Matter

| Problem | Description |
|---|---|
| Nil interface trap | Typed nil pointer in an interface is not `== nil`, causing unexpected nil-check failures |
| Nil map write panics | Writing to an uninitialized map causes runtime panic |
| Append aliasing | `append` may reuse the backing array, causing two slices to silently corrupt each other |
| Implicit numeric truncation | `int64` to `int32` conversion wraps around with zero error or warning |
| Float comparison | `0.1 + 0.2 != 0.3` in floating point arithmetic |
| Defer in loops | `defer` runs at function exit, not loop iteration — causes resource leaks |
| Defensive copy omissions | Callers can mutate internal data structures if you return references |

---

## Best Practices Summary (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Prefer generics over `any` | When type set is known, compiler catches mismatches instead of runtime panics |
| 2 | Always use safe type assertions | Comma-ok form: `v, ok := x.(T)` |
| 3 | Typed nil pointer in interface is NOT `== nil` | The type descriptor makes it non-nil |
| 4 | Never write to nil map | Always initialize before use |
| 5 | Be aware of append aliasing | Full slice expression forces new allocation |
| 6 | Return defensive copies from exported functions | Callers must not mutate your internals |
| 7 | `defer` runs at function exit, not loop iteration | Extract loop body to a helper function |
| 8 | Check integer conversions for overflow | `int64` to `int32` wraps silently |
| 9 | Use epsilon for float comparison | Floating point arithmetic is not exact |
| 10 | Design useful zero values | Nil map fields panic on first write; use lazy init or constructors |

---

## The Nil Interface Trap (强制)

Interfaces store (type, value). An interface is `nil` only when BOTH are nil. Returning a typed nil pointer sets the type descriptor, making it non-nil:

```go
// ✗ Dangerous — interface{type: *MyHandler, value: nil} is not == nil
func getHandler() http.Handler {
    var h *MyHandler // nil pointer
    if !enabled {
        return h // interface{type: *MyHandler, value: nil} != nil
    }
    return h
}

// ✓ Good — return nil explicitly
func getHandler() http.Handler {
    if !enabled {
        return nil // interface{type: nil, value: nil} == nil
    }
    return &MyHandler{}
}
```

---

## Nil Map, Slice, and Channel Behavior

| Type | Index into nil | Write to nil | Len/Cap of nil | Range over nil |
|---|---|---|---|---|
| Map | Zero value | **panic** | 0 | 0 iterations |
| Slice | **panic** | **panic** | 0 | 0 iterations |
| Channel | Blocks forever | Blocks forever | 0 | Blocks forever |

```go
// ✗ Bad — nil map panics on write
var m map[string]int
m["key"] = 1 // panic: assignment to entry in nil map

// ✓ Good — initialize with make or literal
m := make(map[string]int)

// ✓ Good — lazy-init pattern in struct methods
func (r *Registry) Add(name string, val int) {
    if r.items == nil {
        r.items = make(map[string]int)
    }
    r.items[name] = val
}
```

---

## Slice Aliasing — The Append Trap

`append` reuses the backing array if capacity allows. Both slices then share memory:

```go
// ✗ Dangerous — a and b share backing array
a := make([]int, 3, 5)   // len=3, cap=5
b := append(a, 4)         // len=4, cap=5 — still same backing array!
b[0] = 99                 // also modifies a[0]!

// ✓ Good — full slice expression forces new allocation
b := append(a[:len(a):len(a)], 4) // new backing array
```

---

## Defensive Copying

```go
// ✓ Good — return a copy, not the internal reference
type Store struct {
    items []Item
}

func (s *Store) Items() []Item {
    // ✗ Bad: return s.items (caller can mutate)
    // return s.items

    // ✓ Good: return a copy
    result := make([]Item, len(s.items))
    copy(result, s.items)
    return result
}
```

---

## Defer in Loops — Resource Leak

```go
// ✗ Bad — all files close only when outer function returns
func ReadFiles(paths []string) error {
    for _, path := range paths {
        f, err := os.Open(path)
        if err != nil {
            return err
        }
        defer f.Close() // DEFERRED until function exit — leaks file handles!
        process(f)
    }
    return nil
}

// ✓ Good — extract loop body to a function
func ReadFiles(paths []string) error {
    for _, path := range paths {
        if err := readFile(path); err != nil {
            return err
        }
    }
    return nil
}

func readFile(path string) error {
    f, err := os.Open(path)
    if err != nil {
        return err
    }
    defer f.Close() // closes when readFile returns
    return process(f)
}
```

---

## Numeric Safety

### Integer Overflow

```go
// ✗ Bad — silently wraps around
var val int64 = 3_000_000_000
i32 := int32(val) // -1294967296 (silent wraparound!)

// ✓ Good — check bounds before converting
if val > math.MaxInt32 || val < math.MinInt32 {
    return fmt.Errorf("value %d overflows int32", val)
}
i32 := int32(val)
```

### Float Comparison

```go
// ✗ Bad — floating point arithmetic is not exact
var a, b, c float64 = 0.1, 0.2, 0.3
a+b == c // false!

// ✓ Good — use epsilon comparison
const epsilon = 1e-9
math.Abs((a+b)-c) < epsilon // true
```

### Division by Zero

```go
// ✓ Good — guard integer division
func safeDivide(a, b int) (int, error) {
    if b == 0 {
        return 0, errors.New("division by zero")
    }
    return a / b, nil
}
```

---

## Zero-Value Design

Design types so zero values are immediately usable — or use constructors:

```go
// ✓ Good — zero value is useful
type Counter struct {
    mu    sync.Mutex
    value int64
}
// Counter{} is usable immediately — sync.Mutex zero value is unlocked

// ✓ Good — constructor for types that need initialization
func NewCache() *Cache {
    return &Cache{
        items: make(map[string]Item),
    }
}
```

---

## Lazy Initialization

```go
// ✓ Good — sync.Once for concurrent-safe lazy init
type Config struct {
    once   sync.Once
    values map[string]string
}

func (c *Config) Get(key string) string {
    c.once.Do(func() {
        c.values = loadConfig()
    })
    return c.values[key]
}
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Returning typed nil from function | Return explicit `nil` when value is nil |
| Writing to nil map | Initialize with `make()` or literal |
| Append without considering aliasing | Use full slice expression `a[:len(a):len(a)]` |
| `defer` inside loop | Extract loop body to function |
| Unchecked integer conversion | Bounds-check before converting |
| Direct float equality | Use epsilon comparison |
| Returning internal references | Return copies from exported functions |
| Nil map field in struct | Lazy-init or use constructor |

## Related Rules

Whether a guard should exist at all is decided by `convention code-quality`: it covers `ptr.From`/`ptr.FromOr`, redundant defensive nil/empty checks, and meaningless `strings.TrimSpace`. This document covers what to do once a guard is genuinely needed.

> **Level:** 强制 (Mandatory). Safety bugs are among the hardest to reproduce. These rules prevent the most common Go runtime panics and silent data corruption patterns.
