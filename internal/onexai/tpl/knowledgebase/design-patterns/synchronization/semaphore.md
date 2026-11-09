# 信号量 (Semaphore) — 同步

## 意图 (Intent)
用计数许可限制同时访问某资源的 goroutine 数量（限流并发）。

## 适用场景 (When to use)
- 限制并发数：数据库连接、下游 API、CPU 密集任务。
- 有界并发（bounded parallelism）的底层机制。

## 不适用 / 反模式 (When NOT to use)
- 只需要「一次性完成全部」→ `errgroup` + `SetLimit` 更简洁。
- 不限流 → 无需信号量。

## Go 惯用实现 (Go Idiom)
```go
// 方案一：带缓冲 channel 作信号量。
sem := make(chan struct{}, 10)
for _, task := range tasks {
    sem <- struct{}{} // 获取许可
    go func(t Task) {
        defer func() { <-sem }() // 释放许可
        process(t)
    }(task)
}

// 方案二：errgroup + SetLimit（推荐）。
g, ctx := errgroup.WithContext(ctx)
g.SetLimit(10)
for _, task := range tasks {
    task := task
    g.Go(func() error { return process(ctx, task) })
}
if err := g.Wait(); err != nil { /* ... */ }
```

## 交叉引用 (See also)
- [[boundedparallelism]]、[[bulkhead]]
