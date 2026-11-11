# 访问者 (Visitor) — 行为型

## 意图 (Intent)
在不修改元素类的前提下，为其新增操作；把操作从元素结构中分离出来。

## 适用场景 (When to use)
- 元素结构稳定，但需要频繁新增不同操作（语法树、文档对象、报表）。
- 把分散在各元素里的操作集中到一处。

## 不适用 / 反模式 (When NOT to use)
- 元素类型经常新增 → 访问者接口每次都要改，用类型断言/函数表更灵活。
- 操作会访问元素私有状态 → 需要暴露，破坏封装。

## Go 惯用实现 (Go Idiom)
```go
type Visitor interface {
    VisitCircle(*Circle)
    VisitSquare(*Square)
}

type Shape interface {
    Accept(v Visitor)
}

type Circle struct{ Radius float64 }
func (c *Circle) Accept(v Visitor) { v.VisitCircle(c) }

type Square struct{ Side float64 }
func (s *Square) Accept(v Visitor) { v.VisitSquare(s) }

// 新增操作只需新增 Visitor，无需改元素。
type AreaVisitor struct{ total float64 }
func (a *AreaVisitor) VisitCircle(c *Circle) { a.total += math.Pi * c.Radius * c.Radius }
func (a *AreaVisitor) VisitSquare(s *Square) { a.total += s.Side * s.Side }
```

## 交叉引用 (See also)
- [[interpreter]]（AST 常见访问者）、[[strategy]]
