# 发布-订阅 (Publish/Subscribe) — 消息

## 意图 (Intent)
发布者按主题发布消息，订阅者订阅感兴趣的主题，双方解耦、可多对多。

## 适用场景 (When to use)
- 事件总线、消息中间件、微服务间异步通信。
- 多个消费者订阅同一事件流。

## 不适用 / 反模式 (When NOT to use)
- 需要同步请求-响应 → 用 RPC 而非 pubsub。
- 订阅者固定且少 → 直接调用/观察者更简单。

## Go 惯用实现 (Go Idiom)
```go
type Broker struct {
    mu   sync.RWMutex
    subs map[string][]chan Event
}

func (b *Broker) Subscribe(topic string) chan Event {
    ch := make(chan Event, 16)
    b.mu.Lock(); defer b.mu.Unlock()
    b.subs[topic] = append(b.subs[topic], ch)
    return ch
}

func (b *Broker) Publish(topic string, e Event) {
    b.mu.RLock()
    subs := append([]chan Event(nil), b.subs[topic]...)
    b.mu.RUnlock()
    for _, ch := range subs {
        ch <- e
    }
}
```

## 交叉引用 (See also)
- [[observer]]、[[fanout]]、[[pushpull]]
