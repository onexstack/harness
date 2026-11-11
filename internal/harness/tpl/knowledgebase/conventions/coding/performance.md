---
use: performance
title: Performance Optimization Conventions
short: 'Get performance optimization conventions: profile before optimizing, allocation reduction, decision tree (if X bottleneck apply Y), GC tuning, hot-path optimization'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Performance Optimization Conventions (性能优化规范)

## 核心理念

1. **先 profile 再优化**——对瓶颈的直觉约有 80% 是错的。用 pprof 找到真实热点
2. **减少分配回报最高**——Go 的 GC 快但不是零成本。降低每次请求的分配往往比微优化 CPU 更有效
3. **记录优化**——加注释说明为何某模式更快，附上 benchmark 数字。未来读者需要上下文避免回退「看似不必要」的优化

---

## 先排除外部瓶颈

优化 Go 代码前，先确认瓶颈在自身进程内——若 90% 延迟来自慢 DB 查询或 API 调用，减少分配无济于事。

**诊断**：
1. `fgprof` — 捕获 on-CPU 与 off-CPU（I/O 等待）时间；若 off-CPU 占主导，瓶颈在外部
2. `go tool pprof`（goroutine profile）— 大量 goroutine 阻塞在 `net.(*conn).Read` 或 `database/sql` = 外部等待
3. 分布式追踪（OpenTelemetry）— span 分解显示哪个上游慢

**外部瓶颈时**：优化那个组件——查询调优、缓存、连接池、熔断。

---

## 迭代优化方法论

### 循环：定义目标 → Benchmark → 诊断 → 改进 → Benchmark

1. **定义指标** — 延迟、吞吐、内存还是 CPU？没有目标，优化是随机的
2. **写原子 benchmark** — 每个 benchmark 隔离一个函数，避免结果污染
3. **测 baseline** — `go test -bench=BenchmarkMyFunc -benchmem -count=6 ./pkg/... | tee /tmp/report-1.txt`
4. **诊断** — 用 pprof 选对工具
5. **改进** — 一次只应用**一个**优化，附说明注释
6. **对比** — `benchstat /tmp/report-1.txt /tmp/report-2.txt` 确认统计显著性
7. **提交** — benchstat 输出贴进 commit body，用 `perf(scope):` commit 类型
8. **重复** — 报告编号递增，处理下一个瓶颈

多个候选优化竞争同一瓶颈时，每个变体在隔离 worktree 实现，然后按 `harness convention benchmark` 串行测量对比。

---

## 决策树：时间花在哪？

| 瓶颈 | 信号（来自 pprof） | 动作 |
|---|---|---|
| 分配过多 | 堆 profile 中 `alloc_objects` 高 | 内存优化（sync.Pool、预分配、struct 对齐） |
| CPU 密集热循环 | 函数主导 CPU profile | CPU 优化（内联、缓存局部性、避免反射） |
| GC 暂停 / OOM | GC% 高、容器限制 | 运行时调优（GOGC、GOMEMLIMIT、GOMAXPROCS、PGO） |
| 网络 / I/O 延迟 | goroutine 阻塞在 I/O | I/O 优化（HTTP transport 配置、流式、批量） |
| 重复昂贵工作 | 同一计算/获取多次 | 缓存模式（singleflight、编译后正则、避免重复） |
| 算法错误 | O(n²) 而 O(n) 存在 | 算法复杂度 |
| 锁竞争 | mutex/block profile 热 | 见 `harness convention concurrency` |
| 慢查询 | DB 时间主导 trace | 见 `harness convention database` |

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| 不 profile 就优化 | 先用 pprof——直觉约 80% 是错的 |
| 默认 `http.Client` 无 Transport | `MaxIdleConnsPerHost` 默认 2；设为匹配并发级别 |
| 热循环内日志 | 日志调用阻止内联，即使级别禁用也分配。用 `slog.LogAttrs` |
| `panic`/`recover` 作控制流 | panic 分配栈追踪并展开栈；用错误返回 |
| 无 benchmark 证明就用 `unsafe` | 仅在已验证热路径 >10% 提升时合理 |
| 容器内不调 GC | 设 `GOMEMLIMIT` 为容器内存 80-90% 防 OOM kill |
| 生产用 `reflect.DeepEqual` | 比类型化比较慢 50-200 倍；用 `slices.Equal`、`maps.Equal`、`bytes.Equal` |

---

## 交叉引用

- 见 `harness convention benchmark` 了解 benchmark 方法论、`benchstat`、`b.Loop()`（Go 1.24+）
- 见 `harness convention troubleshooting` 了解 pprof 工作流与性能调试
- 见 `harness convention data-structures` 了解切片/map 预分配与 `strings.Builder`
- 见 `harness convention concurrency` 了解工作池、`sync.Pool`、锁竞争
- 见 `harness convention database` 了解连接池调优与批处理
- 见 `harness convention observability` 了解生产持续 profiling
