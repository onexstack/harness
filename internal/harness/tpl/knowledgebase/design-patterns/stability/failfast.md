# 快速失败 (Fail-Fast) — 稳定性

## 意图 (Intent)
尽早检测并暴露错误，不让无效状态继续传播。

## 适用场景 (When to use)
- 启动期校验配置、依赖、权限，缺失立即退出。
- 边界校验输入，信任内部代码。

## 不适用 / 反模式 (When NOT to use)
- 可恢复的瞬时错误 → 用重试而非直接失败。
- 对用户输入过度 panic → 返回 error 而非崩溃。

## Go 惯用实现 (Go Idiom)
```go
// 启动期 fail-fast：配置非法立即返回错误，不带病运行。
func NewServer(cfg Config) (*Server, error) {
    if cfg.Addr == "" {
        return nil, fmt.Errorf("addr is required")
    }
    if cfg.DB == nil {
        return nil, fmt.Errorf("db dependency is required")
    }
    return &Server{cfg: cfg}, nil
}
```

## 交叉引用 (See also)
- [[deadline]]、`harness convention error-return`
