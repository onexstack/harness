---
use: webserver
title: Web Server Conventions
short: 'Applies only to harness create webserver projects or services with a Handler → Biz → Store layout: boundaries, layering, handler, biz, store, model, API, asyncstore, SOP'
group: Web Backend
---

# Web Server Conventions

> **适用前提（Scope）**：只有满足以下任一条件的代码才使用本规范约束：
> 1. 由 `harness create webserver` 生成的代码；
> 2. 服务组件明确采用 **Handler → Biz → Store** 三层结构（HTTP 适配 / 业务编排 / 持久化分离）。
>
> 不采用该结构的代码（简单 CLI、脚本、非分层工具库、单一 main 包等）不适用本规范；请改用 `harness convention architecture`、`coding` 等通用规范。

本规范面向上述 webserver 项目（Gin/GORM、Clean Architecture）。分层通用原则见 `harness convention architecture`，REST 语义见 `harness convention rest-api`，错误模型见 `harness convention error-return`；本规范只写 webserver 项目的落地约束。

## 1. 服务定位与组件边界

| 组件 | 职责 | 存储 | 入口 |
|---|---|---|---|
| **webserver** | 业务对象 REST CRUD：`/v1/<plural>`；HTTP 适配 + 业务编排 + GORM 持久化 | 自有 DB（SQLite/MySQL/PostgreSQL） | `cmd/<binary>`、`internal/<server>` |
| **apiserver** | Kubernetes 风格声明式 API：`/apis/<group>/<version>` | etcd（genericregistry） | `internal/apiserver`、`pkg/apis` |
| **controller-manager** | Reconcile 声明式资源 | 经 apiserver 读写 etcd | `internal/controller` |

一句话边界：**webserver 管业务 CRUD，apiserver 管期望状态，controller-manager 管调谐**。

- 禁止 webserver import `internal/apiserver`、`internal/registry`、`internal/controller` 或 `sigs.k8s.io/controller-runtime`。
- 禁止 webserver 直连 etcd 写声明式数据；跨服务数据用「声明式 API + controller 同步」。
- 禁止 webserver 与 controller-manager 共享同一张业务表。

## 2. 分层与依赖矩阵

```text
cmd/<binary>
  └── internal/<server> (Wire)
        ├── handler ──► biz ──► store ──► model
        │      └──► validation ──► store
        └── pkg/clientset ◄── biz（出站 HTTP）
```

只允许自上而下单向依赖：

| 层 | 允许 import | 禁止 import |
|---|---|---|
| `handler` | gin、core、biz、validation、metrics | store、gorm、clientset、业务分支 |
| `biz` | store、model、conversion、errno、clientset、where、otel、slog；gorm 仅 `ErrRecordNotFound` | `*gorm.DB` 字段、链式 SQL、gin |
| `store` | model、genericstore、where、gorm、storelogger | biz、errno、handler |
| `model` | gorm、rid、`onexstack/pkg/store/registry` | biz、store、handler、validation、`internal/registry` |
| `validation` | store、errno、genericvalidation、API 类型 | handler、biz |
| `conversion` | model、API 类型、core | store、handler、biz |
| `errno` | errorsx | 其他业务包 |
| `pkg/clientset` | resty、options | biz、store |

> 区分两个 registry：`model` 允许 `onexstack/pkg/store/registry`（GORM 迁移表）；禁止本仓库 `internal/registry`（apiserver REST 存储封装）。

## 3. 命名映射

| 概念 | 规则 | `post` 示例 |
|---|---|---|
| 资源（导出） | PascalCase 单数 | `Post` |
| 资源（包/文件/字段） | 小写单数 | `post` |
| 复数（路由/proto） | 小写复数 | `posts` |
| 表名前缀 | `<binary>` 的 `-` → `_` | `demo_apiserver` |
| 物理表 | `<tablePrefix>_<resource>` | `demo_apiserver_post` |
| 路由 | `/v1/<plural>`、`/v1/<plural>/:<resource>ID` | `/v1/posts/:postID` |
| API 类型 | `v1.<Resource>` | `v1.Post` |
| Model | `<Resource>M` | `PostM` |
| Store 接口/实现/构造 | `<Resource>Store` / `<resource>Store` / `new<Resource>Store` | `PostStore` / `postStore` / `newPostStore` |
| Biz 接口/实现/构造 | `<Resource>Biz` / `<resource>Biz` / `New` | `PostBiz` / `postBiz` / `post.New` |
| 访问器 | `IBiz.<Resource>V1()`、`IStore.<Resource>()` | `PostV1()` / `Post()` |
| 校验/转换 | `Validate<RequestType>`、`<Resource>MTo<Resource>V1` | `ValidateCreatePostRequest` |
| 错误 | `Err<Resource><Op>Failed`、`Err<Resource>NotFound` | `ErrPostCreateFailed` |

