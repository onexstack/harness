---
use: concurrency
title: Concurrency Conventions
short: 'Get Go concurrency conventions: goroutine ownership, channel patterns, and race avoidance'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Concurrency Conventions (Go 并发规范)

Go's concurrency model is built on goroutines and channels. Goroutines are cheap but not free — every goroutine is a resource that must be managed. The goal is structured concurrency: every goroutine has a clear owner, a predictable exit, and proper error propagation.

## Why Concurrency Conventions Matter

| Problem | Description |
|---|---|
| Goroutine leaks | Fire-and-forget goroutines without stop mechanisms accumulate until OOM |
| Race conditions | Unprotected shared state causes silent data corruption |
| Deadlocks | Channel/mutex misordering blocks goroutines indefinitely |
| Unbounded spawning | No concurrency limits can exhaust system resources |
| Missing cancellation | Uncancelable goroutines waste CPU after caller is done |

---

## Core Principles (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Every goroutine MUST have a clear exit | Provide a stop mechanism: context, done channel, or WaitGroup |
| 2 | Share memory by communicating | Channels transfer ownership explicitly; mutexes protect shared state but make ownership implicit |
| 3 | Send copies, not pointers on channels | Sending pointers creates invisible shared memory, defeating the purpose of channels |
| 4 | Only the sender closes a channel | Closing from the receiver side panics if the sender writes after close |
| 5 | Specify channel direction | Use `chan<-` and `<-chan` so the compiler prevents misuse at build time |
| 6 | Default to unbuffered channels | Larger buffers mask backpressure; use only with measured justification |
| 7 | Always include `ctx.Done()` in select | Without it, goroutines leak after caller cancellation |
| 8 | Avoid repeated `time.After` in hot loops | Each call allocates a timer; use `time.NewTimer` + `Reset` for long-running loops |
| 9 | Track goroutine leaks in tests | Use `go.uber.org/goleak` to detect leaked goroutines |

---

## Channel vs Mutex vs Atomic — Decision Table

| Scenario | Use | Why |
|---|---|---|
| Passing data between goroutines | Channel | Communicates ownership transfer |
| Coordinating goroutine lifecycle | Channel + context | Clean shutdown with select |
| Protecting shared struct fields | `sync.Mutex` / `sync.RWMutex` | Simple critical sections |
| Simple counters, flags | `sync/atomic` | Lock-free, lower overhead |
| Many readers, few writers on a map | `sync.Map` | Optimized for read-heavy workloads |
| Caching expensive computations | `sync.Once` / `singleflight` | Execute once or deduplicate |

**Warning:** Concurrent map read/write causes a hard crash (`fatal error: concurrent map read and map write`). Never access a map from multiple goroutines without synchronization.

---

## WaitGroup vs errgroup

| Need | Use | Why |
|---|---|---|
| Wait for goroutines, errors not needed | `sync.WaitGroup` | Fire-and-forget |
| Wait + collect first error | `errgroup.Group` | Error propagation |
| Wait + cancel siblings on first error | `errgroup.WithContext` | Context cancellation on error |
| Wait + limit concurrency | `errgroup.SetLimit(n)` | Built-in worker pool |

---

## Sync Primitives Quick Reference

| Primitive | Use case | Key notes |
|---|---|---|
| `sync.Mutex` | Protect shared state | Keep critical sections short; NEVER hold across I/O |
| `sync.RWMutex` | Many readers, few writers | Never upgrade RLock to Lock (deadlock) |
| `sync/atomic` | Simple counters, flags | Prefer typed atomics: `atomic.Int64`, `atomic.Bool` |
| `sync.Map` | Concurrent map, read-heavy | Use `RWMutex` + map when writes dominate |
| `sync.Pool` | Reuse temporary objects | Always `Reset()` before `Put()`; reduces GC pressure |
| `sync.Once` | One-time initialization | Go 1.21+: `OnceFunc`, `OnceValue`, `OnceValues` |
| `sync.WaitGroup` | Waiting for simple goroutines | Call `Add` before `go` — `Wait` may return early otherwise |
| `x/sync/singleflight` | Deduplicate concurrent calls | Cache stampede prevention |
| `x/sync/errgroup` | Goroutine group + errors | `SetLimit(n)` replaces hand-rolled worker pools |

---

## Concurrency Checklist — Before Spawning a Goroutine

- [ ] **How will it exit?** — context cancellation, channel close, or explicit signal
- [ ] **Can I signal it to stop?** — pass `context.Context` or done channel
- [ ] **Can I wait for it?** — `sync.WaitGroup` or `errgroup`
- [ ] **Who owns the channels?** — creator/sender owns and closes
- [ ] **Should this be synchronous instead?** — don't add concurrency without measured need

---

## Channel Ownership Patterns

```go
// ✓ Good — explicit ownership: creator owns the channel
func NewWorker(ctx context.Context) <-chan Result {
    ch := make(chan Result)
    go func() {
        defer close(ch) // sender closes
        for {
            select {
            case <-ctx.Done():
                return
            default:
                ch <- computeResult()
            }
        }
    }()
    return ch
}

// ✗ Bad — receiver closes channel, sender may panic
func BadWorker(in <-chan int, out chan<- int) {
    defer close(out) // WRONG: only sender should close
    // ...
}
```

---

## Worker Pool with errgroup

```go
// ✓ Good — bounded concurrency with error propagation
func ProcessBatch(ctx context.Context, items []Item) error {
    g, ctx := errgroup.WithContext(ctx)
    g.SetLimit(10) // max 10 concurrent workers

    for _, item := range items {
        item := item // capture for Go versions before 1.22
        g.Go(func() error {
            return process(ctx, item)
        })
    }
    return g.Wait()
}
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Fire-and-forget goroutine | Provide stop mechanism (context, done channel) |
| Closing channel from receiver | Only the sender closes |
| `time.After` in hot loop | Reuse `time.NewTimer` + `Reset` |
| Missing `ctx.Done()` in select | Always select on context to allow cancellation |
| Unbounded goroutine spawning | Use `errgroup.SetLimit(n)` or semaphore |
| Sharing pointer via channel | Send copies or immutable values |
| `wg.Add` inside goroutine | Call `Add` before `go` — `Wait` may return early |
| Forgetting `-race` in CI | Always run `go test -race ./...` |
| Mutex held across I/O | Keep critical sections short; release before I/O |

---

## CI Enforcement

```bash
# Always run race detector in CI
go test -race ./...

# Detect goroutine leaks in tests
go test -v ./...  # go.uber.org/goleak integration
```

> **Level:** 强制 (Mandatory). Concurrency bugs are among the hardest to reproduce and debug. These rules must be followed in all projects that use goroutines.
