# 装饰器 (Decorator) — 结构型

## 意图 (Intent)
在不改原类型的前提下，运行时为对象叠加职责（包装 + 转发 + 增强）。

## 适用场景 (When to use)
- 给已有方法横切增强：日志、监控、重试、缓存、限流、鉴权。
- 职责可自由组合、动态开关。

## 不适用 / 反模式 (When NOT to use)
- 职责静态且固定 → 直接写在实现里更直观。
- 装饰层次过深会让调用栈难追踪。

## Go 惯用实现 (Go Idiom)
```go
type Handler interface {
    Handle(ctx context.Context, req any) (any, error)
}

// 装饰器：包装 Handler，转发前记日志/计时。
type LoggingHandler struct{ next Handler }

func (l LoggingHandler) Handle(ctx context.Context, req any) (any, error) {
    start := time.Now()
    defer func() { log.Printf("handle took %v", time.Since(start)) }()
    return l.next.Handle(ctx, req)
}

// 运行时自由叠加：base -> logging -> metrics
var h Handler = baseHandler{}
h = LoggingHandler{next: h}
h = MetricsHandler{next: h}
```

## 交叉引用 (See also)
- [[proxy]]（代理侧重访问控制/延迟，装饰侧重职责叠加）
