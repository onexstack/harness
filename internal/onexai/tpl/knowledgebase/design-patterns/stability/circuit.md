# 熔断器 (Circuit Breaker) — 稳定性

## 意图 (Intent)
依赖连续失败时快速失败，停止调用下游，待其恢复后再试探（closed/open/half-open）。

## 适用场景 (When to use)
- 调用不稳定的下游（网络、第三方 API）。
- 防止失败雪崩、保护下游与自身。

## 不适用 / 反模式 (When NOT to use)
- 下游稳定且失败罕见 → 熔断增加复杂度。
- 关键业务不允许快速失败 → 需要降级策略配合。

## Go 惯用实现 (Go Idiom)
```go
// 常用成熟库：github.com/sony/gobreaker
cb := gobreaker.NewCircuitBreaker(gobreaker.Settings{
    Name:        "downstream",
    MaxRequests: 1,                    // half-open 试探数
    Interval:    60 * time.Second,
    Timeout:     30 * time.Second,     // open -> half-open
    ReadyToTrip: func(counts gobreaker.Counts) bool {
        return counts.ConsecutiveFailures > 5
    },
})

result, err := cb.Execute(func() (any, error) {
    return callDownstream(ctx)
})
```

## 交叉引用 (See also)
- [[retrier]]、[[bulkhead]]、[[cascadingfailures]]
