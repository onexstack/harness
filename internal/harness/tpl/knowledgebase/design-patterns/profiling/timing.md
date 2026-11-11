# 计时 (Timing Functions) — 性能剖析

## 意图 (Intent)
测量函数/代码块耗时，用于定位性能瓶颈。

## 适用场景 (When to use)
- 快速定位慢函数、观测延迟。
- 调试性能回归。

## 不适用 / 反模式 (When NOT to use)
- 生产环境高频计时日志 → 开销与噪音，用 metrics/tracing 代替。
- 用 `time.Now()` 手动相减散落各处 → 用 defer 封装更整洁。

## Go 惯用实现 (Go Idiom)
```go
// defer 封装计时：进入即记开始，退出即打印耗时。
func track(name string) func() {
    start := time.Now()
    return func() {
        log.Printf("%s took %v", name, time.Since(start))
    }
}

func handler() {
    defer track("handler")() // 注意末尾的 () 立即执行返回的闭包
    // ...
}
```

## 交叉引用 (See also)
- `harness convention benchmark`（pprof/benchstat 而非打印计时）
