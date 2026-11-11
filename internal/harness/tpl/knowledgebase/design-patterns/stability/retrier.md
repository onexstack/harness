# 重试 (Retrier) — 稳定性

## 意图 (Intent)
瞬时故障时自动重试，配合退避与超时，提高成功率。

## 适用场景 (When to use)
- 瞬时错误：网络抖动、503、死锁、超时。
- 幂等操作（可安全重复执行）。

## 不适用 / 反模式 (When NOT to use)
- 非幂等操作 → 重试可能重复执行副作用。
- 持续/确定性错误（400、配置错）→ 重试无意义。
- 无限重试 → 必须设上限 + 退避 + 检查 ctx 取消。

## Go 惯用实现 (Go Idiom)
```go
func retry(ctx context.Context, fn func() error, attempts int, backoff time.Duration) error {
    var err error
    for i := 0; i < attempts; i++ {
        if err = fn(); err == nil {
            return nil
        }
        select {
        case <-ctx.Done(): // 必须检查取消
            return ctx.Err()
        case <-time.After(backoff):
            backoff *= 2 // 指数退避
        }
    }
    return fmt.Errorf("retry exhausted: %w", err)
}
```

## 交叉引用 (See also)
- [[circuit]]、[[deadline]]、`harness convention design-patterns`（强制规则：重试必查 ctx）
