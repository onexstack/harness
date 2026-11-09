# 策略 (Strategy) — 行为型

## 意图 (Intent)
把一族可互换算法封装成接口，让算法在运行时独立于客户端切换。

## 适用场景 (When to use)
- 同一操作有多种算法（排序、压缩、支付、限流）。
- 需要运行时或按配置切换算法。

## 不适用 / 反模式 (When NOT to use)
- 只有一种实现 → 直接写，别为未来过度抽象。
- 算法差异极小 → 用配置参数即可，无需接口族。

## Go 惯用实现 (Go Idiom)
```go
type PaymentStrategy interface {
    Pay(amount int) error
}

type CreditCard struct{}
func (CreditCard) Pay(amount int) error { /* ... */ return nil }

type WeChat struct{}
func (WeChat) Pay(amount int) error { /* ... */ return nil }

// 构造时注入策略，运行时切换。
type Order struct{ strategy PaymentStrategy }

func (o *Order) Checkout(amount int) error { return o.strategy.Pay(amount) }

order := &Order{strategy: CreditCard{}}
order.Checkout(99)
order.strategy = WeChat{}
order.Checkout(199)
```

## 交叉引用 (See also)
- [[state]]、[[bridge]]
