---
use: refactoring
title: Refactoring Conventions
short: 'Get refactoring conventions: coverage-adaptive safety net, tool-driven behavior-preserving transforms (gopls Rename/Inline/Extract), atomic commits, breaking import cycles, type alias migration'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Refactoring Conventions (安全重构规范)

重构（Fowler）是改变代码内部结构以使其更易理解或更易修改，**不改变可观察行为**。Go 工具能「按构造」证明若干变换是行为保持的——例如 gopls 宁可拒绝 Rename 也不冒构建破坏的风险。

## 核心循环

**理解 → 安全网 → 小的工具驱动步骤 → 验证 → 原子单类提交。** 重复。

1. **理解** — 用 gopls 映射变更的影响范围（引用、调用层级、包 API）
2. **安全网** — 覆盖率不足时先补测试。策略门控于**影响范围**的覆盖率，而非全局覆盖率
3. **小的工具驱动步骤** — 优先机械、工具驱动的变换而非手改
4. **验证** — `go build ./... && go vet ./... && go test ./...`；并发变更加 `-race`，热路径加 `benchstat`
5. **原子单类提交** — 提交纯结构或纯行为，绝不同时

---

## Hard Rules (强制规则)

| # | Rule | Details |
|---|---|---|
| 1 | 结构与行为变更绝不同一 commit/PR | 审查重命名与审查功能副作用需要不同姿态，混在一起迫使审查者同时戴两顶帽子 |
| 2 | 代码搬移与代码优化拆成两个顺序 PR | 搬移靠 gopls+build/test 证明安全，优化需 benchmark + 更仔细的正确性阅读 |
| 3 | 每个 PR 100–500 行 | 小到一次读完，大到仍是连贯变更 |
| 4 | 优先 gopls Rename/Inline 而非 LLM 手改 | 两者按构造行为保持；手改跨数十调用点无此保证且会漏 |
| 5 | 多处重复变更时生成重写工具 | 按能力递增：`gofmt -r` → `eg` → `gopatch` → `go/analysis` fixer |
| 6 | 跨包搬移类型用 type alias（`type A = B`） | 官方渐进式修复机制，新旧名可互换，调用方增量迁移 |
| 7 | 先消费者侧接口打破 import cycle | Go 隐式满足接口，生产包无需 import 消费者接口 |
| 8 | 触碰以下情况前人工签字 | 跨包搬移/拆包、导出 API 变更/废弃、删除、新 major 版本、无测试代码 |
| 9 | 重命名后 grep tag 与反射引用 | gopls Rename 只防编译破坏，看不到 struct tag、`text/template` 字段、`reflect` 分派 |
| 10 | 步骤改逻辑（非形状）时加载 security/safety | 机械变换不会引入漏洞，但行为变更会 |
| 11 | 每步从干净已提交基线开始 | 红了就 revert 而非往前 debug |

---

## 何时不重构

重构是投资，只有未来变更会用到时才划算。以下情况质疑或跳过：

- **代码能跑且无计划再碰** — 稳定、很少读的包不值得为重构而重构
- **关键生产代码无测试** — 不要直接重构，先写表征测试基线 + 显式签字
- **期限紧** — 分阶段、人工审查的重构需要每个 PR 之间的审查带宽
- **没有明确目的** — 「重构一下」而无原因，是为重构而重构

---

## 风险分层

| 风险 | 变换 | 安全要求 |
|---|---|---|
| **低** | gopls Rename、Extract Variable/Constant、Inline Variable、`gofmt -s`、组织 import | 步骤后 build/vet/test 即可 |
| **中** | Extract Function/Method、跨包 Inline Call、单参数增删、引入泛型 | 先补影响范围定向测试 |
| **高** | 跨多调用者改签名、跨包搬移类型/函数、拆/并包、打破 import cycle、导出 API 变更 | 完整安全网 + 落地前人工检查点 |

**诊断**：1- gopls 拒绝 Rename/Inline 是真实语义危险，调查遮蔽/接口冲突 2- `go vet` 步骤后报新问题，提交前修复 3- `go test -race` 报任何竞态即停 4- 热路径 `benchstat` 非 `~` 即停，回归性能的「重构」是行为变更 5- `go tool cover -func` 作用域到 `-coverpkg=./...` 作进度门控。

---

## 工作流：Plan → Stage → Land

任何规模的重构不以单 commit 甚至单 PR 落地——它作为**有序的、独立可审查的小 PR 序列**落地，staged 在重构分支上，每次合并有人工批准。

- 规划门控与重构清单
- 三个相互作用的排序（结构先于行为、避免冲突、依赖顺序）
- `refactor/<topic>` 分支与每变更 worktree/PR 的 git 模型
- 何时并行 vs 串行
- `// REFACTOR(step N): ...` 标记约定

---

## 交叉引用

- 见 `harness convention coding` 了解命名目标（重命名改*成*什么）
- 见 `harness convention directory` 了解目标目录/包布局
- 见 `harness convention modernize` 了解版本驱动的惯用法更新
- 见 `harness convention design-patterns` 了解目标模式（options struct、DI、消费者侧接口）
- 见 `harness convention testing` 了解使安全网可信的测试实践
- 见 `harness convention security`/`harness convention safety` 了解改逻辑（非形状）步骤的审查
