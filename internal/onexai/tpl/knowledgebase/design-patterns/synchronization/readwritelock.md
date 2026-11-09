# 读写锁 (Read-Write Lock) — 同步

## 意图 (Intent)
允许多个读者并发访问，写者独占；读多写少时提升吞吐。

## 适用场景 (When to use)
- 读操作远多于写操作（缓存、配置、注册表）。
- 读不改变状态，只有写改变状态。

## 不适用 / 反模式 (When NOT to use)
- 写频繁 → 读写锁退化为互斥锁，甚至因锁开销更慢，用 Mutex。
- 临界区极短 → 锁开销主导，收益有限。

## Go 惯用实现 (Go Idiom)
```go
type Cache struct {
    mu sync.RWMutex
    m  map[string]string
}

func (c *Cache) Get(k string) (string, bool) {
    c.mu.RLock()         // 多读并发
    defer c.mu.RUnlock()
    v, ok := c.m[k]
    return v, ok
}

func (c *Cache) Set(k, v string) {
    c.mu.Lock()          // 写独占
    defer c.mu.Unlock()
    c.m[k] = v
}
```

## 交叉引用 (See also)
- [[lockmutex]]、[[semaphore]]
