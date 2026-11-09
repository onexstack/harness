# 监视器 (Monitor) — 同步

## 意图 (Intent)
把锁与它保护的数据封装进同一个对象，方法即临界区（对象级互斥）。

## 适用场景 (When to use)
- 有状态对象需要并发安全，且方法天然是操作单元。
- 把「锁 + 状态 + 条件」打包成一个类型。

## 不适用 / 反模式 (When NOT to use)
- 无共享状态 → 不需要锁。
- 需要跨多个对象的一致性 → 单对象 monitor 不够，需更大粒度协调。

## Go 惯用实现 (Go Idiom)
```go
// Go 里 monitor 即「带 Mutex 字段的 struct，方法内加锁」。
type Account struct {
    mu      sync.Mutex
    balance int
}

func (a *Account) Deposit(amount int) {
    a.mu.Lock(); defer a.mu.Unlock()
    a.balance += amount
}

func (a *Account) Withdraw(amount int) error {
    a.mu.Lock(); defer a.mu.Unlock()
    if a.balance < amount {
        return fmt.Errorf("insufficient balance")
    }
    a.balance -= amount
    return nil
}
```

## 交叉引用 (See also)
- [[lockmutex]]、[[condition]]
