# 门面 (Facade) — 结构型

## 意图 (Intent)
为复杂子系统提供统一的简单入口，隐藏内部细节、降低耦合。

## 适用场景 (When to use)
- 多个内部组件协作完成一个用例，调用方只需一个高层方法。
- 屏蔽第三方/内部复杂 API，提供稳定边界。

## 不适用 / 反模式 (When NOT to use)
- 门面变成「上帝对象」塞满无关方法 → 拆分。
- 子系统本就简单 → 无需门面。

## Go 惯用实现 (Go Idiom)
```go
// 复杂子系统。
type AuthService struct{}
func (AuthService) Authenticate(u, p string) (bool, error) { /* ... */ }

type BillingService struct{}
func (BillingService) Charge(uid string, amt int) error { /* ... */ }

type NotifyService struct{}
func (NotifyService) Send(uid, msg string) error { /* ... */ }

// Facade：一次购买流程，屏蔽内部编排。
type Checkout struct{ auth AuthService; billing BillingService; notify NotifyService }

func (c Checkout) Buy(uid, pwd string, amt int) error {
    ok, err := c.auth.Authenticate(uid, pwd)
    if err != nil || !ok { return fmt.Errorf("auth failed: %w", err) }
    if err := c.billing.Charge(uid, amt); err != nil { return err }
    return c.notify.Send(uid, "order placed")
}
```

## 交叉引用 (See also)
- [[adapter]]、[[mediator]]
