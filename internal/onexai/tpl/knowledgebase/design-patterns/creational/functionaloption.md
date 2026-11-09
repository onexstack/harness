# 函数选项 (Functional Options) — 创建型

## 意图 (Intent)
用可变参数 `Option func(*T)` 灵活配置构造对象，支持默认值、扩展与校验。

## 适用场景 (When to use)
- 构造参数多、大多有默认值、未来会继续新增。
- 需要在不破坏调用方的前提下演进 API。

## 不适用 / 反模式 (When NOT to use)
- 参数固定且少 → 直接普通 `New(a, b)` 更清晰。
- 选项之间需要复杂先后顺序/相互校验 → 考虑 Builder。

## Go 惯用实现 (Go Idiom)
```go
type Server struct {
    addr        string
    readTimeout time.Duration
    maxConns    int
}

type Option func(*Server)

func WithReadTimeout(d time.Duration) Option { return func(s *Server) { s.readTimeout = d } }
func WithMaxConns(n int) Option              { return func(s *Server) { s.maxConns = n } }

func NewServer(addr string, opts ...Option) (*Server, error) {
    if addr == "" {
        return nil, fmt.Errorf("addr is required")
    }
    s := &Server{addr: addr, readTimeout: 5 * time.Second, maxConns: 100}
    for _, opt := range opts {
        opt(s)
    }
    return s, nil
}

srv, _ := NewServer(":8080", WithReadTimeout(30*time.Second), WithMaxConns(500))
```

## 交叉引用 (See also)
- [[builder]]、[[new]]
