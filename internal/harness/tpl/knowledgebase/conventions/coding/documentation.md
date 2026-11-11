---
use: documentation
title: Documentation Conventions
short: 'Get documentation conventions: godoc comments, README structure, CONTRIBUTING, CHANGELOG (Keep a Changelog), Example tests, API docs, llms.txt'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Documentation Conventions (文档规范)

写同时服务人类与 AI 助手的文档。好的文档让代码可发现、可理解、可维护。

## Writing Principles (写作原则)

| 原则 | 说明 |
|---|---|
| **Concision 简洁** | 写承载思想的最短版本，删除装饰与空洞过渡，不丢事实与警告 |
| **Intent over paraphrase 意图而非复述** | 代码展示 *what*，文档解释 *why* 存在、*when* 用、*what constraints*。只复述签名的注释浪费读者时间 |
| **No invented context 不编造上下文** | 省略无据理由、营销词（seamlessly/robust/enterprise-grade）、未来承诺 |
| **Preserve meaning 保留语义** | 保持情态词（must/should/may 是不同义务）、条件、警告、必需动作 |

**看到就删的反模式**：纯复述注释（godoc 要求名字作前缀，但禁止止步于此）、签名复述、营销词汇、无据未来声明、空洞过渡、模板填充。

---

## 文档清单

每个 Go 项目按优先级需要：

| 项 | 必需 | 库 | 应用 |
|---|---|---|---|
| 导出函数 doc comment | 是 | 是 | 是 |
| 包注释（`// Package foo...`） | 是 | 是 | 是 |
| README.md | 是 | 是 | 是 |
| LICENSE | 是 | 是 | 是 |
| 入门/安装 | 是 | 是 | 是 |
| 可运行代码示例 | 是 | 是 | 是 |
| CONTRIBUTING.md | 建议 | 是 | 是 |
| CHANGELOG.md 或 GitHub Releases | 建议 | 是 | 是 |
| Example 测试函数（`ExampleXxx`） | 建议 | 是 | 否 |
| API 文档（OpenAPI 等） | 如适用 | 也许 | 也许 |
| llms.txt | 建议 | 是 | 是 |

---

## 函数与方法 Doc Comment

每个导出函数/方法必须有 doc comment。复杂内部函数也应注释。

注释以函数名 + 动词短语开头，聚焦 **why/when**，不复述代码已展示的内容：

```go
// CalculateDiscount computes the final price after applying tiered discounts.
// Discounts are applied progressively based on order quantity: each tier unlocks
// additional percentage reduction. Returns an error if the quantity is invalid or
// if the base price would result in a negative value after discount application.
//
// Returns ErrInvalidPrice if basePrice is negative.
// Returns ErrInvalidQuantity if quantity is zero or negative.
func CalculateDiscount(basePrice float64, quantity int, tiers []DiscountTier) (float64, error) {
    // implementation
}
```

---

## README 结构

README 应按以下固定章节顺序：

1. **Title** — 项目名作 `# heading`
2. **Badges** — shields.io 徽章（Go 版本、license、CI、覆盖率、Go Report Card）
3. **Summary** — 1-2 句说明项目做什么
4. **Demo** — 代码片段、GIF、截图或视频
5. **Getting Started** — 安装 + 最小可运行示例
6. **Features / Specification** — 详细特性列表
7. **Contributing** — 链接到 CONTRIBUTING.md
8. **Contributors** — 感谢贡献者
9. **License** — license 名 + 链接

---

## CONTRIBUTING & Changelog

**CONTRIBUTING.md** — 让贡献者 10 分钟内上手：前置条件、clone、build、test、PR 流程。若 setup 超 10 分钟，改进流程（加 Makefile、docker-compose 或 devcontainer）。

**Changelog** — 用 [Keep a Changelog](https://keepachangelog.com/) 格式或 GitHub Releases。每条目回答「对读者改了什么」——无用户可见影响的内构重构归入提交历史。别把修复的边界 case 夸大为「可靠性改进」。

---

## 库专属文档

- **Go Playground demo** — 可运行 demo，doc comment 中用 `// Play: https://go.dev/play/p/xxx` 链接
- **Example 测试函数** — 在 `_test.go` 写 `func ExampleXxx()`，是可执行文档，由 `go test` 验证
- **大量代码示例** — doc comment 含多个常见用例示例
- **godoc** — doc comment 渲染在 pkg.go.dev，本地用 `go doc` 预览
- **注册可发现性** — 加入 Context7、DeepWiki、OpenDeep、zRead

---

## 应用/CLI 专属文档

- **安装方式** — 预编译二进制（GoReleaser）、`go install`、Docker 镜像、Homebrew
- **CLI 帮助文本** — `--help` 全面，是首要文档
- **配置文档** — 记录所有 env var、配置文件、CLI flag

---

## API 文档

| API 风格 | 格式 | 工具 |
|---|---|---|
| REST/HTTP | OpenAPI 3.x | swaggo/swag（从注解自动生成） |
| 事件驱动 | AsyncAPI | 手动或 code-gen |
| gRPC | Protobuf | buf、grpc-gateway |

优先从代码注解自动生成。

---

## AI 友好文档

- **llms.txt** — 仓库根放 `llms.txt`，给 LLM 结构化项目概览
- **结构化格式** — 用 OpenAPI、AsyncAPI 或 protobuf 做机器可读 API 文档
- **一致的 doc comment** — 结构良好的 godoc 注释易被 AI 工具解析

---

## 交叉引用

- 见 `harness convention coding` 了解 doc comment 中的命名约定
- 见 `harness convention testing` 了解 Example 测试函数
- 见 `harness convention directory` 了解文档文件归属
