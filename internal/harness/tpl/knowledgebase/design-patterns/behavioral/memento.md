# 备忘录 (Memento) — 行为型

## 意图 (Intent)
在不破坏封装的前提下，捕获并保存对象内部状态，以便后续恢复/回滚。

## 适用场景 (When to use)
- 需要撤销、快照、事务回滚。
- 状态较多但可序列化。

## 不适用 / 反模式 (When NOT to use)
- 状态巨大、快照频繁 → 内存开销大，考虑增量/命令式撤销。
- 简单场景可用函数式「拷贝当前值」替代。

## Go 惯用实现 (Go Idiom)
```go
type Editor struct{ text string }

// Snapshot 返回状态副本（备忘录）。
type Snapshot struct{ text string }

func (e *Editor) CreateSnapshot() Snapshot { return Snapshot{text: e.text} }
func (e *Editor) Restore(s Snapshot)        { e.text = s.text }

// 保存历史以支持撤销。
snap := e.CreateSnapshot()
e.text = "changed"
e.Restore(snap) // 回滚
```

## 交叉引用 (See also)
- [[command]]（命令模式常配合备忘录实现撤销）
