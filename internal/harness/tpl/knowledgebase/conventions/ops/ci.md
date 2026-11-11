---
use: ci
title: CI/CD Conventions
short: 'Get CI/CD conventions: GitHub Actions pipelines, testing with -race, lint, SAST (govulncheck/CodeQL), coverage, Dependabot/Renovate, GoReleaser, AI code review'
group: Operations
---



The specification documents have been processed into AI-friendly content

# Go CI/CD Conventions (持续集成/交付规范)

用 GitHub Actions 搭建生产级 CI/CD 流水线。

## Quick Reference

| 阶段 | 工具 | 用途 |
|---|---|---|
| **Test** | `go test -race` | 单测 + 竞态检测 |
| **Coverage** | `codecov/codecov-action` | 覆盖率上报 |
| **Lint** | `golangci-lint` | 综合 lint |
| **Vet** | `go vet` | 内置静态分析 |
| **SAST** | `gosec`、`CodeQL` | 安全静态分析 |
| **Vuln scan** | `govulncheck` | 已知漏洞检测 |
| **Docker** | `docker/build-push-action` | 多平台镜像构建 |
| **Deps** | Dependabot / Renovate | 自动依赖更新 |
| **Release** | GoReleaser | 自动二进制发布 |
| **AI Review** | Claude Code / Copilot | AI 驱动 PR 评审 |

---

## 测试

按 `go.mod` 适配 Go 版本矩阵：

```
go 1.23   → matrix: ["1.23", "1.24", "1.25", "1.26", "stable"]
go 1.24   → matrix: ["1.24", "1.25", "1.26", "stable"]
go 1.25   → matrix: ["1.25", "1.26", "stable"]
go 1.26   → matrix: ["1.26", "stable"]
```

用 `fail-fast: false`，一个 Go 版本失败不取消其它。

**测试 flags：**
- `-race`：CI 必须跑（抓数据竞态——Go 的未定义行为）
- `-shuffle=on`：随机测试顺序，抓测试间依赖
- `-coverprofile`：生成覆盖率数据
- `git diff --exit-code`：`go mod tidy` 有变更即失败

**集成测试**：用 `-count=1` 禁用缓存——缓存会隐藏 flaky 的服务交互。

---

## Lint

`golangci-lint` 必须在每个 PR 的 CI 运行。仓库根放 `.golangci.yml`。见 `harness convention lint` 了解推荐配置。

---

## 安全 & SAST

CI 必须跑 `govulncheck`——它只报告项目实际调用的代码路径中的漏洞，不同于通用 CVE 扫描器。CodeQL 结果显示在仓库 Security 标签页。

CodeQL 查询套件：
- **default**：标准安全查询
- **security-extended**：额外安全查询（精度略低）
- **security-and-quality**：安全 + 可维护性 + 可靠性检查

产出 Docker 镜像的项目，Docker workflow 里加 Trivy 容器扫描。

---

## 依赖管理

**Dependabot**：minor/patch 更新分组为单 PR；major 更新单独 PR（可能有破坏性变更）。

**Renovate**（更成熟的替代）：原生支持 automerge、分组、调度、regex managers、monorepo。关键优势：
- `gomodTidy`：更新后自动跑 `go mod tidy`
- 原生 automerge：无需单独 workflow
- 更好的分组：更灵活的 PR 分组规则
- regex managers：可更新 Dockerfile、Makefile 中的版本

---

## 发布自动化（GoReleaser）

- **CLI/程序**：交叉编译二进制 + 归档 + 可选 Docker 镜像（`.goreleaser.yml`）
- **库**：只生成 GitHub Release + changelog，跳过 build（最简配置即可）
- **Monorepo/多二进制**：多 `cmd/*` 仓库场景

---

## Docker 构建与推送

多平台镜像 + SBOM + provenance 证明，推送 GHCR 与 Docker Hub，含 Trivy 扫描。

关键细节：
- **QEMU + Buildx**：多平台构建必需
- **`push: false` on PRs**：PR 只构建不推送，验证 Dockerfile 不发布不可信代码
- **Metadata action**：自动生成 semver tag（`v1.2.3` → `1.2.3`、`1.2`、`1`）
- **Provenance + SBOM**：供应链证明
- **权限按 job 作用域**：scan job 仅 `contents: read` + `security-events: write`

---

## AI 驱动代码评审

AI 评审并行 job，按领域与优先级划分：

| Job | 领域 | 优先级 |
|---|---|---|
| `quality` | 代码风格、命名、文档、设计模式 | 建议优先 |
| `correctness` | 错误处理、代码安全、并发 | 阻断优先 |
| `security` | 安全、依赖 | 阻断优先 |
| `quality-depth` | 测试、性能、可观测性、现代化 | 混合 |

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| CI 测试缺 `-race` | 始终 `go test -race` |
| 无 `-shuffle=on` | 随机测试顺序抓测试间依赖 |
| 缓存集成测试结果 | `-count=1` 禁用缓存 |
| 不检查 `go mod tidy` | 加 `go mod tidy && git diff --exit-code` 步骤 |
| 缺 `fail-fast: false` | 一个 Go 版本失败不应取消其它 job |
| 不 pin action 版本 | 用固定 major 版本（`@vN`，非 `@master`） |
| 无 `permissions` 块 | 每 job 遵循最小权限 |
| 忽略 govulncheck 结果 | 修复或带理由抑制 |
| CI 无 AI 评审 | 加 Claude Code 或 Copilot 评审——抓静态分析漏掉的逻辑、安全、架构问题 |

---

## 交叉引用

- 见 `harness convention lint` 了解 golangci-lint 配置
- 见 `harness convention security` 了解安全扫描
- 见 `harness convention testing` 了解测试实践
- 见 `harness convention dependency-management` 了解依赖管理
- 见 `harness convention modernize` 了解现代化流水线