## 4. 应用装配、配置与生命周期

### 4.1 cmd 与 Wire

- `cmd/<binary>` 只做编排：调用 `options` 与 onexstack `app.NewApp`；禁止在 `main/run` 手工构造 store/biz/handler/clientset。
- Wire 是唯一装配入口；修改 provider 后 `make generate` 并提交 `wire_gen.go`，禁止手改生成物。
- `ServerOptions` 必须实现 `AddFlags`、`Complete() error`、`Validate() error`、`Config() (*<server>.Config, error)`，并保留 `var _ app.FlagSetOptions = (*ServerOptions)(nil)`。
- `Validate()` 用 `utilerrors.NewAggregate(errs)` 聚合全部叶子错误，禁止遇到第一个错误就返回。
- 配置校验只写代码：禁止 `validate:"..."` tag；`Complete()` 不做网络/DB IO。

### 4.2 配置

```yaml
insecure:
  addr: 0.0.0.0:5555
  timeout: 30s
secure:
  disabled: true
otel:
  endpoint: 127.0.0.1:4317
```

- YAML key 必须与 `mapstructure` 嵌套一致；`InsecureServingOptions` 标记 `mapstructure:"insecure"`，就必须写 `insecure.addr`，不能写顶层 `addr`。
- DB DSN/路径来自配置；内存 SQLite 仅用于开发/测试；生产代码禁止硬编码 `/tmp/...`。
- 修改配置时同时更新仓库配置与用户配置（`~/.<project>/<binary>.yaml`）。

### 4.3 生命周期

- OTel 通过 `app.WithPreRunHook` / `app.WithPreShutdownHook` 管理，不进入 `<server>.Config`。
- 启动后等待 `ctx.Done()`，用 10s 超时 `GracefulStop`；服务注册先注销再关闭。

## 5. clientset 三种机制

| 机制 | 用途 | 位置 | 生成方式 |
|---|---|---|---|
| #1 外部 HTTP clientset | webserver 调第三方/内部 HTTP | `pkg/clientset/typed/<client>` | 手写 typed + aggregate，Wire 注入 |
| #2 fz-clientgen REST SDK | 对外提供 webserver Go SDK | `pkg/generated/<server>client` | proto 注解 + `make protoc` |
| #3 k8s code-generator | 声明式 API | `pkg/apis` + `pkg/generated` | `make gen-k8s` |

选择顺序：etcd/CRD 声明式 → #3；webserver 出站 HTTP → #1；对外 REST SDK → #2；否则不建 clientset，内部访问用 `store.IStore`。三种机制不得混用，实例必须 Wire 注入，禁止在 biz 内 `NewForConfig` / `resty.New()`。

## 6. Handler 层

Handler 是 HTTP 适配层：**绑定参数 → 校验 → 调用 biz → 写响应**。它不持有 store，不写业务分支，不构造 clientset。

### 6.1 单 Handler + Registrar

每个资源只在 `handler/<resource>.go` 中定义 `*Handler` 的方法，用 `init(){ Register(...) }` 注册路由：

```go
func init() {
    Register(func(engine *gin.RouterGroup, h *Handler, mws ...gin.HandlerFunc) {
        rg := engine.Group("/posts", mws...)
        rg.POST("", h.CreatePost)
        rg.PUT("/:postID", h.UpdatePost)
        rg.DELETE("/:postID", h.DeletePost)
        rg.DELETE("", h.DeletePosts)
        rg.GET("/:postID", h.GetPost)
        rg.GET("", h.ListPost)
    })
}
```

- 禁止新增 `PostHandler` 接口、`postHandler` 结构体或独立 `gin.Engine`。
- `Register` 收到的 `engine` 已经是 `/v1` group：资源内只写 `/posts`，禁止再建 `/v1`。
- 子路由统一以 `/` 开头（`/:postID`）；`mws...` 由上层统一传入，鉴权中间件只在这里挂载。

