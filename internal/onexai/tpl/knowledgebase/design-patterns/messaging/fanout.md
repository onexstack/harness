# 扇出 (Fan-Out) — 消息

## 意图 (Intent)
把一个输入源分发给多个并行的消费者/worker 处理。

## 适用场景 (When to use)
- 单个队列分发到多个 worker 并行消费。
- 一条消息触发多个独立处理。

## 不适用 / 反模式 (When NOT to use)
- 每条消息必须顺序处理 → 扇出会乱序。
- 消费者处理结果需聚合 → 配合 fan-in。

## Go 惯用实现 (Go Idiom)
```go
func fanOut(ctx context.Context, in <-chan Job, workers int) {
    var wg sync.WaitGroup
    for w := 0; w < workers; w++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            for j := range in {
                select {
                case <-ctx.Done():
                    return
                default:
                    handle(j)
                }
            }
        }()
    }
    wg.Wait()
}
```

## 交叉引用 (See also)
- [[fanin]]、[[boundedparallelism]]、[[producerconsumer]]
