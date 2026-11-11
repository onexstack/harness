# 迭代器 (Iterator) — 行为型

## 意图 (Intent)
统一遍历集合的方式，隐藏内部存储结构。

## 适用场景 (When to use)
- 暴露集合遍历又不暴露内部结构。
- 惰性/流式遍历大集合。

## 不适用 / 反模式 (When NOT to use)
- 小切片直接 `for range` 即可，别引入迭代器。
- 需要边遍历边改集合 → 迭代器语义易出错。

## Go 惯用实现 (Go Idiom)
```go
// Go 1.23+：用 iter.Seq 返回惰性迭代器，配合 for range。
func (s *Stack[T]) All() iter.Seq[T] {
    return func(yield func(T) bool) {
        for _, v := range s.items {
            if !yield(v) {
                return
            }
        }
    }
}

for v := range stack.All() {
    fmt.Println(v)
}
```

## 交叉引用 (See also)
- `harness convention data-structures`；[[generator]]
