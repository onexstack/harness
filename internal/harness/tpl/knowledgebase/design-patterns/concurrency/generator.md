# 生成器 (Generator) — 并发

## 意图 (Intent)
把「产出序列」封装成惰性可迭代对象，逐项计算而非一次全算。

## 适用场景 (When to use)
- 惰性/无限序列、逐项处理大/流式数据。
- 需要延迟计算、按需取值。

## 不适用 / 反模式 (When NOT to use)
- 小集合 → 直接返回切片更简单。
- 需要随机访问 → 惰性序列不支持下标。

## Go 惯用实现 (Go Idiom)
```go
// Go 1.23+：iter.Seq 惰性生成。
func Count(n int) iter.Seq[int] {
    return func(yield func(int) bool) {
        for i := 0; i < n; i++ {
            if !yield(i) {
                return
            }
        }
    }
}

for v := range Count(5) {
    fmt.Println(v)
}
```

## 交叉引用 (See also)
- [[iterator]]、`harness convention data-structures`
