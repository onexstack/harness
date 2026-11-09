# 条件变量 (Condition Variable) — 同步

## 意图 (Intent)
让 goroutine 等待某个条件满足后再继续，配合通知避免忙等。

## 适用场景 (When to use)
- 需要「等待直到条件 X 成立」，且等待期间释放锁。
- 广播/唤醒多个等待者。

## 不适用 / 反模式 (When NOT to use)
- 简单的一次性通知 → channel 更符合 Go 习惯（`close(ch)` 或 `ch <- struct{}{}`）。
- 用 `sync.Cond` 前先确认 channel 不能满足；Cond 易误用（必须持有锁 + 循环检查）。

## Go 惯用实现 (Go Idiom)
```go
var (
    mu    sync.Mutex
    cond  = sync.NewCond(&mu)
    ready bool
)

func waitForReady() {
    mu.Lock()
    for !ready { // 循环检查，避免假唤醒
        cond.Wait()
    }
    mu.Unlock()
}

func setReady() {
    mu.Lock()
    ready = true
    cond.Broadcast() // 唤醒所有等待者
    mu.Unlock()
}
```

## 交叉引用 (See also)
- [[lockmutex]]、[[broadcast]]（优先用 channel 广播）