### 6.2 绑定 helper

必须使用 onexstack `core` 的 helper，并按数据来源选择；每个 helper 都要传入对应的 `Validate<RequestType>` 方法，禁止传 `nil`：

| 请求数据位置 | helper | 典型方法 |
|---|---|---|
| 仅 JSON body | `core.HandleJSONRequest` | `Create`、`DeleteCollection` |
| 仅 query/form | `core.HandleQueryRequest` | `List` |
| 仅 URI 参数 | `core.HandleUriRequest` | `Get`、`Delete` |
| URI + JSON body | `core.HandleAllRequest` | `Update` |
| 无请求体、固定响应 | `core.WriteResponse` | `Healthz` |

```go
func (h *Handler) CreatePost(c *gin.Context) {
    core.HandleJSONRequest(c, h.biz.PostV1().Create, h.val.ValidateCreatePostRequest)
}
```

反例：`c.ShouldBindJSON(&rq)`（绕过 `ErrBind`/默认值/校验）、`core.HandleJSONRequest(..., nil)`。

### 6.3 薄 Handler

Handler 只允许：开 span、绑定、校验、调用 `h.biz.<Resource>V1()`、写响应。禁止访问 `store`/`gorm`/`clientset`，禁止 if/else 业务规则或错误码映射。

```go
// 禁止：越过 biz 直接访问 store
postM := &model.PostM{}
h.biz.Store().Post().Create(c.Request.Context(), postM)
```

### 6.4 span 与 ctx

每个 handler 必须开 span、`defer span.End()`，并把带 span 的 ctx 写回 `c.Request`：

```go
func (h *Handler) UpdatePost(c *gin.Context) {
    ctx, span := otel.Tracer("handler").Start(c.Request.Context(), "Handler.UpdatePost")
    defer span.End()
    c.Request = c.Request.WithContext(ctx)

    metrics.M.RecordResourceUpdate(ctx, "post")
    core.HandleAllRequest(c, h.biz.PostV1().Update, h.val.ValidateUpdatePostRequest)
}
```

六类操作（Create/Get/Update/Delete/DeleteCollection/List）都要有 span 与 metrics；新增资源前先扩展 `pkg/metrics`。

### 6.5 Gin Engine 与中间件顺序

必须 `gin.New()`，禁止 `gin.Default()`（隐式 Logger/Recovery 会与自定义链冲突）。固定顺序：

```go
engine := gin.New()
engine.Use(
    gin.Recovery(),
    mw.NoCache,
    mw.Cors(mw.DefaultCorsConfig()),
    mw.Secure,
    otelgin.Middleware(serviceName, otelgin.WithFilter(shouldRecordTelemetry)),
    genericmw.Observability(),
    mw.Context(),
)
```

### 6.6 运维端点、鉴权与 WebSocket

- `/healthz`、`/metrics`、pprof、`NoRoute` 统一在 `InstallGenericAPI` 注册；`/metrics` 不进入 trace；pprof 只在受控环境暴露。
- 登录/刷新 token 等无版本端点挂在 engine 上；业务路由在 `/v1` group 上统一挂 `AuthnMiddleware` + `AuthzMiddleware`。
- 中间件失败必须 `c.Abort()` 并返回真实 401/403；用户身份通过 `contextx` 注入，从 ctx 读取。
- WebSocket 走独立路由（如 `GET /ws`），由 `WSHub` 管理连接，消息用 `protojson` 编解码；读写循环处理 ctx 取消，不阻塞 Gin 主链路。

### 6.7 Handler 测试

使用 `httptest` + `gin.SetMode(gin.TestMode)`，每个测试独立构造 engine，避免全局 `registrars` 串扰；覆盖绑定失败（400）、校验失败（400）、未找到（404）、成功（200）。

## 7. Biz 层

Biz 是业务编排层：**入参已是校验过的 DTO，产出 DTO 响应或 errno**。它通过 `store.IStore` 持久化，通过 `clientset.Interface` 访问外部 HTTP 服务。

### 7.1 只依赖 IStore 和 clientset

```go
type postBiz struct {
    store     store.IStore
    clientset clientset.Interface
}
```

- 禁止持有 `*gorm.DB`、写 SQL、链式 GORM 查询。
- 唯一允许的 GORM 引用是 `errors.Is(err, gorm.ErrRecordNotFound)`。
- 需要事务时用 `store.TX`，不要自己拿 DB。

