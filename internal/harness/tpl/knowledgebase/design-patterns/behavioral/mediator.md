# 中介者 (Mediator) — 行为型

## 意图 (Intent)
用一个中心对象协调多个对象之间的通信，避免对象直接互相引用（网状 → 星状）。

## 适用场景 (When to use)
- 多个组件彼此交互，直接耦合导致「意大利面」依赖。
- 聊天室、机场调度、UI 组件联动、事件总线。

## 不适用 / 反模式 (When NOT to use)
- 只有两个对象交互 → 直接引用更简单。
- 中介者承载过多逻辑变成上帝对象 → 拆分。

## Go 惯用实现 (Go Idiom)
```go
// 中介者协调参与者，参与者不互相引用。
type ChatRoom struct{ users map[string]chan string }

func (r *ChatRoom) Register(name string) chan string {
    ch := make(chan string, 10)
    r.users[name] = ch
    return ch
}
func (r *ChatRoom) Send(from, to, msg string) {
    if ch, ok := r.users[to]; ok {
        ch <- from + ": " + msg
    }
}
```

## 交叉引用 (See also)
- [[observer]]、[[facade]]
