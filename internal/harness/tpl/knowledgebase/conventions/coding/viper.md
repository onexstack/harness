---
use: viper
title: Viper Conventions
short: 'Get viper conventions: layered precedence (flag > env > file > KV > default), BindPFlag, env binding with key replacer, Unmarshal with mapstructure tags, hot reload, test isolation'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Viper Conventions (viper 配置分层规范)

Viper 按固定优先级从多个来源解析配置值。它没有面向用户的界面——不定义命令或 flag，只回答「键 X 当前的值是什么」，从高到低遍历来源层。

## 优先级管道

Viper 按以下顺序解析键（先设者胜出）：

```
1. 显式 Set()       — viper.Set("key", val)        最高优先级
2. flag             — 绑定的 pflag.Flag
3. env var          — BindEnv / AutomaticEnv
4. config file      — ReadInConfig / MergeInConfig
5. KV remote        — etcd / Consul
6. default          — viper.SetDefault("key", val)  最低优先级
```

该管道固定不可重排。理解它可避免大多数 viper bug：一个「本应」来自配置文件的键，可能被 env var 或带默认值的 flag 遮蔽。

---

## Mandatory Rules (强制规范)

| # | Rule | Details |
|---|---|---|
| 1 | `SetEnvPrefix` + `SetEnvKeyReplacer` + `AutomaticEnv` 三者一起配 | 缺任何一个都会导致嵌套键静默无法解析 |
| 2 | 优雅处理 `ConfigFileNotFoundError` | 配置文件缺失不应让仅靠 flag/env 运行的守护进程崩溃 |
| 3 | 配置结构体必须加 `mapstructure` tag | 隐式映射会静默漏掉嵌套与下划线命名字段 |
| 4 | 测试用 `viper.New()`，绝不用全局实例 | 全局实例跨测试累积状态 |
| 5 | 在 `Execute()` 前绑定 flag | 在 `RunE` 内绑定太晚，cobra 在 `RunE` 前已解析 flag |

---

## 配置文件读取

```go
viper.SetConfigName("config")
viper.AddConfigPath("$HOME/.myapp")
if err := viper.ReadInConfig(); err != nil {
    var notFound *viper.ConfigFileNotFoundError
    if !errors.As(err, &notFound) {
        return fmt.Errorf("reading config: %w", err) // 只传播真实错误
    }
}
```

`ConfigFileNotFoundError` 必须优雅处理——配置文件通常是可选的。

---

## Env 绑定与 key replacer

这是 viper 中 bug 密度最高的区域。三个设置必须一起接：

```go
// ✓ 正确 — 三者启动时一起接
viper.SetEnvPrefix("MYAPP")                             // 防冲突：PORT → MYAPP_PORT
viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))  // database.host → MYAPP_DATABASE_HOST
viper.AutomaticEnv()

// ✗ 错误 — 缺 SetEnvKeyReplacer，viper 会找 MYAPP_DATABASE.HOST（保留点号）
```

---

## Flag 绑定（cobra 集成缝）

在 `PersistentPreRunE` 中绑定 cobra flag 到 viper（避免 `init()`，见 `harness convention design-patterns`「避免 init()」）——绝不在 `RunE` 内（配置加载已在 `PersistentPreRunE` 运行）：

```go
func initConfig() {
    rootCmd.PersistentFlags().Int("port", 8080, "listen port")
    viper.BindPFlag("port", rootCmd.PersistentFlags().Lookup("port"))
    // viper.BindPFlags(cmd.Flags()) — 一次绑定整个 FlagSet
}
```

---

## 结构体反序列化

`viper.Unmarshal` 用 `mapstructure` 把解析后的配置映射进结构体：

```go
type Config struct {
    Port     int `mapstructure:"port"`
    Database struct {
        MaxConn int `mapstructure:"max_conn"` // 显式 tag：mapstructure 不会把下划线转驼峰
    } `mapstructure:"database"`
}
var cfg Config
viper.Unmarshal(&cfg)
```

**始终用 `mapstructure` tag**——嵌套结构体与下划线命名字段的隐式映射是脆弱的。优先用 `UnmarshalKey("database", &dbCfg)` 而非 `Sub("database").Unmarshal`——后者在键缺失时要求 nil 检查。

---

## 子配置树

`viper.Sub("database")` 返回作用域到前缀的新 `*viper.Viper`，键不存在时返回 **nil**——调用前必须 nil 检查。优先用 `UnmarshalKey("database", &dbCfg)` 彻底避免 nil 风险。

---

## 热加载

```go
viper.WatchConfig()
viper.OnConfigChange(func(e fsnotify.Event) { /* 重新应用变更的值 */ })
```

`WatchConfig` 用 fsnotify 监听 inode。vim/neovim 等原子写（rename）替换 inode——回调可能不触发。用 `echo >> config.yaml` 测试热加载，而非编辑器保存。

---

## 测试隔离

**绝不在测试中用全局 viper**——状态跨用例泄漏。每个测试用 `viper.New()` 隔离：

```go
v := viper.New()
v.SetConfigFile("testdata/config.yaml")
require.NoError(t, v.ReadInConfig())
```

---

## Common Mistakes (常见错误)

| 错误 | 原因 | 修复 |
|---|---|---|
| `AutomaticEnv` 缺 `SetEnvKeyReplacer` | `database.host` 找 `MYAPP_DATABASE.HOST`（点号保留），永远不匹配 | `AutomaticEnv` 前加 `SetEnvKeyReplacer(strings.NewReplacer(".", "_"))` |
| 结构体字段缺 `mapstructure` tag | 静默漏掉嵌套与下划线命名字段 | 每个字段加 `mapstructure:"key_name"` |
| 测试用全局 viper | 一个测试的状态污染下一个，导致顺序相关 flaky | 每个测试 `viper.New()` |
| 缺 `ConfigFileNotFoundError` 检查 | 缺配置文件使仅靠 flag/env 运行的服务崩溃 | `errors.As(err, &notFound)` 只传播非 not-found 错误 |

---

## 交叉引用

- 见 `harness convention cli` 了解通用 CLI 架构——项目布局、退出码、信号处理、cobra+viper 集成
- 见 `harness convention cobra` 了解命令树与 flag 定义/绑定
- 见 `harness convention testing` 了解通用 Go 测试模式
