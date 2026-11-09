# 推/拉 (Push & Pull) — 消息

## 意图 (Intent)
生产端主动推送（push）vs 消费端按需拉取（pull）消息的两种分发模型。

## 适用场景 (When to use)
- Push：低延迟、实时通知，生产端知道消费者。
- Pull：消费者按自己速率取，天然背压（Kafka 消费者即 pull）。

## 不适用 / 反模式 (When NOT to use)
- Push 且消费者慢 → 需要缓冲/背压，否则丢消息或阻塞生产端。
- Pull 且需要即时性 → 轮询延迟。

## Go 惯用实现 (Go Idiom)
```go
// Push：向 channel 写入（带背压的 select）。
select {
case ch <- msg:
case <-ctx.Done():
    return ctx.Err()
}

// Pull：消费者从队列拉取。
for {
    msg, ok := queue.Poll(ctx)
    if !ok {
        return
    }
    handle(msg)
}
```

## 交叉引用 (See also)
- [[pubsub]]、[[producerconsumer]]
