# 舱壁 (Bulkhead) — 稳定性

## 意图 (Intent)
把资源隔离成独立分区，一个分区故障不拖垮整体（隔离故障域）。

## 适用场景 (When to use)
- 保护关键路径不受慢依赖拖累（独立连接池/线程池/worker pool）。
- 多租户或多下游，需要故障隔离。

## 不适用 / 反模式 (When NOT to use)
- 资源充足且单一依赖 → 过度隔离增加成本。
- 隔离过细导致资源利用率低。

## Go 惯用实现 (Go Idiom)
```go
// 每个下游独立的有界 worker pool，慢下游不会占满共享资源。
type Pool struct{ sem chan struct{} }

func NewPool(limit int) *Pool { return &Pool{sem: make(chan struct{}, limit)} }

func (p *Pool) Do(ctx context.Context, fn func() error) error {
    select {
    case p.sem <- struct{}{}:
        defer func() { <-p.sem }()
        return fn()
    case <-ctx.Done():
        return ctx.Err()
    }
}
```

## 交叉引用 (See also)
- [[circuit]]、[[semaphore]]、[[ratelimiting]]
