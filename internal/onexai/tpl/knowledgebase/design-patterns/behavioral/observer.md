# 观察者 (Observer) — 行为型

## 意图 (Intent)
定义一对多依赖：一个对象状态变化时，自动通知所有订阅者。

## 适用场景 (When to use)
- 事件订阅/通知、发布-订阅、配置热更新广播。
- 解耦事件源与事件处理者。

## 不适用 / 反模式 (When NOT to use)
- 订阅者固定且少 → 直接调用更清晰。
- 通知是强一致关键路径 → 观察者异步化可能引入竞态。

## Go 惯用实现 (Go Idiom)
```go
type Listener func(event Event)

type Emitter struct {
    mu        sync.RWMutex
    listeners map[string][]Listener
}

func (e *Emitter) On(evt string, l Listener) {
    e.mu.Lock()
    defer e.mu.Unlock()
    e.listeners[evt] = append(e.listeners[evt], l)
}

func (e *Emitter) Emit(evt string, event Event) {
    e.mu.RLock()
    ls := append([]Listener(nil), e.listeners[evt]...)
    e.mu.RUnlock()
    for _, l := range ls {
        l(event)
    }
}
```

## 交叉引用 (See also)
- [[pubsub]]、[[broadcast]]、[[mediator]]
