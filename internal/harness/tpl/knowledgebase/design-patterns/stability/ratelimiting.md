# 限流 (Rate Limiting) — 稳定性

## 意图 (Intent)
限制单位时间的请求速率，保护系统不过载。

## 适用场景 (When to use)
- API 限流、防刷、保护下游。
- 平滑突发流量。

## 不适用 / 反模式 (When NOT to use)
- 只限制并发数 → 用信号量即可。
- 误伤合法高并发 → 结合业务合理设定配额。

## Go 惯用实现 (Go Idiom)
```go
// golang.org/x/time/rate 令牌桶限流。
limiter := rate.NewLimiter(rate.Limit(100), 10) // 100/s，突发 10

func handle(r *http.Request) error {
    if err := limiter.Wait(ctx); err != nil {
        return err // 超限
    }
    return process(r)
}
```

## 交叉引用 (See also)
- [[bulkhead]]、[[semaphore]]、[[steadystate]]