### 7.2 每资源一个 XBiz 契约

- 导出接口 `<Resource>Biz`：Create/Update/Delete/DeleteCollection/Get/List + 空 `<Resource>Expansion`。
- 实现类型未导出 `<resource>Biz`，构造函数包内导出 `New(store, clientset)`。
- 编译期断言 `var _ <Resource>Biz = (*<resource>Biz)(nil)`。

```go
type PostBiz interface {
    Create(ctx context.Context, rq *v1.CreatePostRequest) (*v1.CreatePostResponse, error)
    // ...
    PostExpansion
}

type postBiz struct { store store.IStore; clientset clientset.Interface }

var _ PostBiz = (*postBiz)(nil)

func New(store store.IStore, clientset clientset.Interface) *postBiz {
    return &postBiz{store: store, clientset: clientset}
}
```

### 7.3 IBiz 访问器

`biz.IBiz` 通过 `<Resource>V1()` 暴露资源能力；访问器每次 `return <pkg>.New(b.store, b.clientset)`，不缓存实例。新增资源只改 `IBiz` 和 `*biz` 的访问器，不改 `biz.ProviderSet`。

```go
type IBiz interface {
    Store() store.IStore
    PostV1() postv1.PostBiz
}

func (b *biz) PostV1() postv1.PostBiz { return postv1.New(b.store, b.clientset) }
```

### 7.4 where 条件在 biz 构造

- `where.F` / `where.P` 只在 biz 构造，store 只接收 `*where.Options`。
- `where.F` 的 key 是 **GORM 列名**（snake_case，如 `"post_id"`），不是 Go 字段名、也不是 JSON 名。
- validation 规则的 key 是 **Go 字段名**（如 `"Offset"`），两套命名空间不得混用。
- `*where.Options` 每次新建，不跨调用复用（genericstore 重复应用会重复追加 clause）。

```go
whr := where.F("post_id", rq.PostID)
postM, err := b.store.Post().Get(ctx, whr)
```

- `where.F` 的值为 slice 时依赖 GORM 生成 `IN`；内存 FakeStore 只做等值比较，不能假定同样语义。
- `where.P(page, pageSize)` 是页号/页大小，不是 offset/limit；字段命名与语义必须一致。

### 7.5 事务边界

**必须使用 `store.TX`**：

- 同一请求内两次及以上写操作。
- 先查后写、读取-修改-写回（如 Update）。
- 删除集合同时写关联表/审计。
- 跨 store 的一致性操作。

**不需要事务**：单次 CRUD、只读查询、包含外部 HTTP 调用的长流程（不要把网络调用包在 DB 事务里）。

```go
err := b.store.TX(ctx, func(ctx context.Context) error {
    if err := b.store.Post().Update(ctx, postM); err != nil {
        return err
    }
    return b.store.Audit().Create(ctx, auditM)
})
```

禁止 `s.DB().Begin()`、禁止嵌套 `TX`、禁止在回调里丢弃传入的 ctx。

### 7.6 错误映射、日志与 span

- store 返回原始错误；只有 biz 映射为 `errno.Err<Resource><Op>Failed` / `Err<Resource>NotFound`。
- `Get` 和 `Update` 在 `errors.Is(err, gorm.ErrRecordNotFound)` 时必须返回 NotFound（404），禁止落入 500。
- `Delete`/`DeleteCollection` 保持幂等成功（generic store 会忽略 not-found），不要改成 404。
- 每个 biz 方法用 `otel.Tracer("biz").Start(ctx, "<resource>Biz.<Method>")` 开 span；失败调用 `core.RecordSpanError`。
- 日志用 `slog.InfoContext` / `slog.ErrorContext` + 结构化字段，禁止 `fmt.Printf`；字段名必须与资源一致（不要把 post 写成 job）。

```go
if err := b.store.Post().Create(ctx, postM); err != nil {
    slog.ErrorContext(ctx, "failed to create post", "error", err)
    return nil, errno.ErrPostCreateFailed.Wrap(err)
}
```

- 需要保留 cause 时用 `ErrX.Wrap(err)`；`WithMessage` 返回副本并丢弃 cause，只用于对外覆盖脱敏文案。
- 禁止 `WithMessage(err.Error())`：它会把 SQL/DSN/表名泄漏给客户端，同时丢失错误链。同一错误只映射一次。

