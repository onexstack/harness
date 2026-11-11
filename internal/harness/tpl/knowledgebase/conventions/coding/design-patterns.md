---
use: design-patterns
title: Design Patterns Conventions
short: 'Get design patterns conventions: functional options, constructors, error flow, resource management, graceful shutdown, resilience, data handling, streaming'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Design Patterns Conventions (设计模式与惯用法规范)

生产级 Go 代码的惯用模式。

## 强制规则（Review 阻断项）

以下规则在 `prd review` 门禁中按 **强制** 执行（违例阻断提交）；其余模式与惯用法为 **建议** 级（review 给出提示但不阻断）。

| # | 规则 | 说明 |
|---|---|---|
| 1 | 每次外部调用加超时 | `context.WithTimeout`/`WithDeadline`，禁止无界挂起 goroutine |
| 2 | 重试必须检查 context 取消 | 尝试之间查 `ctx.Err()`，配合退避 |
| 3 | 打开资源后立即 `defer Close()` | 避免后续改动意外跳过清理 |
| 4 | 错误分支先处理（early return） | 保持 happy path 扁平 |
| 5 | panic 仅用于 bug 而非预期错误 | 预期错误用返回值，调用方可处理 |
| 6 | 枚举从 1 开始（0 = Unknown 哨兵） | 零值不应静默通过首个成员 |
| 7 | 构造器优先 functional options | 校验失败返回 error，扩展性更好 |

## 模式选型决策表（场景 → 模式 → Go 惯用写法）

选型时优先复用已知模式而非手写。完整 58 模式参考（意图/适用/不适用/代码）见 `harness rag "<场景>"`（语料位于 knowledgebase/design-patterns/）。

### 创建型 Creational

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Simple Factory | 单一创建逻辑、类型少 | `NewX(kind string) (Interface, error)` |
| Factory Method | 由实现决定具体类型 | 返回接口的 `New*` 构造函数 |
| Abstract Factory | 创建一族相关对象 | 接口暴露多个 `New*` |
| Builder | 分步构建、配置复杂 | 链式 `Builder` struct，末步 `Build()` |
| Prototype | 创建成本高、需克隆 | `Clone()` 方法 / 显式深拷贝 |
| Singleton | 全局唯一实例 | `sync.Once` 惰性初始化 |
| New | 零值可用、简单初始化 | 直接 `&T{}` 或 `NewT()` |
| Functional Options | 参数多、需向后扩展 | `type Option func(*T)` |
| Object Pool | 昂贵资源复用 | `sync.Pool` |

### 结构型 Structural

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Adapter | 适配第三方/旧接口 | 包装 struct 实现目标接口 |
| Bridge | 抽象与实现独立演进 | 接口 + 组合分离维度 |
| Composite | 树形结构统一处理 | 统一接口 + 叶子/容器类型 |
| Decorator | 运行时叠加职责 | 包装 interface，转发 + 增强 |
| Facade | 简化复杂子系统入口 | 薄封装 struct 暴露少量方法 |
| Flyweight | 大量共享不可变对象 | map 缓存共享实例 |
| Proxy | 延迟加载/访问控制 | 同名接口包装，转发真实实现 |

### 行为型 Behavioral

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Chain of Responsibility | 多步审批/过滤 | handler 接口 + 可选 next |
| Command | 请求参数化/可撤销 | `Execute()` 接口 + 命令 struct |
| Context | 跨层传递请求元数据 | `context.Context` 值传递 |
| Interpreter | 解析简单 DSL | 递归接口 + AST |
| Iterator | 遍历集合隐藏实现 | 返回 `iter.Seq[T]`（1.23+） |
| Mediator | 多对象解耦通信 | 中心 coordinator 接口 |
| Memento | 快照/回滚状态 | 保存私有状态 struct |
| Observer | 事件订阅/通知 | `Subscribe(fn)` + 回调切片 |
| Registry | 按名查实现 | `map[string]Factory` 注册 |
| State | 状态驱动行为变化 | 状态接口 + 切换实现 |
| Strategy | 算法族可替换 | 策略接口，构造时注入 |
| Template Method | 骨架固定、步骤可变 | 嵌入骨架 + 覆盖钩子 |
| Visitor | 稳定结构上加操作 | `Accept(v Visitor)` + 分派 |

### 同步 Synchronization

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Condition | 等待某条件满足 | `sync.Cond` / channel 通知 |
| Lock/Mutex | 保护共享可变状态 | `sync.Mutex` / `sync.RWMutex` |
| Monitor | 锁 + 条件一体化 | struct + Mutex + 方法 |
| Read-Write Lock | 读多写少 | `sync.RWMutex` |
| Semaphore | 限流并发访问 | `chan struct{}` 或 `golang.org/x/sync/semaphore` |

