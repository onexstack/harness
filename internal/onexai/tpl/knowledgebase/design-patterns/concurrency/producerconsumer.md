# 生产者-消费者 (Producer-Consumer) — 并发

## 意图 (Intent)
用有界队列解耦生产者与消费者，平滑速率差异、削峰填谷。

## 适用场景 (When to use)
- 生产与消费速率不匹配、需要缓冲。
- 任务队列、日志管道、数据流水线。

## 不适用 / 反模式 (When NOT to use)
- 无需解耦/缓冲 → 直接调用即可。
- 队列无界会内存失控 → 必须有界并处理背压。

## Go 惯用实现 (Go Idiom)
```go
jobs := make(chan Job, 100) // 有界缓冲

// 生产者
go func() {
    defer close(jobs)
    for _, j := range all {
        jobs <- j
    }
}()

// 消费者（固定数量 worker）
var wg sync.WaitGroup
for w := 0; w < 4; w++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        for j := range jobs {
            handle(j)
        }
    }()
}
wg.Wait()
```

## 交叉引用 (See also)
- [[fanin]]、[[fanout]]、[[batcher]]