### 7.7 Update 与 List

- `Update` 取出 model 后，必须把请求允许更新的字段显式赋值，并说明零值/可选字段策略，再调用 `store.Update`。禁止 `// TODO: Apply updates` 后直接 `Update`。
- List 需要转换/富化时，使用 `errgroup` + `known.MaxErrGroupConcurrency` 限制并发，用 `sync.Map` 暂存，最后按输入顺序重组；纯内存、无 IO 的转换可以串行。

```go
if rq.Title != "" {
    postM.Title = rq.Title
}
```

### 7.8 asyncstore 使用

- asyncstore 是进程内只读缓存/假数据，不是持久化；biz 不得把它当 DB 使用。
- 只能通过 Wire 注入的 `asyncstore.Factory` 访问，禁止 `asyncstore.S` 全局单例。
- 写操作后的缓存失效不适用该实现（它是周期全量替换）；需要一致性的数据走 store。
- 禁止在 biz 内直接 import asyncstore 做旁路查询；需要时由依赖注入提供只读快照。

## 8. Store 层

Store 是持久化适配层：**唯一允许直接使用 GORM 的地方**。每个资源/表一个 store，标准 CRUD 复用 `genericstore`，只有自定义 SQL 才加 Expansion 方法。

### 8.1 固定接口顺序与签名

```go
type <Resource>Store interface {
    Create(ctx context.Context, obj *model.<Resource>M) error
    Update(ctx context.Context, obj *model.<Resource>M) error
    Delete(ctx context.Context, opts *where.Options) error
    Get(ctx context.Context, opts *where.Options) (*model.<Resource>M, error)
    List(ctx context.Context, opts *where.Options) (int64, []*model.<Resource>M, error)
    <Resource>Expansion
}

type <Resource>Expansion interface{}

type <resource>Store struct {
    *genericstore.Store[model.<Resource>M]
}

var _ <Resource>Store = (*<resource>Store)(nil)

func new<Resource>Store(s *store) *<resource>Store {
    return &<resource>Store{
        Store: genericstore.NewStore[model.<Resource>M](s, storelogger.NewLogger()),
    }
}
```

- 顺序固定为 Create → Update → Delete → Get → List → `<Resource>Expansion`；Expansion 必须最后。
- 实现嵌入 `*genericstore.Store[T]`；不要重写 CRUD。
- 构造函数未导出 `new<Resource>Store(s *store)`；只有 `IStore` 的访问器调用它。
- 只有 generic store 无法表达的自定义 SQL/跨表操作，才在 `<Resource>Expansion` 增方法并在实现中覆盖。

### 8.2 IStore 聚合

```go
type IStore interface {
    DB(ctx context.Context, wheres ...where.Where) *gorm.DB
    TX(ctx context.Context, fn func(ctx context.Context) error) error
    Post() PostStore
}
```

- 每个资源暴露 `<Resource>() <Resource>Store`，实现返回 `new<Resource>Store(s)`。
- 新增资源只改 `IStore` 和 `*store` 的方法，不修改 `store.ProviderSet`。
- `IStore.DB` 只供 genericstore/高级场景使用；biz 不得用它做 CRUD/SQL。

### 8.3 where 条件与错误

- store 方法只接收 `*where.Options`，不构造 `where.F/where.P`、不追加业务过滤条件。
- 例外：`<Resource>Expansion` 的复杂查询/联表/聚合确实需要内部条件时，必须在该方法注释中说明理由。
- store 只返回原始错误（包括 `gorm.ErrRecordNotFound`），不构造 errno、不做 HTTP 映射。
- 错误映射归 biz；`grep -R "errno\." internal/<server>/store` 必须为空。

```go
func (s *postStore) Get(ctx context.Context, opts *where.Options) (*model.PostM, error) {
    return s.Store.Get(ctx, opts) // 原样传递，不追加条件
}
```

### 8.4 事务与迁移

- 唯一事务入口是 `s.TX(ctx, func(ctx context.Context) error {...})`；回调内继续使用传入的 ctx。
- 禁止手写 `db.Begin/Commit/Rollback`。
- 禁止嵌套 `TX`：内层会从 `s.db` 开新事务并覆盖 ctx 中的 txKey，破坏外层原子性。
- 每个 model 在 `init()` 中 `registry.Register`；迁移只由 `Config.NewDB()` 里的 `registry.Migrate` 触发；禁止手工 `AutoMigrate`。

