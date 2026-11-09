# Future / Promise (Futures & Promises) — 消息

## 意图 (Intent)
异步操作的「结果占位符」：立即返回一个可在未来取值的句柄。

## 适用场景 (When to use)
- 发起异步调用后立即返回，稍后取结果。
- 并行发起多个请求，最后统一等待。

## 不适用 / 反模式 (When NOT to use)
- 同步流程简单 → 直接调用，别引入 future 复杂度。
- 需要取消/超时 → 用 `context` 而非纯 future。

## Go 惯用实现 (Go Idiom)
```go
type Future struct{ ch chan result }
type result struct {
    val string
    err error
}

func DoAsync(fn func() (string, error)) *Future {
    f := &Future{ch: make(chan result, 1)}
    go func() {
        v, err := fn()
        f.ch <- result{v, err}
    }()
    return f
}
func (f *Future) Get(ctx context.Context) (string, error) {
    select {
    case r := <-f.ch:
        return r.val, r.err
    case <-ctx.Done():
        return "", ctx.Err()
    }
}
```

## 交叉引用 (See also)
- [[coroutines]]、[[parallelism]]
