# 工厂方法 (Factory Method) — 创建型

## 意图 (Intent)
把「具体类型的选择」延迟到子类/实现，父逻辑通过接口创建对象。

## 适用场景 (When to use)
- 一个框架/流程固定，但产出对象类型由具体实现决定。
- 需要在不修改调用方的前提下扩展新类型。

## 不适用 / 反模式 (When NOT to use)
- 类型静态已知且简单 → 直接 `NewX()` 更直接。
- 过度抽象会让只有一种实现的接口空转。

## Go 惯用实现 (Go Idiom)
```go
type Exporter interface {
    Export(data []Row) error
}

// 每个具体类型一个工厂函数，返回接口。
func NewCSVExporter(w io.Writer) Exporter { return &csvExporter{w: w} }
func NewJSONExporter(w io.Writer) Exporter { return &jsonExporter{w: w} }

// 或：工厂方法挂在持有上下文的 struct 上。
type Report struct{ kind string }
func (r Report) NewExporter(w io.Writer) (Exporter, error) {
    switch r.kind {
    case "csv":  return NewCSVExporter(w), nil
    case "json": return NewJSONExporter(w), nil
    }
    return nil, fmt.Errorf("unknown export kind %q", r.kind)
}
```

## 交叉引用 (See also)
- [[simplefactory]]、[[abstractfactory]]
