# 广播 (Broadcast) — 并发

## 意图 (Intent)
把一个信号同时通知给多个 goroutine。

## 适用场景 (When to use)
- 关闭信号、配置变更、优雅退出通知所有 worker。
- 一事件多消费者、一次性通知。

## 不适用 / 反模式 (When NOT to use)
- 每个消费者需要独立数据 → 用 pubsub 分发数据，而非广播同一信号。
- 需要重复通知 → 关闭 channel 只能发一次。

## Go 惯用实现 (Go Idiom)
```go
// close(channel) 会同时唤醒所有接收者，是最简广播。
stop := make(chan struct{})
var wg sync.WaitGroup

for i := 0; i < n; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        <-stop // 阻塞，直到被广播
        cleanup()
    }()
}

close(stop) // 广播：所有 goroutine 同时收到
wg.Wait()
```

## 交叉引用 (See also)
- [[observer]]、[[condition]]
