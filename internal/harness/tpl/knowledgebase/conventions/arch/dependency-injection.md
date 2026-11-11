---
use: dependency-injection
title: Dependency Injection Conventions
short: 'Get dependency injection conventions: manual constructor injection vs wire/dig/fx, constructor injection, composition root, DI library decision table'
group: Architecture & Design
---



The specification documents have been processed into AI-friendly content

# Dependency Injection Conventions (依赖注入规范)

依赖注入（DI）是把依赖传给组件，而非让组件自己创建或查找。在 Go 中，这是构建可测试、松耦合应用的方式——服务声明需要什么，调用方（或容器）提供它。

## Best Practices (最佳实践)

| # | Rule | Details |
|---|---|---|
| 1 | 依赖必须经构造器注入 | 绝不用全局变量或 `init()` 做服务初始化 |
| 2 | harness 脚手架项目默认用 google/wire（编译期 DI） | 见 `harness convention scaffold` 的 `go generate` 步骤；非脚手架的小项目（< 10 服务）可手动构造器注入 |
| 3 | 接口定义在消费方 | 接受接口、返回结构体 |
| 4 | 禁用全局注册表或包级 service locator | |
| 5 | DI 容器只存在于组合根（`main()`/启动） | 绝不把容器作为依赖传递 |
| 6 | 优先惰性初始化 | 仅首次请求时创建服务 |
| 7 | 有状态服务用单例，无状态用 transient | DB 连接、缓存用单例 |
| 8 | 在接口边界 mock | DI 使其trivial |
| 9 | 保持依赖图浅 | 深链是设计问题信号 |
| 10 | 按项目规模与团队选 DI 库 | 见决策表 |

---

## 手动构造器注入（无库）

```go
// ✓ 正确 — 显式依赖、可测试
type UserService struct {
    db     UserStore
    mailer Mailer
    logger *slog.Logger
}

func NewUserService(db UserStore, mailer Mailer, logger *slog.Logger) *UserService {
    return &UserService{db: db, mailer: mailer, logger: logger}
}

// main.go — 手动 wiring
func main() {
    logger := slog.Default()
    db := postgres.NewUserStore(connStr)
    mailer := smtp.NewMailer(smtpAddr)
    userSvc := NewUserService(db, mailer, logger)
    orderSvc := NewOrderService(db, logger)
    api := NewAPI(userSvc, orderSvc, logger)
    api.ListenAndServe(":8080")
}
```

```go
// ✗ 错误 — 硬编码依赖、不可测试
type UserService struct {
    db *sql.DB
}

func NewUserService() *UserService {
    db, _ := sql.Open("postgres", os.Getenv("DATABASE_URL")) // 隐藏依赖
    return &UserService{db: db}
}
```

手动 DI 在以下情况崩坏：15+ 服务交叉依赖、需要生命周期管理（健康检查、优雅关闭）、想惰性初始化或作用域容器、wiring 顺序脆弱难维护。

---

## DI 库决策表

| 标准 | Manual | google/wire | uber-go/dig + fx | samber/do |
|---|---|---|---|---|
| **项目规模** | 小（< 10 服务） | 中-大 | 大 | 任意 |
| **类型安全** | 编译期 | 编译期（codegen） | 运行时（反射） | 编译期（泛型） |
| **代码生成** | 无 | 必需（`wire_gen.go`） | 无 | 无 |
| **反射** | 无 | 无 | 是 | 无 |
| **惰性加载** | 手动 | 无（全 eager） | 内置（fx） | 内置 |
| **单例** | 手动 | 内置 | 内置 | 内置 |
| **作用域/模块** | 手动 | Provider sets | 模块系统（fx） | 内置（分层） |
| **健康检查** | 手动 | 手动 | 手动 | 内置接口 |
| **优雅关闭** | 手动 | 手动 | 内置（fx） | 内置接口 |
| **Go 版本** | 任意 | 任意 | 任意 | 1.18+（泛型） |
| **学习曲线** | 无 | 中 | 高 | 低 |

> **harness 项目注意**：harness 脚手架默认用 google/wire 做编译期 DI（见 `harness convention scaffold` 的 `go generate` 步骤）。本决策表仅作通用选型参考，项目内以 onexstack 生态约定为准。

---

## 何时采用 DI 库

| 信号 | 动作 |
|---|---|
| < 10 服务，依赖简单 | 保持手动构造器注入 |
| 10-20 服务，有横切关注点 | 考虑 DI 库 |
| 20+ 服务，需生命周期管理 | 强烈推荐 |
| 需健康检查、优雅关闭 | 用内置生命周期支持的库 |
| 团队不熟 DI 概念 | 先手动，增量迁移 |

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| 全局变量作依赖 | 经构造器或 DI 容器传递 |
| `init()` 做服务初始化 | `main()` 或容器内显式初始化 |
| 依赖具体类型 | 消费边界接受接口 |
| 到处传容器（service locator） | 注入具体依赖，而非容器 |
| 深依赖链（A→B→C→D→E） | 扁平化——多数服务应直接依赖 repository 与 config |
| 每请求新建容器 | 每应用一个容器；请求级隔离用 scope |

---

## 交叉引用

- 见 `harness convention structs-interfaces` 了解接口设计与组合
- 见 `harness convention testing` 了解依赖注入测试
- 见 `harness convention directory` 了解 DI 初始化位置
- 见 `harness convention architecture` 了解分层架构与依赖方向
