# 组合 (Composite) — 结构型

## 意图 (Intent)
把对象组织成树形结构，使单个对象与组合对象能被统一对待。

## 适用场景 (When to use)
- 天然的层次/递归结构：目录树、菜单、UI 组件、表达式树。
- 调用方希望忽略「叶子 vs 容器」的差异。

## 不适用 / 反模式 (When NOT to use)
- 结构扁平无嵌套 → 引入 Composite 徒增复杂度。
- 叶子与容器行为差异巨大、强行统一会让接口臃肿。

## Go 惯用实现 (Go Idiom)
```go
type Component interface {
    Size() int
}

type File struct{ size int }
func (f File) Size() int { return f.size }

type Dir struct {
    children []Component
}
func (d Dir) Size() int {
    total := 0
    for _, c := range d.children {
        total += c.Size()
    }
    return total
}

// 叶子(File)与容器(Dir)都实现 Component，可递归求和。
```

## 交叉引用 (See also)
- [[iterator]]（遍历组合结构）
