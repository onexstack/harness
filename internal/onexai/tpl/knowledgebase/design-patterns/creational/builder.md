# 建造者 (Builder) — 创建型

## 意图 (Intent)
把复杂对象的构造过程与表示分离，分步设置参数，最后一次性产出不可变对象。

## 适用场景 (When to use)
- 参数很多、有默认值、需要分步配置或校验。
- 需要构建不可变（构造后不可改）对象。

## 不适用 / 反模式 (When NOT to use)
- 配置项简单或无需分步校验 → 首选 Functional Options（更少样板）。
- 强制 Builder 会让简单对象冗长。

## Go 惯用实现 (Go Idiom)
```go
type Config struct {
    timeout time.Duration
    retries int
    tls     *tls.Config
}

type Builder struct {
    timeout time.Duration
    retries int
    tls     *tls.Config
}
func NewBuilder() *Builder { return &Builder{timeout: 5 * time.Second, retries: 3} }

func (b *Builder) WithTimeout(d time.Duration) *Builder { b.timeout = d; return b }
func (b *Builder) WithRetries(n int) *Builder            { b.retries = n; return b }
func (b *Builder) WithTLS(c *tls.Config) *Builder        { b.tls = c; return b }

func (b *Builder) Build() (Config, error) {
    if b.retries < 0 {
        return Config{}, fmt.Errorf("retries must be >= 0")
    }
    return Config{timeout: b.timeout, retries: b.retries, tls: b.tls}, nil
}
```

## 交叉引用 (See also)
- [[functionaloption]]（简单配置优先选它）
