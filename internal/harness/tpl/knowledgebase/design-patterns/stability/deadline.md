# 截止时间 (Deadline) — 稳定性

## 意图 (Intent)
给操作设置整体时间上限，超时即取消，避免无限等待。

## 适用场景 (When to use)
- 任何外部调用、跨服务调用、长任务。
- 需要保证响应延迟上限。

## 不适用 / 反模式 (When NOT to use)
- 任务天然无限（如守护进程）→ 只对单个操作设 deadline。
- 硬编码极短超时导致正常请求误杀 → 按 p99 合理设定。

## Go 惯用实现 (Go Idiom)
```go
// context.WithTimeout 设截止时间；WithDeadline 设具体时刻。
ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
defer cancel()

resp, err := client.Do(req.WithContext(ctx))
if err != nil {
    return fmt.Errorf("call: %w", err)
}
```

## 交叉引用 (See also)
- `harness convention context`、[[failfast]]、[[steadystate]]
