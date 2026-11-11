---
use: cli
title: CLI Development Conventions
short: 'Get CLI development conventions: command structure, flag handling, configuration layering, version embedding, exit codes, I/O patterns, signal handling, shell completion'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go CLI Development Conventions (CLI 开发规范)

Go CLI 应用应采用 Cobra + Viper 作为默认技术栈：Cobra 提供命令/子命令/flag 结构，Viper 处理来自文件、环境变量、flag 的分层配置。这套组合支撑了 kubectl、docker、gh、hugo 及大多数生产级 Go CLI。对于无子命令、flag 极少的简单单用途工具，标准库 `flag` 已足够。

## Quick Reference

| 关注点 | 包 / 工具 |
|---|---|
| 命令 & flag | `github.com/spf13/cobra` |
| 配置 | `github.com/spf13/viper` |
| Flag 解析 | `github.com/spf13/pflag`（经 Cobra） |
| 彩色输出 | `github.com/fatih/color` |
| 表格输出 | `github.com/olekukonko/tablewriter` |
| 版本注入 | `go build -ldflags` |
| 分发 | `goreleaser` |

---

## Mandatory Rules (强制规范)

| # | Rule | Details |
|---|---|---|
| 1 | `SilenceUsage: true` 必须设置 | 防止每个错误都打印完整 usage |
| 2 | `SilenceErrors: true` 必须设置 | 由自己控制错误输出格式 |
| 3 | 日志走 stderr，输出走 stdout | stdout 是可管道化的程序输出，日志污染数据流 |
| 4 | 退出码遵循 Unix 惯例 | 0 成功、1 通用错误、2 用法错误、126/127 执行/找不到、128+N 信号 |
| 5 | 版本必须在编译期注入 | 用 `-ldflags` 从 git tag 注入，避免硬编码 |
| 6 | 信号处理用 `signal.NotifyContext` | 通过 context 传播取消 |
| 7 | 命令内用 `cmd.OutOrStdout()`/`cmd.ErrOrStderr()` | 禁止直接写 `os.Stdout`/`os.Stderr`，否则测试无法捕获输出 |
| 8 | flag 必须绑定到 Viper | 否则 flag 无法通过 env/config 配置 |

---

## 项目结构

命令组织在 `cmd/myapp/`，每个命令一个文件。`main.go` 保持最小——只调用 `Execute()`：

```
myapp/
├── cmd/
│   └── myapp/
│       ├── main.go              # package main，仅调用 Execute()
│       ├── root.go              # Root 命令 + Viper 初始化
│       ├── serve.go             # "serve" 子命令
│       ├── migrate.go           # "migrate" 子命令
│       └── version.go           # "version" 子命令
├── go.mod
└── go.sum
```

---

## Root 命令

```go
var rootCmd = &cobra.Command{
    Use:           "myapp",
    Short:         "One-line summary",
    SilenceUsage:  true,  // ✓ 阻止每个错误都打印 usage
    SilenceErrors: true,  // ✓ 自己控制错误输出格式
    PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
        initConfig() // 每个子命令前都会执行
        return nil
    },
}
```

要点：
- `SilenceUsage`/`SilenceErrors` 必须为 `true`
- `PersistentPreRunE` 在每个子命令前运行，配置总被初始化
- 日志走 stderr，输出走 stdout

---

## Flag 约束

| 方法 | 用途 |
|---|---|
| `MarkFlagRequired` | 必填 flag |
| `MarkFlagsMutuallyExclusive` | 互斥 flag |
| `MarkFlagsOneRequired` | 多选一 flag |
| `RegisterFlagCompletionFunc` | flag 值补全 |

**Persistent vs Local**：Persistent flag 被所有子命令继承（如 `--config`）；Local flag 仅作用于定义它的命令（如 `--port`）。

---

## 配置分层（Viper）

Viper 按以下顺序解析配置值（优先级从高到低）：

1. **CLI flag**（显式用户输入）
2. **环境变量**（部署配置）
3. **配置文件**（持久化设置）
4. **默认值**（代码内设置）

```yaml
# .myapp.yaml
port: 8080
host: localhost
log-level: info
database:
  dsn: postgres://localhost:5432/myapp
  max-conn: 25
```

以上三层等价：flag `--port 9090`、env `MYAPP_PORT=9090`、配置文件 `port: 9090`。

---

## 退出码

退出码必须遵循 Unix 惯例：

| Code | 含义 | 使用场景 |
|---|---|---|
| 0 | 成功 | 正常完成 |
| 1 | 通用错误 | 运行时失败 |
| 2 | 用法错误 | 非法 flag 或参数 |
| 64-78 | BSD sysexits | 特定错误分类 |
| 126 | 无法执行 | 权限拒绝 |
| 127 | 命令未找到 | 缺少依赖 |
| 128+N | 信号 N | 被信号终止（如 130 = SIGINT） |

---

## I/O 模式

- **stdout vs stderr**：绝不把诊断输出写到 stdout——stdout 是程序输出（可管道化），stderr 用于日志/错误/诊断
- **管道 vs 终端检测**：检查 stdout 的 `os.ModeCharDevice`
- **机器可读输出**：支持 `--output` flag 提供 table/json/plain 格式
- **颜色**：用 `fatih/color`，输出非终端时自动禁用

---

## 信号处理

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

// 优雅关闭 HTTP 服务
srv.Shutdown(ctx)
```

---

## Shell 补全

Cobra 自动生成 bash、zsh、fish、PowerShell 补全。提供 `completion` 子命令并自定义 flag/参数补全。

---

## 测试 CLI 命令

用 `cmd.OutOrStdout()`/`cmd.ErrOrStderr()`（而非 `os.Stdout`/`os.Stderr`），使输出可被测试捕获：

```go
func TestServeCmd(t *testing.T) {
    buf := new(bytes.Buffer)
    rootCmd.SetOut(buf)
    rootCmd.SetArgs([]string{"serve", "--port", "9090"})
    require.NoError(t, rootCmd.Execute())
    assert.Contains(t, buf.String(), "listening on :9090")
}
```

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| 直接写 `os.Stdout` | 测试无法捕获。用 `cmd.OutOrStdout()` |
| 在 `RunE` 内调 `os.Exit()` | Cobra 错误处理、defer、清理代码都不执行。返回错误，让 `main()` 决定 |
| 不绑定 flag 到 Viper | flag 无法通过 env/config 配置。每个可配置 flag 都调 `viper.BindPFlag` |
| 缺 `viper.SetEnvPrefix` | `PORT` 与其他工具冲突。用前缀（`MYAPP_PORT`）命名空间化 env |
| 日志写到 stdout | Unix 管道串联 stdout——日志污染下游数据流。日志走 stderr |
| 每个错误都打印 usage | 噪声。设 `SilenceUsage: true`，完整 usage 留给 `--help` |
| 配置文件设为必需 | 无配置文件的用户崩溃。忽略 `viper.ConfigFileNotFoundError`——配置应为可选 |
| 不用 `PersistentPreRunE` | 配置初始化必须先于任何子命令。用 root 的 `PersistentPreRunE` |
| 硬编码版本字符串 | 版本与 tag 脱节。构建期从 git tag 经 `ldflags` 注入 |
| 不支持 `--output` 格式 | 脚本无法解析人类可读输出。加 JSON/table/plain 供机器消费 |

---

## 交叉引用

- 见 `harness convention cobra` 了解命令树、Args 校验器、补全的专项规范
- 见 `harness convention viper` 了解配置分层（flag → env → file → default）专项规范
- 见 `harness convention directory` 了解项目目录布局
- 见 `harness convention testing` 了解通用 Go 测试模式
