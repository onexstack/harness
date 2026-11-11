# 对象池 (Object Pool) — 创建型

## 意图 (Intent)
复用创建/销毁成本高的对象（连接、缓冲区），避免频繁分配。

## 适用场景 (When to use)
- 对象初始化昂贵（TCP 连接、大缓冲区、编解码器）。
- 高并发下需要稳定内存占用。

## 不适用 / 反模式 (When NOT to use)
- 对象廉价、GC 友好 → 池化反而增加复杂度与生命周期风险。
- 对象含需要显式清理的状态 → 归还前必须复位，否则脏数据泄漏。

## Go 惯用实现 (Go Idiom)
```go
// sync.Pool 是 Go 内置对象池：并发安全，GC 时自动清理未使用对象。
var bufPool = sync.Pool{
    New: func() any { return new(bytes.Buffer) },
}

func render(data string) string {
    buf := bufPool.Get().(*bytes.Buffer)
    defer func() {
        buf.Reset()          // 归还前复位，避免脏数据
        bufPool.Put(buf)
    }()
    buf.WriteString(data)
    return buf.String()
}
```

## 交叉引用 (See also)
- [[prototype]]、[[steadystate]]