### 8.5 asyncstore 边界与 FakeStore 例外

asyncstore 是脚手架提供的**进程内只读缓存/假数据**，不是 store 层的一部分：

- 定位：`Factory` 只暴露具体只读快照（如 `Fake()`）；数据源是进程内生成/预取，不访问 GORM。
- 生命周期：单例；首次同步同步执行，之后按固定周期异步**全量替换**；无 TTL、无单条失效、无写后失效。
- 装配：只能通过 Wire 注入的 `Factory` 使用；禁止包级 `asyncstore.S`；`ProviderSet` 若保留必须被 Wire 引用，否则删除，保持装配入口唯一。
- 错误：首刷失败必须返回给调用方（构造函数返回 `(Factory, error)`），不能只记日志后继续。
- 内存实现的 `FakeStore` 不嵌入 genericstore、不使用 GORM，是开发/演示例外；方法顺序/签名必须与资源 Store 一致，自定义错误语义与能力边界要写明。

## 9. Model 层

Model 是 GORM 持久化模型与 hook 的归属层，位于依赖链最底层。

- `model` 只能 import `gorm.io/gorm`、`onexstack/pkg/rid`、`onexstack/pkg/store/registry`、标准库；禁止 import `biz`、`store`、`handler`、`validation`、`internal/registry`、`internal/apiserver`。
- 物理表名为 `<tablePrefix>_<resource>`，用常量 `TableName<Resource>` 承载，并实现 `func (*<Resource>M) TableName() string`。
- `created_at` / `updated_at` 使用 snake_case 列名与 `not null default current_timestamp`；GORM tag 的列名必须与查询条件一致。
- 主键 `id` 使用自增；业务 ID `<resource>_id` 在 `AfterCreate(tx *gorm.DB)` 中用 `rid.NewResourceID("<resource>").New(uint64(m.ID))` 生成，再用 `tx.Model(m).UpdateColumn("<resource>_id", m.<Resource>ID)` 回写。禁止在 handler/biz 手工生成业务 ID。
- 每个 model 在 `init()` 中 `registry.Register(&<Resource>M{})`；迁移只由 `Config.NewDB()` 里的 `registry.Migrate` 触发。
- GORM hook 只维护当前行的字段；禁止在 hook 中调用外部服务、发布事件、做缓存失效或 import biz/store。

```go
const TableNamePost = "demo_apiserver_post"

type PostM struct {
    ID     int64  `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
    PostID string `gorm:"column:post_id;not null;comment:Unique resource ID" json:"post_id"`
}

func (*PostM) TableName() string { return TableNamePost }

func (m *PostM) AfterCreate(tx *gorm.DB) error {
    m.PostID = rid.NewResourceID("post").New(uint64(m.ID))
    return tx.Model(m).UpdateColumn("post_id", m.PostID).Error
}

func init() { registry.Register(&PostM{}) }
```

## 10. API 层

API 层覆盖 DTO（proto）、参数校验、model↔DTO 转换、errno 与 HTTP 语义。

### 10.1 DTO 只来自 proto

- 所有请求/响应 DTO 定义在 `pkg/api/<server>/v1/<resource>.proto`，package 为 `<server>.v1`，go_package 为 `<module>/pkg/api/<server>/v1;v1`。
- 消息命名：`<Resource>`、`Create<Resource>Request/Response`、`Update<Resource>Request/Response`、`Delete<Resource>Request/Response`、`Delete<Resource>sRequest/Response`、`Get<Resource>Request/Response`、`List<Resource>Request/Response`。
- 禁止在 `internal/` 手写同义 DTO；proto 是 API 的单一事实源。
- URI 参数用 `// @gotags: uri:"<resource>ID"`；query 参数用 `// @gotags: form:"offset"` / `form:"limit"`；JSON body 字段不加 gotags。
- 禁止手改 `.pb.go`、`.pb.defaults.go`；时间字段用 `google.protobuf.Timestamp`。

```proto
message GetPostRequest {
  string postID = 1; // @gotags: uri:"postID"
}
```

### 10.2 代码生成顺序

固定顺序：`make deps` → `make protoc.<server>` → `make generate`；涉及 `pkg/apis` 时再执行 `make gen-k8s`。生成产物必须入库且可重复生成。

