# 扇入 (Fan-In) — 消息

## 意图 (Intent)
把多个输入源合并到一个 channel/流中统一处理。

## 适用场景 (When to use)
- 多个上游汇聚到一个消费者（日志聚合、多数据源合并）。
- 需要统一等待多路结果。

## 不适用 / 反模式 (When NOT to use)
- 各源需要独立处理 → 保持分离即可。
- 需要保留源标识 → 合并时携带来源元数据。

## Go 惯用实现 (Go Idiom)
```go
func fanIn(ctx context.Context, chs ...<-chan int) <-chan int {
    out := make(chan int)
    var wg sync.WaitGroup
    for _, ch := range chs {
        wg.Add(1)
        go func(c <-chan int) {
            defer wg.Done()
            for v := range c {
                select {
                case out <- v:
                case <-ctx.Done():
                    return
                }
            }
        }(ch)
    }
    go func() { wg.Wait(); close(out) }()
    return out
}
```

## 交叉引用 (See also)
- [[fanout]]、[[parallelism]]
