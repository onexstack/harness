# 适配器 (Adapter) — 结构型

## 意图 (Intent)
把一个已有接口转换成调用方期望的接口，让不兼容的类能协作。

## 适用场景 (When to use)
- 接入第三方库、旧系统或遗留接口，其签名与你的接口不一致。
- 想把具体实现适配成项目内定义的小接口（便于测试替身）。

## 不适用 / 反模式 (When NOT to use)
- 两边接口本来就兼容 → 直接用，别加无意义的中间层。
- 适配逻辑很重 → 考虑直接在消费侧定义接口（见 structs-interfaces 规范）。

## Go 惯用实现 (Go Idiom)
```go
// 项目定义的接口（消费侧）。
type Store interface {
    Get(ctx context.Context, key string) ([]byte, error)
}

// 第三方/旧实现的签名不同。
type LegacyKV struct{}
func (LegacyKV) Fetch(k string) (string, bool) { /* ... */ return "", false }

// Adapter 把 LegacyKV 包装成 Store。
type LegacyAdapter struct{ l LegacyKV }

func (a LegacyAdapter) Get(_ context.Context, key string) ([]byte, error) {
    v, ok := a.l.Fetch(key)
    if !ok {
        return nil, fmt.Errorf("key %q not found", key)
    }
    return []byte(v), nil
}
```

## 交叉引用 (See also)
- [[proxy]]、[[facade]]
