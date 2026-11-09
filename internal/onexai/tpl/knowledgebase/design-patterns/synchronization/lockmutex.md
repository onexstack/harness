# 锁/互斥 (Lock / Mutex) — 同步

## 意图 (Intent)
用互斥锁保护共享可变状态，保证同一时刻只有一个 goroutine 访问。

## 适用场景 (When to use)
- 多个 goroutine 读写同一共享变量/结构。
- 需要保证临界区原子性。

## 不适用 / 反模式 (When NOT to use)
- 可以通过 channel 通信解耦 → 「通过通信共享内存」优于「通过共享内存通信」。
- 拷贝含 Mutex 的 struct → `go vet` 会报 copylocks，必须传指针。
- 锁粒度过大/嵌套锁 → 易死锁，缩小临界区。

## Go 惯用实现 (Go Idiom)
```go
type Counter struct {
    mu sync.Mutex
    n  int
}

func (c *Counter) Inc() {
    c.mu.Lock()
    defer c.mu.Unlock() // defer 确保异常路径也解锁
    c.n++
}
func (c *Counter) Value() int {
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.n
}
```

## 交叉引用 (See also)
- [[readwritelock]]、[[monitor]]
