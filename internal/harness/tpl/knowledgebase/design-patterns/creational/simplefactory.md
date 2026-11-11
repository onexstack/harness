# 简单工厂 (Simple Factory) — 创建型

## 意图 (Intent)
用一个工厂函数根据入参返回不同类型的实现，隐藏具体类型的创建细节。

## 适用场景 (When to use)
- 创建逻辑单一、类型数量少（如按 `kind` 字符串选实现）。
- 调用方只关心接口，不关心具体 struct。

## 不适用 / 反模式 (When NOT to use)
- 类型会频繁增加 → 工厂会变成大 `switch`，改用 Factory Method 或注册表（Registry）。
- 创建需要复杂分步配置 → 用 Builder 或 Functional Options。

## Go 惯用实现 (Go Idiom)
```go
type Parser interface {
    Parse(data []byte) (Result, error)
}

type jsonParser struct{}
func (jsonParser) Parse(d []byte) (Result, error) { /* ... */ return Result{}, nil }

type yamlParser struct{}
func (yamlParser) Parse(d []byte) (Result, error) { /* ... */ return Result{}, nil }

// NewParser 是简单工厂：按 kind 返回不同实现。
func NewParser(kind string) (Parser, error) {
    switch kind {
    case "json":
        return jsonParser{}, nil
    case "yaml":
        return yamlParser{}, nil
    default:
        return nil, fmt.Errorf("unknown parser kind %q", kind)
    }
}
```

## 交叉引用 (See also)
- [[factorymethod]]、[[registry]]（类型多了改用注册表）
