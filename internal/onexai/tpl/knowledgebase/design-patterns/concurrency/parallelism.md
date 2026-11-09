# 并行 (Parallelism) — 并发

## 意图 (Intent)
把独立任务并行执行，缩短总耗时，汇总结果。

## 适用场景 (When to use)
- 任务相互独立、CPU/IO 密集。
- 需要加速批量处理。

## 不适用 / 反模式 (When NOT to use)
- 任务有依赖 → 需拓扑排序，不能盲目并行。
- 共享可变状态未同步 → 引入竞态。

## Go 惯用实现 (Go Idiom)
```go
g, ctx := errgroup.WithContext(ctx)
results := make([]string, len(items))

for i, item := range items {
    i, item := i, item // 避免闭包捕获循环变量
    g.Go(func() error {
        r, err := process(ctx, item)
        if err != nil {
            return err
        }
        results[i] = r
        return nil
    })
}
if err := g.Wait(); err != nil {
    return err
}
```

## 交叉引用 (See also)
- [[boundedparallelism]]、[[barrier]]、[[fanin]]
