# 状态 (State) — 行为型

## 意图 (Intent)
让对象行为随内部状态变化而变化，把每个状态封装成独立类型，避免大 if/switch 状态机。

## 适用场景 (When to use)
- 对象有多个状态，且状态迁移频繁（订单、连接、审批流）。
- 状态逻辑复杂、易用 switch 堆成一团。

## 不适用 / 反模式 (When NOT to use)
- 状态少且固定 → 简单的 switch 状态机更直观。
- 状态之间强耦合、共享大量数据 → 状态接口可能变臃肿。

## Go 惯用实现 (Go Idiom)
```go
type State interface {
    Name() string
    Handle(ctx *Context, event string) error
}

type Context struct{ state State }

func (c *Context) SetState(s State) { c.state = s }

// 每个状态实现 State，处理事件并负责迁移。
type IdleState struct{}
func (IdleState) Name() string { return "idle" }
func (IdleState) Handle(c *Context, event string) error {
    if event == "start" {
        c.SetState(RunningState{})
    }
    return nil
}
```

## 交叉引用 (See also)
- [[strategy]]（策略是外部可选算法，状态是内部自迁移）
