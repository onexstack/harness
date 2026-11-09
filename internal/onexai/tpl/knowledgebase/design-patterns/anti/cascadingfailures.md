# 级联失败 (Cascading Failures) — 反模式

## 意图 (Intent)
警示反模式：一个节点/依赖故障逐级放大，最终拖垮整个系统（雪崩）。

## 触发机制 (How it happens)
- 某服务变慢 → 上游线程/连接被占满 → 上游也变慢 → 级联蔓延。
- 无超时、无重试上限、无熔断、无隔离，放大单点故障。

## 防御 (How to prevent)
- 每次调用加超时（[[deadline]]）。
- 重试设上限 + 退避 + 检查 ctx（[[retrier]]）。
- 熔断快速失败（[[circuit]]）。
- 隔离故障域（[[bulkhead]]）。
- 限流与背压（[[ratelimiting]]、[[producerconsumer]]）。

## Go 惯用实现 (Go Idiom)
```go
// 反例：无超时、无重试上限，一个慢下游拖垮所有调用方。
func badCall() {
    for {
        _, _ = http.Get("http://slow-downstream") // 可能无限挂起
    }
}

// 正例：超时 + 熔断 + 限流组合防御。
```

## 交叉引用 (See also)
- [[circuit]]、[[bulkhead]]、[[deadline]]、[[retrier]]
