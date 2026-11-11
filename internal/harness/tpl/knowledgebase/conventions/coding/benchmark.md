---
use: benchmark
title: Benchmarking Conventions
short: 'Get benchmarking conventions: writing benchmarks with b.Loop, running with benchstat, profiling from benchmarks, documenting results in commits, CI regression detection'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Benchmarking Conventions (基准测试与性能测量规范)

没有测量就没有性能改进——能测量，才能改进。本规范覆盖完整测量工作流：写 benchmark、运行、剖析结果、用统计严谨性对比前后、CI 回归检测。优化模式见 `harness convention performance`。

## 编写 Benchmark

### 文件与顺序约定

Benchmark 函数放在以被测源文件命名的 `_bench_test.go` 文件中，而非按函数命名——`parser.go` → `parser_bench_test.go`，内含 `BenchmarkParse`、`BenchmarkEncode` 等。独立成文件可让 `go test -bench=.` 输出免于无关 `Test*` 噪声。`Benchmark*` 函数在文件内的顺序应与被测函数在源文件中的顺序一致。

### `b.Loop()`（Go 1.24+）——优先

Go 1.24+ 优先用 `b.Loop()` 写新 benchmark。它只计时循环体，并保持函数参数/结果存活，减少死代码消除错误：

```go
func BenchmarkParse(b *testing.B) {
    data := loadFixture("large.json") // setup — 不计入计时
    for b.Loop() {
        Parse(data)  // 编译器无法消除此调用
    }
}
```

旧式 `b.N` 循环仍可编译，保留现有 benchmark 或支持 Go <1.24 时可保留，但更易出错：setup 可能需 `b.ResetTimer()`，结果可能需要 sink 防止编译器消除。

### 内存追踪

```go
func BenchmarkAlloc(b *testing.B) {
    b.ReportAllocs() // 或用 -benchmem flag
    var sink []byte
    for b.Loop() {
        sink = make([]byte, 1024)
    }
    _ = sink
}
```

`b.ReportMetric()` 添加自定义指标（如吞吐量）：

```go
b.ReportMetric(float64(totalBytes)/b.Elapsed().Seconds(), "bytes/s") // b.Elapsed() 仅在 b.Loop() 内有效
```

### 子 benchmark 与表驱动

```go
func BenchmarkEncode(b *testing.B) {
    for _, size := range []int{64, 256, 4096} {
        b.Run(fmt.Sprintf("size=%d", size), func(b *testing.B) {
            data := make([]byte, size)
            for b.Loop() {
                Encode(data)
            }
        })
    }
}
```

---

## 运行 Benchmark

```bash
go test -bench=BenchmarkEncode -benchmem -count=10 ./pkg/... | tee bench.txt
```

| Flag | 用途 |
|---|---|
| `-bench=.` | 运行所有 benchmark（regexp 过滤） |
| `-benchmem` | 报告分配（B/op, allocs/op） |
| `-count=10` | 跑 10 次以获统计显著性 |
| `-benchtime=3s` | 每个 benchmark 最小时长（默认 1s） |
| `-cpu=1,2,4` | 不同 GOMAXPROCS 运行 |
| `-cpuprofile=cpu.prof` | 写 CPU profile |
| `-memprofile=mem.prof` | 写内存 profile |
| `-trace=trace.out` | 写执行 trace |

---

## 并行实现变体、串行测量

同一瓶颈存在多个竞争优化假设时，每个变体在独立 worktree（`EnterWorktree`）中实现，避免代码冲突。但**benchmark 必须串行运行**——并发运行共享同一 CPU，噪声邻居效应污染 `ns/op`。实现可并行（隔离 worktree），测量不可并行（共享硬件）。

每个变体的 `benchstat` 输出与**同一** baseline 报告对比，保留胜者，移除其余。

---

## 在 Commit 中记录结果

有可测性能影响时，把 benchstat 输出贴进 commit body：

```
perf(parser): reduce Parse allocations 50% with sync.Pool

goos: linux / goarch: amd64 / cpu: AMD Ryzen 9 5950X
          │    old     │              new               │
          │  sec/op    │  sec/op     vs base            │
Parse-32    4.592µ ± 2%  3.041µ ± 1%  -33.78% (p=0.000 n=10)
```

**规则：**
- 只包含受变更直接影响的 benchmark——剥离无关行
- 绝不贴 `~`（无统计显著性）的结果——改进无法声称
- 包含硬件上下文行（`goos/goarch/cpu`）使结果可复现
- 纯性能变更用 `perf(scope):` commit 类型

---

## 从 Benchmark 生成 Profile

```bash
# CPU profile
go test -bench=BenchmarkParse -cpuprofile=cpu.prof ./pkg/parser
go tool pprof cpu.prof

# 内存 profile（alloc_objects 看 GC churn，inuse_space 看泄漏）
go test -bench=BenchmarkParse -memprofile=mem.prof ./pkg/parser
go tool pprof -alloc_objects mem.prof

# 执行 trace
go test -bench=BenchmarkParse -trace=trace.out ./pkg/parser
go tool trace trace.out
```

---

## CI 回归检测

三个工具：`benchdiff`（快速 PR 对比）、`cob`（阈值门禁）、`gobenchdata`（长期趋势面板）。注意云 CI 基准即使在安静机器上也有 5-10% 波动——需自托管 runner 调优以复现。

---

## 交叉引用

- 见 `harness convention performance` 了解测量后的优化模式（「若 X 瓶颈则用 Y」）
- 见 `harness convention troubleshooting` 了解运行中服务的 pprof 搭建与捕获
- 见 `harness convention observability` 了解日常常开监控、持续 profiling、分布式追踪
- 见 `harness convention testing` 了解通用测试实践
