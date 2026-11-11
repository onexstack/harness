# 反应器 (Reactor) — 并发

## 意图 (Intent)
单线程事件循环多路复用多个事件源，事件到达时分派给对应处理器。

## 适用场景 (When to use)
- 高并发 I/O（网络服务器、事件驱动框架）。
- 单循环处理多个连接，避免每连接一线程。

## 不适用 / 反模式 (When NOT to use)
- 处理器有阻塞/CPU 密集操作 → 阻塞事件循环，需迁出到 worker pool。
- 简单少量连接 → 每连接一 goroutine 更简单。

## Go 惯用实现 (Go Idiom)
```go
// Go 的 netpoll + goroutine 已内置反应器模型；显式反应器用 select 多路复用。
for {
    select {
    case msg := <-input:
        handle(msg)
    case <-stop:
        return
    }
}
```

## 交叉引用 (See also)
- [[broadcast]]、`harness convention concurrency`
