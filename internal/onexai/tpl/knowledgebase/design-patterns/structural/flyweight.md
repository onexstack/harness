# 享元 (Flyweight) — 结构型

## 意图 (Intent)
共享大量细粒度对象中的不可变公共部分，减少内存占用。

## 适用场景 (When to use)
- 海量对象，且对象有可共享的不可变状态（字符、字形、配置、连接元数据）。
- 内存是瓶颈，且共享部分是只读的。

## 不适用 / 反模式 (When NOT to use)
- 对象都有独立可变状态 → 无法共享。
- 数量不大 → 缓存/池化反而增加复杂度。

## Go 惯用实现 (Go Idiom)
```go
// 不可变共享对象（享元）。
type Font struct{ name string; size int }

var fontCache sync.Map // map[fontKey]*Font，按名+字号共享

func GetFont(name string, size int) *Font {
    key := fmt.Sprintf("%s:%d", name, size)
    if v, ok := fontCache.Load(key); ok {
        return v.(*Font)
    }
    f := &Font{name: name, size: size}
    actual, _ := fontCache.LoadOrStore(key, f)
    return actual.(*Font)
}
```

## 交叉引用 (See also)
- [[objectpool]]（享元共享只读状态，池复用可变对象）
