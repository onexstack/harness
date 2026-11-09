# 责任链 (Chain of Responsibility) — 行为型

## 意图 (Intent)
把请求沿着一串处理器传递，每个处理器决定处理或转交下一个，解耦发送者与接收者。

## 适用场景 (When to use)
- 多步审批、过滤器/中间件流水线、日志级别路由。
- 处理器及其顺序需要动态组合。

## 不适用 / 反模式 (When NOT to use)
- 处理顺序固定且简单 → 直接顺序调用即可。
- 链过长、每个都只转交 → 引入开销且难定位。

## Go 惯用实现 (Go Idiom)
```go
type Handler interface {
    Handle(ctx context.Context, req Request) (Response, error)
    SetNext(Handler) Handler
}

type BaseHandler struct{ next Handler }
func (b *BaseHandler) SetNext(h Handler) Handler { b.next = h; return b }
func (b *BaseHandler) Handle(ctx context.Context, req Request) (Response, error) {
    if b.next != nil {
        return b.next.Handle(ctx, req)
    }
    return Response{}, nil
}

// 具体处理器嵌入 BaseHandler，先处理再转交。
type AuthHandler struct{ BaseHandler }
func (h *AuthHandler) Handle(ctx context.Context, req Request) (Response, error) {
    if !req.Authed {
        return Response{}, fmt.Errorf("unauthorized")
    }
    return h.BaseHandler.Handle(ctx, req)
}
```

## 交叉引用 (See also)
- [[decorator]]、[[mediator]]