```bash
make protoc.<server> && make generate
git diff --exit-code -- 'pkg/api/**/*.pb.go' 'pkg/generated/**' 'internal/**/wire_gen.go'
```

### 10.3 参数校验

- 每个请求类型一个方法：`func (v *Validator) Validate<RequestType>(ctx context.Context, rq *v1.<RequestType>) error`。
- 字段规则集中在 `Validate<Resource>Rules() genericvalidation.Rules`，key 必须是 **Go 字段名**（如 `"PostID"`、`"Offset"`），不是 JSON/proto 名。
- 规则不得为空：至少覆盖必填字段、枚举/取值范围、字符串长度、分页范围（`Offset >= 0`、`Limit > 0` 且不超过上限）。
- List 请求使用 `ValidateSelectedFields(rq, rules, "Offset", "Limit")`，只校验分页字段。
- 校验失败返回 `errno.ErrInvalidArgument.WithMessage(...)`（400）；禁止裸 `fmt.Errorf`/`errors.New`。
- 禁止依赖 Gin 的 `binding:"required"` 或 `validate:"..."` tag：onexstack binding 已把 Gin validator 置空。

```go
func (v *Validator) ValidatePostRules() genericvalidation.Rules {
    return genericvalidation.Rules{
        "Limit": func(value any) error {
            if value.(int64) < 0 || value.(int64) > 100 {
                return errno.ErrInvalidArgument.WithMessage("limit must be between 0 and 100")
            }
            return nil
        },
    }
}
```

### 10.4 Conversion

- model ↔ DTO 转换集中在 `internal/<server>/pkg/conversion/<resource>.go`。
- 命名固定：`<Resource>MTo<Resource>V1`（model → API）、`<Resource>V1To<Resource>M`（API → model）。
- 必须使用 `core.CopyWithConverters`（内置 `time.Time` ↔ `timestamppb.Timestamp` 转换），返回新分配的指针。
- 禁止返回共享指针；禁止 `_ =` 静默丢弃复制错误。
- nil 输入返回 nil；列表转换保持输入顺序；请求 DTO → model 可用 `core.Copy`，涉及时间字段仍用 `CopyWithConverters`。

```go
func PostMToPostV1(postM *model.PostM) (*v1.Post, error) {
    if postM == nil {
        return nil, nil
    }
    var post v1.Post
    if err := core.CopyWithConverters(&post, postM); err != nil {
        return nil, fmt.Errorf("convert PostM to Post: %w", err)
    }
    return &post, nil
}
```

若沿用单返回值签名，必须在函数内用 `slog.Error` 记录错误，禁止 `_ =`。

### 10.5 errno 与 HTTP 语义

每个资源在 `internal/pkg/errno/<resource>.go` 定义：

```go
var ErrPostNotFound = errorsx.New(
    http.StatusNotFound,
    "NotFound.PostNotFound",
    "The requested post was not found.",
)
var ErrPostCreateFailed = errorsx.New(
    http.StatusInternalServerError,
    "InternalError.PostCreateFailed",
    "failed to create the post.",
)
```

- Reason 命名：`NotFound.<Resource>NotFound`、`InternalError.<Resource><Op>Failed`、`InvalidArgument.<Detail>`；禁止在 handler/biz 里临时 `errorsx.New`。
- 成功 200/201（全资源统一）；参数错误 400；未认证 401；无权限 403；不存在 404；唯一冲突 409；内部错误 500；未实现 501；超时 504。禁止「恒 200 + 业务错误码」。
- 错误 body 为扁平 `{"code": "...", "message": "..."}`，禁止错误数组或嵌套 `data.error`。
- 对外 `message` 禁止包含 SQL、DSN、表名、内部路径、堆栈、密钥、用户 ID/IP；详细原因只写日志。
- 需要调用方继续 `errors.Is/As` 判断时用 `errorsx.Wrap(err)`；`WithMessage` 返回副本且丢弃 cause，只用于对外覆盖脱敏文案。
- 同一错误只映射一次，禁止层层包码。

| 场景 | HTTP | errno |
|---|---|---|
| `gorm.ErrRecordNotFound`（Get/Update） | 404 | `Err<Resource>NotFound` |
| 请求字段非法、分页越界 | 400 | `ErrInvalidArgument` |
| 唯一键冲突 | 409 | 新增 `Err<Resource>AlreadyExists` |
| Expansion 未实现 | 501 | `ErrNotImplemented` |
| 未认证/无权限 | 401/403 | `ErrUnauthenticated` / `ErrPermissionDenied` |
| context 取消/超时 | 500/504 | `ErrOperationFailed` / `Err<Resource>Timeout` |
| 其他内部错误 | 500 | `Err<Resource><Op>Failed`（脱敏 message） |

