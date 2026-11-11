---
use: cobra
title: Cobra Conventions
short: 'Get cobra conventions: command tree, RunE hook chain, Args validators, persistent vs local flags, command groups, completions, doc generation, testing with SetArgs/SetOut'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Cobra Conventions (cobra 命令树规范)

Cobra 是 Go CLI 的事实标准，提供命令/子命令树、flag 解析（经 `pflag`）、参数校验、shell 补全与文档生成。它**不**处理配置分层——那是 viper 的职责。

## Cobra vs Viper

| 关注点 | cobra | viper |
|---|---|---|
| 职责 | 命令树、flag、参数校验、补全 | 配置值解析 |
| 面向用户？ | 是——子命令、flag、帮助文本 | 否——纯 key-value 解析器 |
| 独立使用？ | 是——仅 flag 的 CLI 只需 cobra | 是——读 YAML + env 的守护进程只需 viper |
| 集成缝 | 经 `BindPFlag` 把 `pflag.Flag` 交给 viper | 把 cobra flag 当作最高优先级层 |

---

## Mandatory Rules (强制规范)

| # | Rule | Details |
|---|---|---|
| 1 | 始终用 `RunE`，绝不用 `Run` | `Run` 不能返回错误，唯一出路是 `os.Exit` 或 panic，绕过 defer |
| 2 | 配置初始化放 `PersistentPreRunE` | 它在每个子命令前运行，是 viper 绑定与鉴权检查的正确位置 |
| 3 | 用 `Args` 校验参数，不在 `RunE` 内写 `len(args)` | `Args` 提供 cobra 标准错误消息，`MatchAll` 可组合校验器 |
| 4 | 所有输出用 `cmd.OutOrStdout()`/`cmd.ErrOrStderr()` | 直接写 `os.Stdout` 无法被测试捕获 |
| 5 | 每个测试重建命令树 | cobra 跨 `Execute()` 调用累积 flag 状态 |

---

## 命令树

```go
var rootCmd = &cobra.Command{
    Use:          "myapp",
    Short:        "One-line summary",
    SilenceUsage: true,  // ✓ 阻止每个错误都打印 usage
    SilenceErrors: true, // ✓ 自己控制错误输出格式
}
```

用 `AddGroup` 在帮助输出中标注子命令——在引用它们的 `AddCommand` 调用**之前**注册 group，cobra 不回溯分配。

---

## Run* 钩子族

Cobra 命令有五个按序执行的运行钩子：

```
PersistentPreRunE → PreRunE → RunE → PostRunE → PersistentPostRunE
```

关键规则：

- **始终用 `*E` 变体**——非 `E` 形式不能返回错误
- root 的 `PersistentPreRunE` 在**每个**子命令前运行——用于配置初始化与鉴权检查
- 子命令的 `PersistentPreRunE` **完全替换**父命令的——需要两者时显式调用父命令的
- `PostRunE` 仅在 `RunE` 成功后执行

---

## Args 校验器

Cobra 在 `RunE` 前校验位置参数。绝不在 `RunE` 内写 `len(args)` 检查——那会绕过 cobra 的标准错误消息。

内置：`NoArgs`、`ExactArgs(n)`、`MinimumNArgs(n)`、`MaximumNArgs(n)`、`RangeArgs(min,max)`、`OnlyValidArgs`、`ExactValidArgs(n)`。用 `MatchAll(v1, v2)` 组合。自定义校验器：`func(cmd *cobra.Command, args []string) error`。

---

## Flag

Cobra 委托 `pflag` 解析。**Persistent flag**（`PersistentFlags()`）被所有子命令继承；**local flag**（`Flags()`）仅作用于声明命令。

```go
rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file path") // 被所有子命令继承
serveCmd.Flags().IntVar(&port, "port", 8080, "listen port")                     // 仅 serveCmd
serveCmd.MarkFlagRequired("port")
serveCmd.MarkFlagsMutuallyExclusive("json", "yaml")
```

---

## 补全

Cobra 自动生成 shell 补全，可扩展：

- **`ValidArgs []string`** — 静态位置参数补全
- **`ValidArgsFunction`** — 动态：`func(cmd, args, toComplete string) ([]string, ShellCompDirective)`。返回 `ShellCompDirectiveNoFileComp` 抑制文件回退
- **`RegisterFlagCompletionFunc(name, fn)`** — flag 值补全

---

## 测试命令

```go
func TestServeCmd(t *testing.T) {
    buf := new(bytes.Buffer)
    rootCmd.SetOut(buf)
    rootCmd.SetArgs([]string{"serve", "--port", "9090"})
    require.NoError(t, rootCmd.Execute())
    assert.Contains(t, buf.String(), "listening on :9090")
}
```

Cobra 跨 `Execute()` 调用累积 flag 状态——每个测试构建全新的命令树。

---

## Common Mistakes (常见错误)

| 错误 | 原因 | 修复 |
|---|---|---|
| 用 `Run` 而非 `RunE` | 不能返回错误，只能 `os.Exit` 或 panic，绕过 defer | 用 `RunE`，返回错误，让 cobra 处理退出 |
| 在 `RunE` 内写 `len(args)` 检查 | 绕过 cobra 标准错误消息 | 在命令上声明 `Args: cobra.ExactArgs(1)` |
| 直接写 `os.Stdout` | 测试无法捕获输出 | 用 `cmd.OutOrStdout()`/`cmd.ErrOrStderr()` |
| 子命令 `PersistentPreRunE` 静默丢弃父命令的 | cobra 不链式调用，子命令完全替换父钩子 | 从子命令钩子显式调 `parent.PersistentPreRunE(cmd, args)` |
| 测试间复用 root 命令 | cobra 累积 flag 状态，第二次 `Execute()` 看到第一次的 flag | 每个测试构建全新命令树 |

---

## 交叉引用

- 见 `harness convention cli` 了解通用 CLI 架构——项目布局、退出码、信号处理、I/O 模式
- 见 `harness convention viper` 了解配置分层（flag → env → file → default 优先级）
- 见 `harness convention testing` 了解通用 Go 测试模式
