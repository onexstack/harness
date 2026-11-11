# 上下文 (Context) — 行为型

## 意图 (Intent)
在跨层调用链上传递请求作用域的值（截止时间、取消信号、元数据）。

## 适用场景 (When to use)
- 传递 deadline、取消、鉴权 token、trace id、租户信息。
- 贯穿 handler → biz → store 的每层。

## 不适用 / 反模式 (When NOT to use)
- 把可选参数、业务配置塞进 context → 应放结构体字段或函数参数。
- 用 context 存储可变的、请求外需要的状态。

## Go 惯用实现 (Go Idiom)
```go
type ctxKey string
const requestIDKey ctxKey = "request-id"

func WithRequestID(ctx context.Context, id string) context.Context {
    return context.WithValue(ctx, requestIDKey, id)
}
func RequestID(ctx context.Context) (string, bool) {
    v, ok := ctx.Value(requestIDKey).(string)
    return v, ok
}

// 派生超时/取消的 context。
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()
```

## 交叉引用 (See also)
- `harness convention context` 了解超时/取消/值传播规范
