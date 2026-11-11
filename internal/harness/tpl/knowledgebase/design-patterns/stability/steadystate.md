# 稳态 (Steady State) — 稳定性

## 意图 (Intent)
让系统资源占用保持恒定，通过复用连接/对象、限制日志增长、定期清理，避免资源漂移。

## 适用场景 (When to use)
- 长生命周期服务，需恒定内存/连接占用。
- 复用连接池、环形缓冲、日志轮转、缓存上限。

## 不适用 / 反模式 (When NOT to use)
- 短生命周期进程 → 无需稳态维护。
- 过度优化恒定占用而牺牲吞吐。

## Go 惯用实现 (Go Idiom)
```go
// 连接池复用，保持连接数恒定（而非每次新建）。
pool := &sync.Pool{New: func() any { return newConnection() }}
conn := pool.Get().(*Conn)
defer pool.Put(conn)
```

## 交叉引用 (See also)
- [[objectpool]]、[[bulkhead]]、[[deadline]]
