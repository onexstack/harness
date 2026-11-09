# 单例 (Singleton) — 创建型

## 意图 (Intent)
保证一个类型全局只有一个实例，并提供全局访问点。

## 适用场景 (When to use)
- 共享的、有状态且必须唯一的资源（如配置中心客户端、连接池、日志器）。
- 初始化代价高且可复用。

## 不适用 / 反模式 (When NOT to use)
- 可以用依赖注入传入同一个实例时 → 单例隐藏依赖、难以测试，优先 DI。
- 无状态工具类 → 直接用包级函数即可，不必单例。

## Go 惯用实现 (Go Idiom)
```go
type Config struct{ addr string }

var (
    instance *Config
    once     sync.Once
)

// GetConfig 惰性且并发安全地返回唯一实例。
func GetConfig() *Config {
    once.Do(func() {
        instance = &Config{addr: "localhost:8080"}
    })
    return instance
}
```

## 交叉引用 (See also)
- [[new]]、[[objectpool]]；优先考虑 DI 而非单例