## 11. 新增资源 SOP

只有**同时新增 model + store + biz + handler + proto + errno + validation + conversion**，才认定为「新资源」，走完整 SOP；否则先考虑扩展：

- 现有表加字段/过滤/只读视图 → 改 model/proto/conversion/validation/biz，不新增 store 接口。
- 复杂查询/联表/批量 → 在现有 `XStore` 增加 `XExpansion` 方法。
- 分页/排序/过滤参数变化 → 扩展 `List<Resource>Request`，不新增 endpoint。
- 调外部 HTTP → 新增机制 #1 typed client。
- 声明式 k8s 资源 → 走 apiserver/controller-manager。

| 步骤 | 产出物 | 门禁 |
|---|---|---|
| 1. 判定新增 vs 扩展 | 决策记录 | 能说清为什么必须新增 |
| 2. 写 proto DTO + `@gotags` | `pkg/api/<server>/v1/<resource>.proto` | 命名、go_package、uri/form 注解齐全 |
| 3. 生成代码 | `.pb.go`、defaults、SDK | `make protoc.<server>` 成功，无手改 |
| 4. model + hook | `model/<resource>.go`、`model/hook_<resource>.go` | `TableName()`、`registry.Register`、`AfterCreate` |
| 5. store + IStore 访问器 | `store/<resource>.go`、`store/store.go` | 固定方法顺序；嵌入 genericstore；构造未导出 |
| 6. errno | `internal/pkg/errno/<resource>.go` | NotFound + 各 OpFailed |
| 7. conversion | `pkg/conversion/<resource>.go` | 命名固定、返回新指针、不忽略错误 |
| 8. validation | `pkg/validation/<resource>.go` | 每请求一个 Validate；规则非空；400 |
| 9. biz + IBiz 访问器 | `biz/v1/<resource>/`、`biz/biz.go` | 接口 + 未导出实现 + New + 编译断言 |
| 10. handler | `handler/<resource>.go` | 六方法 + `init(){Register}`；span/ctx |
| 11. 装配检查 | `wire.go` / `wire_gen.go` | 通常无需改 Wire；新增客户端才改 |
| 12. 验证 | 构建、冒烟、负例 | 见下节 |

## 12. 验证、自检与反模式

```bash
make protoc.<server>
make generate
go build ./cmd/<binary>/...
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/v1/v1/<plural>   # 必须 404
```

- `/healthz` 200；Create 返回 `<resource>ID`；Get/Update 字段一致；Delete 后 Get 404。
- not-exist 的 Get/Update 返回 404 而不是 500。
- 错误 body 为扁平 `{code,message}`，不含 SQL/DSN/表名/路径/堆栈。
- `make build`、`make test`、`make lint` 通过；生成物无 diff。

分层自检：

```bash
grep -R "where\.\(F\|P\|NewWhere\)" internal/<server>/store   # 应为空（Expansion 例外需注释）
grep -R "errno\." internal/<server>/store                     # 必须为空
grep -R "\.Begin()\|\.Commit()\|\.Rollback()" internal/<server> # 必须为空
grep -R "AutoMigrate" internal/<server>                        # 必须为空
grep -R "_ = core.Copy" internal/<server>/pkg/conversion       # 必须为空
grep -R "WithMessage(err.Error())" internal/<server>/biz       # 应为空
```

禁止模式：cmd 手工装配；跨层 import；共享表；硬编码 DB 路径；手改 `wire_gen.go`/`.pb.go`；恒 200 包裹错误；`WithMessage(err.Error())` 对外泄漏；store 中构造业务 where；Store 接口方法乱序；`gin.Default()`；`ShouldBind`；`AutoMigrate`。

## 13. 相关规范

- 分层原则：`harness convention architecture`
- REST 语义：`harness convention rest-api`
- 错误模型：`harness convention error-return`、`errorsx`
- 可观测性：`harness convention observability`
- 依赖注入：`harness convention dependency-injection`
- GORM/事务：`harness convention database`
- 薄 Handler/`@gotags`：`harness convention code-quality`
