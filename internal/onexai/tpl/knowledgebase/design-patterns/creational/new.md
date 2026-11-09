# 构造函数 (New) — 创建型

## 意图 (Intent)
用显式的 `New*` 构造函数（而非裸字面量或 `init()`）创建并校验对象，明确依赖。

## 适用场景 (When to use)
- 结构体有必填字段、不变量或需要默认值。
- 需要注入依赖、返回错误。

## 不适用 / 反模式 (When NOT to use)
- 零值直接可用且无校验 → 直接用 `T{}` 即可（如纯配置 struct）。
- 用 `init()` 或包级可变全局隐藏初始化 → 隐式、难测、易错，禁止。

## Go 惯用实现 (Go Idiom)
```go
type Client struct {
    http *http.Client
    base string
}

// NewClient 校验入参并注入依赖；失败返回 error，而非 panic。
func NewClient(base string, hc *http.Client) (*Client, error) {
    if base == "" {
        return nil, fmt.Errorf("base URL is required")
    }
    if hc == nil {
        hc = http.DefaultClient
    }
    return &Client{http: hc, base: base}, nil
}
```

## 交叉引用 (See also)
- [[functionaloption]]（参数多了用选项模式）
