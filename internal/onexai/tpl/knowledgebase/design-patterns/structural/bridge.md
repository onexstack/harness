# 桥接 (Bridge) — 结构型

## 意图 (Intent)
把抽象与其实现解耦，让两个维度可以独立变化（组合优于继承）。

## 适用场景 (When to use)
- 一个概念有两个独立变化维度（如「设备」×「远程协议」）。
- 想避免「类爆炸」（M×N 个子类）。

## 不适用 / 反模式 (When NOT to use)
- 只有一个变化维度 → 直接接口 + 单一实现即可。
- Go 天然无继承，若两维度无耦合，普通接口注入已够用。

## Go 惯用实现 (Go Idiom)
```go
// 实现维度（可独立变化）。
type Renderer interface {
    RenderShape(s Shape)
}

type VectorRenderer struct{}
func (VectorRenderer) RenderShape(s Shape) { fmt.Printf("vector: %s\n", s.Name()) }

type RasterRenderer struct{}
func (RasterRenderer) RenderShape(s Shape) { fmt.Printf("raster: %s\n", s.Name()) }

// 抽象维度持有实现引用（组合）。
type Shape struct {
    name     string
    renderer Renderer
}
func (s Shape) Name() string { return s.name }
func (s Shape) Draw()        { s.renderer.RenderShape(s) }
```

## 交叉引用 (See also)
- [[adapter]]、[[strategy]]（策略是行为维度，桥接是结构维度）
