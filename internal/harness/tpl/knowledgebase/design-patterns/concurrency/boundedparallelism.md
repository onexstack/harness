# 有界并行 (Bounded Parallelism) — 并发

## 意图 (Intent)
限制同时运行的任务数量，避免无界创建 goroutine 耗尽资源。

## 适用场景 (When to use)
- 大量任务需并行，但并发受限于下游/内存/CPU。
- 防止 goroutine 爆炸、保护下游服务。

## 不适用 / 反模式 (When NOT to use)
- 任务少、天然有界 → 直接 `go` 即可。
- 顺序依赖 → 无需并行。

## Go 惯用实现 (Go Idiom)
```go
g, ctx := errgroup.WithContext(ctx)
g.SetLimit(8) // 最多 8 并发

for _, item := range items {
    item := item
    g.Go(func() error {
        return process(ctx, item)
    })
}
if err := g.Wait(); err != nil {
    log.Printf("batch failed: %v", err)
}
```

## 交叉引用 (See also)
- [[semaphore]]、[[parallelism]]、[[bulkhead]]
