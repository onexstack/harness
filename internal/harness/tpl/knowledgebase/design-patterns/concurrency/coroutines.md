# 协程 (Coroutines) — 并发

## 意图 (Intent)
用轻量级执行单元实现并发；在 Go 中即 goroutine。

## 适用场景 (When to use)
- 需要并发/并行执行的任务。
- I/O 密集、需要大量并发连接。

## 不适用 / 反模式 (When NOT to use)
- 忘记管理 goroutine 生命周期 → 泄漏（见 concurrency 规范）。
- 用裸 goroutine 竞态共享变量 → 用 channel 或锁保护。

## Go 惯用实现 (Go Idiom)
```go
// goroutine 是 Go 的轻量协程；用 errgroup 管理生命周期与错误。
g, ctx := errgroup.WithContext(ctx)

g.Go(func() error { return fetchA(ctx) })
g.Go(func() error { return fetchB(ctx) })

if err := g.Wait(); err != nil {
    return fmt.Errorf("fetch: %w", err)
}
```

## 交叉引用 (See also)
- `harness convention concurrency`（goroutine 所有权与优雅关闭）
