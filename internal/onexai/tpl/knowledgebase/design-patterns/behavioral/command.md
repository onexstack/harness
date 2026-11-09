# 命令 (Command) — 行为型

## 意图 (Intent)
把请求封装成对象，从而支持参数化、排队、日志、撤销/重做。

## 适用场景 (When to use)
- 需要撤销/重做（undo/redo）。
- 命令需要排队、异步执行、记录审计。

## 不适用 / 反模式 (When NOT to use)
- 操作是简单的一次性调用 → 直接调方法即可，别过度封装。
- 命令数量爆炸时评估是否真的需要对象化。

## Go 惯用实现 (Go Idiom)
```go
type Command interface {
    Execute() error
    Undo() error
}

type AddText struct {
    doc  *Document
    text string
}
func (c AddText) Execute() error { c.doc.Append(c.text); return nil }
func (c AddText) Undo() error    { c.doc.Truncate(len(c.text)); return nil }

// 执行器记录历史以支持撤销。
type Invoker struct{ history []Command }

func (iv *Invoker) Run(cmd Command) error {
    if err := cmd.Execute(); err != nil {
        return err
    }
    iv.history = append(iv.history, cmd)
    return nil
}
```

## 交叉引用 (See also)
- [[memento]]（状态快照用于撤销）
