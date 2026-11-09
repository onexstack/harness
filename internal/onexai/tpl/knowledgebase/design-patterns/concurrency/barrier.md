# 屏障 (Barrier) — 并发

## 意图 (Intent)
让多个 goroutine 在某个点会合，等所有都到达后再继续（阶段性同步）。

## 适用场景 (When to use)
- 分阶段并行算法，各阶段之间需要对齐。
- 多 worker 完成一批后统一进入下一批。

## 不适用 / 反模式 (When NOT to use)
- 只需「等所有任务结束」→ `sync.WaitGroup` 即可。
- 需要带结果的会合 → 用 `errgroup` + `Wait`。

## Go 惯用实现 (Go Idiom)
```go
// 简单屏障：WaitGroup 等待所有 worker 到达。
var wg sync.WaitGroup
for i := 0; i < n; i++ {
    wg.Add(1)
    go func() {
        defer wg.Done()
        phase1()
        // 此处由 wg.Wait() 充当屏障：等所有人跑完 phase1。
    }()
}
wg.Wait()
startPhase2()
```

## 交叉引用 (See also)
- [[parallelism]]、[[boundedparallelism]]