### 并发 Concurrency

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Barrier | 多 goroutine 会合点 | `sync.WaitGroup` / `sync.Barrier` |
| Batcher | 攒批处理 | 定时 + 数量双触发 flush |
| Bounded Parallelism | 限制并发数量 | `errgroup` + `SetLimit` |
| Broadcast | 一消息多消费者 | close 一个 channel 广播 |
| Coroutines | 轻量并发任务 | goroutine |
| Generator | 惰性产出序列 | 返回 `iter.Seq`（1.23+）|
| Parallelism | 任务并行执行 | `errgroup` / worker pool |
| Producer-Consumer | 解耦生产与消费 | 有缓冲 channel |
| Reactor | 事件循环多路复用 | `select` + 事件 channel |

### 消息 Messaging

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Fan-In | 多源汇入单通道 | 多 goroutine 写同一 channel |
| Fan-Out | 单源分发多消费者 | 分发到多个 channel |
| Futures & Promises | 异步结果占位 | `chan result` / `context` |
| Publish/Subscribe | 主题订阅 | topic → 订阅者 channel 列表 |
| Push & Pull | 主动推送 vs 按需拉取 | 推送 channel / 拉取队列 |

### 稳定性 Stability

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Bulkhead | 隔离故障域 | 独立资源池/worker pool |
| Circuit Breaker | 依赖故障快速失败 | 状态机：closed/open/half-open |
| Deadline | 限制整体耗时 | `context.WithTimeout` |
| Fail-Fast | 尽早暴露错误 | 启动期校验配置/依赖 |
| Handshaking | 建立连接前协商 | 客户端握手协议 |
| Rate Limiting | 限制请求速率 | `golang.org/x/time/rate` |
| Retrier | 瞬时故障重试 | 重试循环 + 退避 + ctx 检查 |
| Steady State | 恒定资源消耗 | 复用连接/池化 |

### 性能剖析 Profiling / 反模式 Anti

| 模式 | 适用场景 | Go 惯用写法 |
|---|---|---|
| Timing | 测量函数耗时 | `defer func(start time.Time){...}(time.Now())` |
| Cascading Failures（反模式）| 避免连锁雪崩 | 隔离 + 熔断 + 超时 |

## Best Practices Summary (最佳实践)

| # | Rule | Details |
|---|---|---|
| 1 | 构造器用 functional options | API 演进时扩展性更好（每选项一个函数，无破坏性变更） |
| 2 | functional options 校验失败返回 error | 构造时捕获坏配置，而非运行时 |
| 3 | 避免 `init()` | 隐式运行、不能返回错误、使测试不可预测。用显式构造器 |
| 4 | 枚举从 1 开始（或 0 = Unknown 哨兵） | Go 零值会静默通过第一个枚举成员 |
| 5 | 错误分支先处理（early return） | 保持 happy path 扁平 |
| 6 | panic 用于 bug 而非预期错误 | 调用方可处理返回的错误；panic 崩溃进程 |
| 7 | 打开后立即 `defer Close()` | 后续代码改动可能意外跳过清理 |
| 8 | 用 `runtime.AddCleanup` 而非 `SetFinalizer` | finalizer 不可预测且可能复活对象 |
| 9 | 每次外部调用都要有超时 | 慢上游无限挂起 goroutine |
| 10 | 限制一切资源（池大小、队列深度、缓冲） | 无界资源增长直到崩溃 |
| 11 | 重试逻辑必须检查 context 取消 | 尝试间检查 `ctx.Err()` |
| 12 | 循环拼接用 `strings.Builder` | 见 `harness convention data-structures` |
| 13 | 变更与 I/O 用 `[]byte`，展示与键用 `string` | 转换有分配开销 |
| 14 | 迭代器（1.23+）用于惰性求值 | 避免全部载入内存 |
| 15 | 大传输用流式 | 载入百万行导致 OOM；流式保持内存恒定 |
| 16 | 静态资源用 `//go:embed` | 编译期嵌入，消除运行时文件 I/O 错误 |
| 17 | 密钥/token 用 `crypto/rand` | `math/rand` 可预测 |
| 18 | 正则包级编译一次 | 编译是 O(n) 且有分配 |
| 19 | 编译期接口检查 `var _ Interface = (*Type)(nil)` | |
| 20 | 少量重写 > 大依赖 | 每个依赖增加攻击面与维护负担 |
| 21 | 为可测试性设计 | 接受接口、注入依赖 |

