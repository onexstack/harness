# 解释器 (Interpreter) — 行为型

## 意图 (Intent)
为一个小型语言/DSL 定义文法，并逐句解释执行。

## 适用场景 (When to use)
- 简单 DSL、表达式求值、规则引擎、SQL 解析。
- 文法稳定、性能非关键路径。

## 不适用 / 反模式 (When NOT to use)
- 语言复杂 → 用正规 parser/编译器（如 yacc、participle）而非手写递归解释器。
- 性能敏感 → 解释执行慢，应编译。

## Go 惯用实现 (Go Idiom)
```go
type Expr interface {
    Eval(ctx map[string]int) int
}

type Num struct{ v int }
func (n Num) Eval(_ map[string]int) int { return n.v }

type Add struct{ l, r Expr }
func (a Add) Eval(ctx map[string]int) int { return a.l.Eval(ctx) + a.r.Eval(ctx) }

type Var struct{ name string }
func (v Var) Eval(ctx map[string]int) int { return ctx[v.name] }

// (x + 3)：递归解释 AST。
expr := Add{l: Var{name: "x"}, r: Num{v: 3}}
_ = expr.Eval(map[string]int{"x": 10}) // 13
```

## 交叉引用 (See also)
- [[composite]]（AST 常是组合结构）、[[visitor]]
