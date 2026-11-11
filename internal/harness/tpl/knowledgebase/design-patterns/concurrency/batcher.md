# 批处理 (Batcher) — 并发

## 意图 (Intent)
把高频的小请求攒成一批，按「数量」或「时间」触发批量处理，摊薄开销。

## 适用场景 (When to use)
- 批量写入数据库、批量调用上游、日志刷盘。
- 单条处理成本高、批量摊销显著。

## 不适用 / 反模式 (When NOT to use)
- 低延迟强需求、不能容忍攒批延迟 → 直接处理。
- 请求量小、攒不满批 → 反而增加延迟无收益。

## Go 惯用实现 (Go Idiom)
```go
type Batcher struct {
    mu      sync.Mutex
    buf     []Item
    size    int
    flush   func([]Item)
}

func (b *Batcher) Add(it Item) {
    b.mu.Lock(); defer b.mu.Unlock()
    b.buf = append(b.buf, it)
    if len(b.buf) >= b.size {
        b.flushLocked()
    }
}

// 另有定时器触发 flush，双条件（数量/时间）都满足即处理。
```

## 交叉引用 (See also)
- [[producerconsumer]]、[[steadystate]]
