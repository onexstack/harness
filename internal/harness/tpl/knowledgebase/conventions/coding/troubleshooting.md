---
use: troubleshooting
title: Troubleshooting Conventions
short: 'Get troubleshooting conventions: root cause methodology, debugging golden rules, common Go bugs, race detection, pprof setup, GODEBUG tracing, production debugging'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Troubleshooting Conventions (故障排查规范)

**没有根因调查，就没有修复。** 症状式修复制造新 bug 并浪费时间。该流程尤其在时间压力下适用——仓促导致级联失败，反而更耗时。

---

## 快速决策树

```
你看到了什么？

"编译不过"        → go build ./... 2>&1, go vet ./...
"输出错误/逻辑 bug" → 写失败测试 → 检查错误处理、nil、off-by-one
"随机崩溃/panic"   → GOTRACEBACK=all ./app → go test -race ./...
"时好时坏"         → go test -race ./...
"程序挂起/冻结"    → curl localhost:6060/debug/pprof/goroutine?debug=2
"CPU 高"          → pprof CPU profiling
"内存持续增长"     → pprof heap profiling
"慢/高延迟/p99 尖峰" → CPU + mutex + block profiles
"简单 bug 易复现"  → 写测试 + fmt.Println / log.Debug
```

**记住：读错误 → 复现 → 测一件事 → 修复 → 验证**

大多数 Go bug 是：遗漏错误检查、nil 指针、忘记 context 取消、未关资源、竞态、静默吞错。

---

## Golden Rules (金律)

### 1. 先读错误信息

Go 错误信息是精确的，先完整读：

- **文件与行号** → 直接去那里
- **类型不匹配** → 检查函数签名、接口满足
- **"undefined"** → 检查 import、导出名、build tags
- **"cannot use X as Y"** → 检查具体类型 vs 接口

### 2. 修复前先复现

绝不靠猜调试——先复现：

- 写捕获 bug 的失败测试
- 使其确定性
- 隔离最小失败示例
- 用 `git bisect` 找破坏性提交

### 3. 不测量就是猜

性能或并发 bug 绝不靠直觉：

- **pprof 优先于直觉**
- **race detector 优先于推理**
- **benchmark 优先于假设**

### 4. 一次一个假设

改一件事、测量、确认。一次改三件，什么都学不到。

### 5. 找根因——不打补丁

掩盖症状的创可贴修复**不可接受**。写修复前必须理解 bug **为何**发生。

不理解时：
- 从症状向源头**回溯数据流**
- **质疑假设**——你信任的代码可能是错的
- **连问五次 why**——直到到达真正根因
- 更多 `fmt.Println`、更多输出检查

### 6. 查全库，不只查 diff

报告 bug 或提修复前，回溯数据流并检查上游处理。隔离看「错」的函数在上下文里可能是对的——调用方可能已校验输入、中间件维护不变量、周边代码保证了函数依赖的条件。当上下文降低了严重性但未消除问题：仍以降低优先级报告，并加注释说明上游保证。

### 7. 从简单开始

本地调试有时 `fmt.Println` 就是对的工具。简单方法失败才升级工具。生产调试**绝不用** `fmt.Println`——用 `slog`。

---

## Red Flags（你调试错了）

出现任一情况，停下回到第 1 步：

- **「先快速修，以后再查」** — 没有「以后」。找根因
- **同时多处改动** — 一次一个假设
- **不理解原因就提修复** — 「加个 nil 检查试试」是猜，不是调试
- **每个修复暴露新问题** — 你在治症状，真 bug 在别处
- **同一问题 3+ 次修复尝试** — 心智模型错了。重读代码、从头回溯数据流
- **「我这能跑」** — 你没隔离环境差异
- **甩锅框架/标准库/编译器** — 几乎从不是 Go 的 bug。先验证自己的代码

---

## 工具递进

从最简单诊断开始，仅当简单工具不足时才升级：

```
fmt.Println（本地） → logging（slog） → pprof → Delve → GODEBUG
```

| 工具 | 用途 |
|---|---|
| `go test -race` | 竞态检测 |
| `goleak` | goroutine 泄漏检测 |
| `GOTRACEBACK=all` | panic 时完整栈 |
| pprof（CPU/heap/goroutine/mutex/block/trace） | 性能剖析 |
| Delve (`dlv`) | 断点调试 |
| GODEBUG（GC/scheduler tracing） | 运行时跟踪 |
| `go build -gcflags="-m"` | 逃逸分析，找意外堆分配 |

---

## 生产调试

- pprof 端点加鉴权 + 网络隔离后再暴露
- 从运行中的服务捕获 profile（HTTP endpoint 或 `curl .../debug/pprof/heap`）
- 结构化日志保证可搜索性
- 网络调试：tcpdump、netstat
- HTTP 请求/响应检查

---

## 交叉引用

- 见 `harness convention performance` 了解识别瓶颈后的优化模式
- 见 `harness convention observability` 了解 Go 运行时监控指标、告警、面板
- 见 `harness convention concurrency`、`harness convention safety`、`harness convention error-return`
