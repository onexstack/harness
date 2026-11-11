---
use: modernize
title: Modernize Conventions
short: 'Get Go modernization conventions: deprecated package migrations, language feature adoption, standard library upgrades, migration priority guide, modernize linter'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Code Modernization Conventions (代码现代化规范)

持续用现代等价物替换过时模式。范围覆盖最近三年的 Go 现代化（Go 1.21 至 1.26，2023–2026）。

## 工作流

1. 检查 `go.mod`/`go.work` 确定当前 Go 版本
2. 对照版本表建议升级
3. 读项目根 `.modernize` 文件——已忽略的建议不要重复提
4. 基于目标 Go 版本扫描代码库
5. 用 `modernize` linter（golangci-lint v2.6.0+）检测
6. 上下文化建议——开发者正编码时只建议当前相关文件
7. 大型代码库并行扫描（弃用包、语言特性、标准库、测试模式、工具链五类）
8. 建议依赖更新前跑 `go mod tidy` + 测试套件
9. 开发者明确忽略的建议写入 `.modernize`

### `.modernize` 文件格式

```
# Ignored modernization suggestions
# Format: <date> <category> <description>
2026-01-15 slog-migration Team decided to keep zap for now
2026-02-01 math-rand-v2 Legacy module requires math/rand compatibility
```

---

## 弃用包迁移表

| 弃用 | 替换 | 自版本 |
|---|---|---|
| `math/rand` | `math/rand/v2` | Go 1.22 |
| `crypto/elliptic`（多数函数） | `crypto/ecdh` | Go 1.21 |
| `reflect.SliceHeader`、`StringHeader` | `unsafe.Slice`、`unsafe.String` | Go 1.21 |
| `reflect.PtrTo` | `reflect.PointerTo` | Go 1.22 |
| `runtime.GOROOT()` | `go env GOROOT` | Go 1.24 |
| `runtime.SetFinalizer` | `runtime.AddCleanup` | Go 1.24 |
| `crypto/cipher.NewOFB`、`NewCFB*` | AEAD 模式或 `NewCTR` | Go 1.24 |
| `golang.org/x/crypto/sha3` | `crypto/sha3` | Go 1.24 |
| `golang.org/x/crypto/hkdf` | `crypto/hkdf` | Go 1.24 |
| `golang.org/x/crypto/pbkdf2` | `crypto/pbkdf2` | Go 1.24 |
| `testing/synctest.Run` | `testing/synctest.Test` | Go 1.25 |
| `crypto/rsa.EncryptPKCS1v15`（新加密） | RSA-OAEP 或 HPKE/KEM | Go 1.26 |
| `httputil.ReverseProxy.Director` | `ReverseProxy.Rewrite` | Go 1.26 |

---

## 迁移优先级

### 高优先级（安全与正确性）

1. 移除循环变量遮蔽拷贝（Go 1.22+）——防细微 bug
2. `math/rand` 换 `math/rand/v2`（Go 1.22+）——移除 `rand.Seed`
3. 用户文件路径用 `os.Root`（Go 1.24+）——防路径穿越
4. 跑 `govulncheck`（Go 1.22+）——抓已知漏洞
5. 用 `errors.Is`/`errors.As` 替代直接比较（Go 1.13+）
6. 迁移弃用 crypto 包（Go 1.24+）——安全关键

### 中优先级（可读性与可维护性）

7. `interface{}` 换 `any`（Go 1.18+）
8. 用 `min`/`max` 内置（Go 1.21+）
9. 用 `range` over int（Go 1.22+）
10. 用 `slices`/`maps` 包（Go 1.21+）
11. 用 `cmp.Or` 做默认值（Go 1.22+）
12. 用 `sync.OnceValue`/`sync.OnceFunc`（Go 1.21+）
13. 用 `sync.WaitGroup.Go`（Go 1.25+）
14. 测试用 `t.Context()`（Go 1.24+）
15. benchmark 用 `b.Loop()`（Go 1.24+）

### 低优先级（渐进改进）

16. 迁移到 `slog`（Go 1.21+）
17. 采纳迭代器（Go 1.23+）
18. `sort.Slice` 换 `slices.SortFunc`（Go 1.21+）
19. 用 `strings.SplitSeq`（Go 1.24+）
20. 工具依赖移到 `go.mod` tool 指令（Go 1.24+）
21. 生产构建启用 PGO（Go 1.21+）
22. 升级 golangci-lint v2 + modernize linter
23. CI 加 `govulncheck`
24. 设月度现代化 CI 流水线
25. `encoding/json/v2` 仅显式 `GOEXPERIMENT=jsonv2` 时评估（实验）
26. CI 设 AI 驱动代码评审

---

## 版本 Changelog

| 版本 | 发布 | Changelog |
|---|---|---|
| Go 1.21 | 2023-08 | https://go.dev/doc/go1.21 |
| Go 1.22 | 2024-02 | https://go.dev/doc/go1.22 |
| Go 1.23 | 2024-08 | https://go.dev/doc/go1.23 |
| Go 1.24 | 2025-02 | https://go.dev/doc/go1.24 |
| Go 1.25 | 2025-08 | https://go.dev/doc/go1.25 |
| Go 1.26 | 2026-02 | https://go.dev/doc/go1.26 |

---

## 交叉引用

- 见 `harness convention refactoring` 了解把大规模现代化作为小 PR 分阶段落地
- 见 `harness convention lint` 了解 modernize linter 配置
- 见 `harness convention concurrency`、`harness convention testing`、`harness convention dependency-management`