---

## 构造器模式：Functional Options（优先）

```go
type Server struct {
    addr         string
    readTimeout  time.Duration
    writeTimeout time.Duration
    maxConns     int
}

type Option func(*Server)

func WithReadTimeout(d time.Duration) Option {
    return func(s *Server) { s.readTimeout = d }
}

func NewServer(addr string, opts ...Option) *Server {
    s := &Server{
        addr:         addr,
        readTimeout:  5 * time.Second,
        writeTimeout: 10 * time.Second,
        maxConns:     100,
    }
    for _, opt := range opts {
        opt(s)
    }
    return s
}

// 用法
srv := NewServer(":8080",
    WithReadTimeout(30*time.Second),
    WithMaxConns(500),
)
```

构造器优先用 functional options——随 API 演进扩展性更好、代码更少。仅当配置步骤间需要复杂校验时才用 builder 模式。

---

## 构造与初始化

### 避免 `init()` 与可变全局

```go
// ✗ 错误 — 隐藏全局状态
var db *sql.DB

func init() {
    var err error
    db, err = sql.Open("postgres", os.Getenv("DATABASE_URL"))
    if err != nil {
        log.Fatal(err)
    }
}

// ✓ 正确 — 显式初始化、可注入
func NewUserRepository(db *sql.DB) *UserRepository {
    return &UserRepository{db: db}
}
```

`init()` 隐式运行、难以测试、制造隐藏依赖：多个 `init()` 按声明顺序、跨文件按文件名字母序执行——脆弱；不能返回错误，失败只能 panic 或 `log.Fatal`；在 `main()` 与测试前运行，副作用使测试不可预测。

### 枚举从 1 开始

```go
type Status int

const (
    StatusUnknown Status = iota // 0 = invalid/unset
    StatusActive                // 1
    StatusInactive              // 2
    StatusSuspended             // 3
)
```

### 正则编译一次

```go
var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

func ValidateEmail(email string) bool {
    return emailRegex.MatchString(email)
}
```

### 静态资源用 `//go:embed`

```go
import "embed"

//go:embed templates/*
var templateFS embed.FS

//go:embed version.txt
var version string
```

---

## 错误流模式

错误分支必须先处理（early return），保持 happy path 最小缩进。

### 何时 panic vs 返回 error

- **返回 error**：网络失败、文件未找到、非法输入——调用方可处理的
- **panic**：本不该为 nil 的地方 nil 指针、违反不变量、init 期的 `Must*` 构造器
- **`.Close()`/`Flush()` 错误**：只读清理常用 `defer f.Close()`，但写/flush 资源在持久性重要时必须报告 close/flush 错误

---

## 数据处理

### string vs []byte vs []rune

| 类型 | 默认 | 使用场景 |
|---|---|---|
| `string` | 一切 | 不可变、安全、UTF-8 |
| `[]byte` | I/O | 写 `io.Writer`、拼接、变更 |
| `[]rune` | Unicode 操作 | `len()` 必须表示字符数而非字节数 |

避免重复转换——每次都有分配。保持单一类型直到需要另一个。

---

## 资源管理

```go
f, err := os.Open(path)
if err != nil {
    return err
}
defer f.Close() // 立即，而非 50 行后

rows, err := db.QueryContext(ctx, query)
if err != nil {
    return err
}
defer rows.Close()
```

---

## 弹性与限制

### 每次外部调用加超时

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()

resp, err := httpClient.Do(req.WithContext(ctx))
```

### 重试与 context 检查

重试逻辑必须在尝试间检查 `ctx.Err()`，用 `select` on `ctx.Done()` 做指数/线性退避。长循环必须周期性检查 `ctx.Err()`。

---

## 架构核心原则

无论何种架构：

- **保持 domain 纯净**——domain 层无框架依赖
- **fail fast**——边界校验，信任内部代码
- **让非法状态不可表示**——用类型强制不变量
- **遵循 12-factor app**

---

## 交叉引用

- 见 `harness convention data-structures` 了解数据结构选择与 `container/` 包
- 见 `harness convention error-return` 了解错误包装、哨兵错误、单次处理规则
- 见 `harness convention structs-interfaces` 了解接口设计与组合
- 见 `harness convention concurrency` 了解 goroutine 生命周期与优雅关闭
- 见 `harness convention context` 了解超时与取消模式
- 见 `harness convention architecture` 了解分层架构与依赖规则
- 完整 58 模式参考（意图 / 适用 / 不适用 / Go 惯用代码）：`harness rag "<场景描述>"`，语料位于 `knowledgebase/design-patterns/` 的 9 个分类目录。
