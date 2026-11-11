# Harness Chat Mode — 详细设计方案

## 1. 背景与目标

Harness 需要在现有 CLI 工具基础上新增一个完整的聊天模式 (`harness chat`)，作为飞书（Lark）、OpenIM 等 IM 系统的命令行客户端。核心目标：

- 实时、一致地同步后端 IM 系统的消息（群聊 + 私聊）
- 在聊天模式中支持独立命令命名空间（`/askai`、`/oncall` 等），与非聊天命令隔离
- 支持多 IM 后端（飞书、OpenIM，可扩展）
- 支持自定义命令（`.harness/commands/` 目录），可注册为 MCP Tool
- 后端服务 `oai-apiserver` 统一处理 IM 事件和业务逻辑

---

## 2. 整体架构

```
┌─────────────────────────────────────────────────────────────┐
│                     harness (客户端)                          │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  harness chat [--backend lark|openim] [--group <id>]  │   │
│  │                                                      │   │
│  │  ┌─────────────┐  ┌────────────────┐  ┌──────────┐  │   │
│  │  │  会话列表面板  │  │   消息流面板    │  │  输入框   │  │   │
│  │  │ (Channels)   │  │  (Message Stream)│  │ /command │  │   │
│  │  └─────────────┘  └────────────────┘  └──────────┘  │   │
│  └──────────────────────────────────────────────────────┘   │
└──────────────────┬──────────────────────────────────────────┘
                   │ WebSocket  (harness wire protocol)
                   │
┌──────────────────▼──────────────────────────────────────────┐
│                    oai-apiserver (后端)                       │
│  ┌──────────────┐  ┌────────────┐  ┌────────────────────┐   │
│  │  WS Hub      │  │  Command   │  │  Auth (JWT+Lark)   │   │
│  │  (客户端管理) │  │  Executor  │  │                    │   │
│  └──────────────┘  └────────────┘  └────────────────────┘   │
│  ┌──────────────────────────────────────────────────────┐   │
│  │              IMAdapter (多 IM 后端适配层)              │   │
│  │  ┌─────────────────┐    ┌─────────────────────────┐  │   │
│  │  │  LarkBackend    │    │   OpenIMBackend          │  │   │
│  │  │ WS/Webhook 模式  │    │   WS port 10001          │  │   │
│  │  └─────────────────┘    └─────────────────────────┘  │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

---

## 3. 通信协议选型

### 选型对比

| 协议 | 双向 | 实时推送 | CLI 友好 | 实现复杂度 | 结论 |
|---|---|---|---|---|---|
| REST API | ✗ | ✗（轮询） | ✓ | 低 | 不适合实时聊天 |
| WebSocket | ✓ | ✓ | ✓ | 中 | **推荐** |
| gRPC Stream (HTTP/2) | ✓ | ✓ | 中（需 proto） | 高 | 过重 |
| HTTP/2 + SSE | 半双工 | ✓（仅服务端→客户端） | ✓ | 中 | 需额外 REST 发消息 |

### 决策：WebSocket + REST

**harness 客户端 ↔ oai-apiserver：**
- **WebSocket** 作为主通道：实时接收服务端推送消息，发送聊天消息和命令
- **REST API** 作为管理通道：登录/认证、查询会话列表、加载历史消息等非实时操作

**理由：**
1. WebSocket 是 CLI 环境下最轻量的双向实时协议，无需 proto 文件
2. 与 opsassist 项目中已有的 Lark WS 模式一致，代码可复用
3. JSON over WS 对调试和扩展最友好
4. 与 OpenIM 服务器的通信方式一致（OpenIM 本身也使用 WS port 10001）

---

## 4. Wire Protocol 设计

### 4.1 消息帧格式

```go
// 客户端→服务端
type ClientFrame struct {
    Type      FrameType `json:"type"`       // "send", "command", "ack", "ping", "subscribe"
    RequestID string    `json:"request_id"` // 客户端生成，用于响应关联
    ConvID    string    `json:"conv_id,omitempty"`
    Payload   any       `json:"payload"`
}

// 服务端→客户端
type ServerFrame struct {
    Type      FrameType `json:"type"`        // "message", "event", "ack", "pong", "error"
    RequestID string    `json:"request_id,omitempty"` // 对应 ClientFrame.RequestID
    Payload   any       `json:"payload"`
}
```

### 4.2 Frame Types

| 类型 | 方向 | 说明 |
|---|---|---|
| `ping` | C→S | 心跳 |
| `pong` | S→C | 心跳响应 |
| `subscribe` | C→S | 订阅某个会话的消息 |
| `send` | C→S | 发送聊天消息 |
| `command` | C→S | 执行聊天命令 (`/askai`, `/duty` 等) |
| `ack` | C→S / S→C | 确认收到消息（读状态同步） |
| `message` | S→C | 新消息推送（来自 IM 后端） |
| `event` | S→C | 系统事件（用户加入/离开、ticket 更新等） |
| `error` | S→C | 错误响应 |
| `command_output` | S→C | 命令流式输出（chunk）|
| `command_done` | S→C | 命令执行完成 |

---

## 5. 后端：oai-apiserver

### 5.1 目录结构

```
cmd/oai-apiserver/
├── main.go
└── app/
    ├── server.go          # Cobra 根命令，Wire 初始化
    └── options/
        └── options.go     # ServerOptions (HTTP, JWT, Lark, OpenIM 配置)

internal/apiserver/
├── wire.go                # Wire providers
├── wire_gen.go            # 生成的 DI 代码
├── httpserver.go          # Gin 引擎，路由安装，WS Hub 注册
├── server.go              # Server 结构体（HTTP + WS Hub + IMAdapter）
│
├── handler/               # HTTP/WS handler 层（路由注册）
│   ├── handler.go         # 自动注册模式 (init() pattern)
│   ├── auth.go            # POST /v1/auth/login, /v1/auth/refresh
│   ├── chat.go            # GET /v1/ws (WS 升级), GET /v1/conversations
│   └── command.go         # POST /v1/commands/exec（通用命令执行）
│                          # POST /v1/cli/<cmdname>（按命令名直接调用）
│                          # GET  /v1/commands（列出全部可用命令）
│
├── biz/v1/
│   ├── chat/
│   │   ├── chat.go        # ChatBiz 接口：ProcessMessage, SendMessage
│   │   ├── command.go     # 命令路由器：将 /cmd 分发到 Cobra 树
│   │   └── history.go     # 历史消息加载
│   └── auth/
│       └── auth.go        # AuthBiz：JWT 签发、Lark 用户认证
│
├── command/               # 聊天命令系统（按域拆分，直接注册，无额外接口层）
│   ├── cmd.go             # NewChatCommandTree / HideCommands / ValidateCommands
│   ├── core/              # 基础命令域
│   │   ├── help.go        # /help
│   │   └── version.go     # /version
│   ├── duty/              # 值班命令域
│   │   ├── oncall.go      # /oncall
│   │   ├── duty.go        # /duty
│   │   ├── close.go       # /close
│   │   ├── invite.go      # /invite
│   │   ├── hand.go        # /hand
│   │   └── open.go        # /open
│   └── ai/                # AI 命令域
│       ├── askai.go       # /askai（流式输出）
│       └── clear.go       # /clear
│
├── im/                    # IM 后端适配层
│   ├── interface.go       # IMBackend, Message, Conversation, Event 接口
│   ├── lark/
│   │   ├── backend.go     # LarkBackend 实现
│   │   ├── event.go       # 事件处理（WS/Webhook 模式）
│   │   ├── sender.go      # 消息发送
│   │   └── receiver.go    # 消息接收，转换为通用 Event
│   └── openim/
│       ├── backend.go     # OpenIMBackend 实现
│       ├── ws_client.go   # OpenIM WS 协议客户端
│       └── rest_client.go # OpenIM REST API 客户端
│
├── pkg/
│   ├── runtime/
│   │   ├── static.go       # StaticRuntime（DB, IMAdapter, AI Runner）
│   │   ├── dynamicruntime.go # DynamicRuntime + RequestSource + Receiver + context helpers
│   │   └── responder.go    # Responder 接口 + CommandResult + 四种实现
│   ├── wshub/
│   │   ├── hub.go          # WS Hub：管理所有 harness 客户端连接
│   │   ├── client.go       # 单个 WS 连接（readPump/writePump）
│   │   └── message.go      # ServerFrame/ClientFrame 定义
│   ├── cmdregistry/
│   │   ├── registry.go     # CommandFactory + Register/Execute/Names
│   │   └── custom.go       # RegisterCustomCommands（扫描 .harness/commands/）
│   └── middleware/
│       └── auth.go         # JWT Bearer Token 验证 Gin 中间件
│
├── store/                 # GORM 数据层
│   ├── store.go
│   ├── user.go
│   ├── session.go         # 聊天会话状态持久化
│   └── message.go         # 本地消息缓存（可选）
│
└── model/
    ├── user.go
    └── session.go
```

### 5.2 IM 后端接口

```go
// internal/apiserver/im/interface.go

// Backend 是 IM 系统的通用抽象。
type Backend interface {
    // Name 返回后端标识符（"lark", "openim"）
    Name() string

    // Connect 建立与 IM 系统的持久连接
    Connect(ctx context.Context) error
    Disconnect() error

    // SendMessage 发送消息到指定会话
    SendMessage(ctx context.Context, req *SendMessageReq) (*Message, error)

    // GetHistory 获取历史消息（倒序，最新在前）
    GetHistory(ctx context.Context, convID string, limit int) ([]*Message, error)

    // ListConversations 获取当前用户的会话列表
    ListConversations(ctx context.Context, userID string) ([]*Conversation, error)

    // Events 返回事件流 channel（新消息、成员变更等）
    Events() <-chan *Event
}

// Conversation 通用会话
type Conversation struct {
    ID       string
    Type     ConvType // ConvTypeGroup | ConvTypeP2P
    Name     string
    AvatarURL string
    Members  []string
    LastMessage *Message
    UnreadCount int
    Backend  string   // 来源后端标识
    RawID    string   // 原始 IM 系统的 ID（Lark chat_id, OpenIM convID）
}

// Message 通用消息
type Message struct {
    ID         string
    ConvID     string
    SenderID   string
    SenderName string
    Content    MessageContent
    CreateTime time.Time
    IsBot      bool
    Backend    string
    RawID      string
}

// Event 通用事件
type Event struct {
    Type    EventType
    ConvID  string
    Message *Message          // EventTypeMessage
    Member  *MemberChangeInfo // EventTypeMemberJoin/Leave
}
```

### 5.3 认证设计

**认证流程：**

```
harness chat --backend lark
    → POST /v1/auth/login { "provider": "lark", "lark_token": "<lark_user_access_token>" }
    → oai-apiserver 验证 lark_token（调用 Lark API 获取 user info）
    → 返回 JWT（含 user_id、open_id、provider）
    → harness 保存 JWT 到 ~/.harness/token
    → 后续 WS 连接带上 JWT：ws://host:port/v1/ws?token=<jwt>
```

**支持的认证 Provider：**

| Provider | 认证主体 | 说明 |
|---|---|---|
| `lark` | Lark OpenID / UserID | 飞书用户（外部用户）|
| `local` | username + password | 内部用户 |
| `apikey` | API Key | CI/自动化场景 |

**实现：** `github.com/onexstack/onexstack/pkg/authn/jwt` + 插件化 Provider。

---

## 6. 客户端：harness chat

### 6.1 TUI 布局（Bubble Tea v2 + Lipgloss v2）

```
┌─────────────────────────────────────────────────────────────────┐
│  Harness Chat  [lark] ●connected     [press ? for help]   q:quit │
├──────────────┬──────────────────────────────────────────────────┤
│  会话列表    │  # SRE运维群                              2026-08-04 │
│              │                                                   │
│ > # SRE运维群 │  [08:12] alice: 线上有个告警                        │
│   @ Colin    │  [08:13] /askai 帮我分析下这个告警                    │
│   # 技术讨论  │  [08:13] Helper AI:                                │
│   @ Bob      │    > 正在查询监控数据...                              │
│              │    根据监控数据分析，该告警原因是...                   │
│              │                                                   │
│              │                                                   │
│              │                                                   │
│              │                                                   │
├──────────────┴──────────────────────────────────────────────────┤
│ > /                                                    [INSERT]  │
└─────────────────────────────────────────────────────────────────┘
```

**面板说明：**
- **左侧**：`ConversationList` 组件，显示所有会话（群聊用 `#`，私聊用 `@`）
- **右侧**：`MessageView` 组件，显示当前会话消息流（支持 Markdown 渲染）
- **底部**：`InputBox` 组件，支持 `/` 前缀触发命令补全

**参考实现：** `slack-term` 的多面板布局 + devzat 的命令体系 + Bubble Tea v2

### 6.2 目录结构

```
internal/harness/
├── cmd/
│   └── ai/
│       └── chat/
│           ├── chat.go        # NewCmdChat：parse flags，调用 StartChatMode
│           └── options.go     # ChatOptions（--backend, --mode, --group, --server）
│
└── chat/
    ├── client.go              # ChatClient：WS 连接管理，消息发送/接收
    ├── auth.go                # Token 管理（加载、刷新、保存 ~/.harness/token）
    ├── tui/
    │   ├── model.go           # Bubble Tea 顶层 Model
    │   ├── conversation_list.go # 左侧会话列表组件
    │   ├── message_view.go    # 右侧消息视图组件
    │   ├── input_box.go       # 底部输入框（/补全、历史）
    │   ├── styles.go          # Lipgloss 样式定义
    │   └── keys.go            # 键盘绑定（vim风格：j/k 导航，i 进入输入）
    ├── commands/
    │   ├── registry.go        # 聊天命令注册表：扫描 cobra 注解 + .harness/commands/
    │   ├── builtin.go         # 内置聊天命令列表（/help, /quit 等）
    │   ├── custom.go          # 自定义命令加载（.harness/commands/ 可执行文件）
    │   └── completer.go       # /补全逻辑（命令名 + flag 补全）
    └── renderer/
        └── markdown.go        # 消息 Markdown 渲染（glamour）
```

### 6.3 键盘交互

| 按键 | 动作 |
|---|---|
| `j` / `↓` | 切换到下一个会话（会话列表焦点时） |
| `k` / `↑` | 切换到上一个会话 |
| `Enter` | 进入选中会话 |
| `i` / `a` | 进入输入模式 |
| `Esc` | 退出输入模式，返回导航模式 |
| `Tab` | 命令补全（`/` 前缀时） |
| `↑` / `↓`（输入模式）| 翻阅历史消息 / 命令历史 |
| `PgUp` / `PgDn` | 滚动消息 |
| `q` | 退出 |
| `?` | 显示帮助 |

---

## 7. 命令系统

### 7.1 服务端命令目录（按域分组，直接注册）

命令按业务域拆分子目录，不引入额外接口层。
每个域目录内独立演进，域间不产生依赖；`cmd.go` 负责把所有域的命令组装成一棵树。

```
internal/apiserver/command/
├── cmd.go               # NewChatCommandTree：组装完整命令树
│                        # HideCommands：按请求来源隐藏不适用命令
│                        # ValidateCommands：执行前权限/上下文校验
│
├── core/                # 基础命令域（始终可用）
│   ├── help.go          # /help（按域分组展示）
│   └── version.go       # /version
│
├── duty/                # 值班域（依赖 ticket/duty 系统）
│   ├── oncall.go        # /oncall
│   ├── duty.go          # /duty
│   ├── close.go         # /close
│   ├── invite.go        # /invite
│   ├── hand.go          # /hand
│   └── open.go          # /open
│
└── ai/                  # AI 域（依赖 LLM runner）
    ├── askai.go         # /askai（流式输出）
    └── clear.go         # /clear
```

`NewChatCommandTree` 直接引用各域的构造函数，无需抽象层：

```go
// internal/apiserver/command/cmd.go
func NewChatCommandTree(
    ctx context.Context,
    sr *runtime.StaticRuntime,
    out runtime.Responder,
) *cobra.Command {
    root := &cobra.Command{Use: "/", SilenceUsage: true, SilenceErrors: true}
    root.PersistentPreRunE  = validateCommands // 权限/上下文校验
    root.PersistentPostRunE = recordMetrics    // 指标上报

    // 基础命令（始终挂载）
    root.AddCommand(core.NewHelpCmd(out), core.NewVersionCmd())

    // 值班命令
    root.AddCommand(
        duty.NewOncallCmd(ctx, sr, out),
        duty.NewDutyCmd(ctx, sr, out),
        duty.NewCloseCmd(ctx, sr, out),
        duty.NewInviteCmd(ctx, sr, out),
        duty.NewHandCmd(ctx, sr, out),
        duty.NewOpenCmd(ctx, sr, out),
    )

    // AI 命令
    root.AddCommand(
        ai.NewAskAICmd(ctx, sr, out),
        ai.NewClearCmd(ctx, sr, out),
    )

    // 自定义命令（从 cmdregistry 动态注入）
    for _, name := range cmdregistry.Names() {
        root.AddCommand(cmdregistry.BuildCobraCmd(name, out))
    }

    HideCommands(root, runtime.From(ctx))
    return root
}
```

### 7.2 Cobra Annotation 常量

```go
// pkg/cobrax/chat_annotations.go

const (
    // AnnotationChatEnabled 该命令可在聊天模式中使用
    AnnotationChatEnabled = "x-chat-enabled"

    // AnnotationChatOnly 仅聊天模式可用（CLI --help 隐藏）
    AnnotationChatOnly = "x-chat-only"

    // AnnotationChatGroup /help 中的分组名称
    AnnotationChatGroup = "x-chat-group"

    // AnnotationMCPTool 标记为 MCP Tool（cobrax 已有，复用）
    // 值为 "true" | "false"
)
```

### 7.3 客户端目录

```
internal/harness/
├── cmd/ai/chat/
│   ├── chat.go          # NewCmdChat：flag 解析 → StartChatMode
│   └── options.go       # ChatOptions（--server, --backend, --group）
│
└── chat/
    ├── client.go        # ChatClient：WS 连接管理、消息收发
    ├── auth.go          # Token 加载/保存（~/.harness/token）
    ├── command/
    │   ├── registry.go  # 客户端本地命令注册表（供 TUI 补全使用）
    │   ├── discover.go  # 扫描 .harness/commands/，注册自定义命令
    │   └── completer.go # /补全逻辑
    ├── tui/
    │   ├── model.go
    │   ├── conversation_list.go
    │   ├── message_view.go
    │   ├── input_box.go
    │   ├── styles.go
    │   └── keys.go
    └── renderer/
        └── markdown.go
```

---

## 8. 多源调用接口

这是本设计最核心的部分。同一条命令（如 `/askai`）需要同时支持三种触发方式，
且每种方式的输入格式、输出格式、权限上下文都不同，需要用接口统一屏蔽差异。

设计直接参考 opsassist 的 `Responder` / `DynamicRuntime` / `cmdregistry` 模式。

### 8.1 请求来源（RequestSource）

```go
// internal/apiserver/pkg/runtime/dynamicruntime.go

type RequestSource string

const (
    RequestSourceLark RequestSource = "lark"  // 飞书群聊/私聊消息触发
    RequestSourceAPI  RequestSource = "api"   // REST OpenAPI 直接调用
    RequestSourceMCP  RequestSource = "mcp"   // MCP Tool 调用
    RequestSourceTUI  RequestSource = "tui"   // harness chat TUI（WebSocket）
)
```

### 8.2 Responder 接口（屏蔽输出差异）

```go
// internal/apiserver/pkg/runtime/responder.go

// Responder 统一命令输出接口，屏蔽 Lark / REST / MCP / TUI 四种客户端差异。
// 命令实现只调用 Responder 方法，无需感知运行在哪种客户端中。
type Responder interface {
    // io.Writer 供 cobra.Command.SetOut 使用，捕获 fmt.Fprintf 输出
    io.Writer

    // SendText 发送纯文本（TUI 追加消息行，Lark 发文本，REST 写入 output 字段）
    SendText(ctx context.Context, content string) error

    // SendCard 发送飞书卡片模板（TUI/REST/MCP 降级为 Markdown）
    SendCard(ctx context.Context, templateID string, vars map[string]interface{}) error

    // SendMarkdownCard 发送 Markdown 格式内容（Lark 渲染卡片，TUI 渲染终端格式）
    SendMarkdownCard(ctx context.Context, title, content, color string) error

    // SendInteractiveCard 发送完整交互卡片 JSON（非 Lark 上下文忽略或降级）
    SendInteractiveCard(ctx context.Context, cardContent interface{}) error

    // SendResult 发送命令结果，实现按优先级选择最优渲染：
    //   Lark:  LarkTemplateID → Markdown → PlainText
    //   REST:  Raw JSON → Markdown → PlainText
    //   MCP:   PlainText → Markdown（作为文本返回）
    //   TUI:   以流式帧推送 PlainText/Markdown
    SendResult(ctx context.Context, res *CommandResult) error

    // Result 返回结构化结果供 REST handler 序列化（非 REST 上下文返回 nil）
    Result() *CommandResult
}

// CommandResult 命令执行结果的多表示形式
type CommandResult struct {
    Raw            interface{}            // 结构化数据，REST 直接序列化为 JSON
    LarkTemplateID string                 // 飞书卡片模板 ID（最高优先级）
    LarkVariables  map[string]interface{} // 飞书卡片变量
    Markdown       *MarkdownContent       // Markdown 内容（次优先级）
    PlainText      string                 // 纯文本降级（兜底）
}

type MarkdownContent struct {
    Title   string `json:"title,omitempty"`
    Content string `json:"content,omitempty"`
    Color   string `json:"color,omitempty"`
}
```

### 8.3 四种 Responder 实现

| 实现 | 适用来源 | 核心行为 |
|---|---|---|
| `LarkResponder` | `RequestSourceLark` | 调用 `LarkServices` 发送卡片/文本到飞书会话 |
| `RestResponder` | `RequestSourceAPI` | 将 `CommandResult.Raw` 序列化为 HTTP JSON 响应 |
| `MCPResponder` | `RequestSourceMCP` | 将输出写入字符串 buffer，作为 MCP `tool_result` 返回 |
| `TUIResponder` | `RequestSourceTUI` | 通过 WebSocket 将输出推送为 `command_output` 流式帧 |

```go
// LarkResponder — 复用 opsassist 实现
func NewLarkResponder(dr *DynamicRuntime) Responder { ... }

// RestResponder / MCPResponder — 共用 structuredResponder，通过 Source 区分行为
func NewStructuredResponder(lazyCmd func() *cobra.Command, dr *DynamicRuntime) Responder { ... }

// TUIResponder — 新增，将输出帧推入 WS Hub
func NewTUIResponder(hub *wshub.Hub, clientID string) Responder { ... }
```

`TUIResponder` 的流式输出：

```go
func (r *TUIResponder) Write(p []byte) (n int, err error) {
    r.hub.SendTo(r.clientID, wshub.ServerFrame{
        Type:    wshub.FrameTypeCommandOutput,
        Payload: CommandOutputPayload{Chunk: string(p)},
    })
    return len(p), nil
}
```

### 8.4 DynamicRuntime（per-request 上下文）

```go
// internal/apiserver/pkg/runtime/dynamicruntime.go

type DynamicRuntime struct {
    Source       RequestSource // Lark | API | MCP | TUI
    IsGroup      bool
    IsSRE        bool          // 发送者是否 SRE 成员（控制命令可见性）
    Receiver     Receiver      // 回复目标（飞书 chat_id / open_id，或 WS client ID）
    Backend      string        // "lark" | "openim"（IM 后端标识）
    ConvID       string        // 统一会话 ID
    SessionM     *model.SessionM
    TicketM      *model.TicketM
    LarkServices LarkServices  // 仅 Lark 来源非空
    CardState    CardState
}

// Receiver 统一回复目标（兼容飞书和非飞书来源）
type Receiver struct {
    Type string // "lark_chat" | "lark_user" | "tui_client" | "api" | "mcp"
    ID   string // chat_id / open_id / WS clientID 等
}

func (dr *DynamicRuntime) IsLark() bool { return dr.Source == RequestSourceLark }
func (dr *DynamicRuntime) IsAPI()  bool { return dr.Source == RequestSourceAPI }
func (dr *DynamicRuntime) IsMCP()  bool { return dr.Source == RequestSourceMCP }
func (dr *DynamicRuntime) IsTUI()  bool { return dr.Source == RequestSourceTUI }

// Inject / From — 通过 context 传递 DynamicRuntime（与 opsassist 一致）
func Inject(ctx context.Context, dr *DynamicRuntime) context.Context
func From(ctx context.Context) *DynamicRuntime
```

### 8.5 三种调用路径

#### 路径 1：飞书触发

```
飞书事件（WS/Webhook）
  → im.message.receive_v1
  → handler.ProcessMessageEvent
      → 构造 DynamicRuntime{Source: RequestSourceLark, ...}
      → 检测 "/" 前缀
      → 调用 cmdregistry.ExecuteWithResponder(ctx, cmd, args, LarkResponder)
          → NewChatCommandTree(ctx, sr, LarkResponder)
          → cmd.ExecuteContext(ctx)
          → LarkResponder.SendResult → 发飞书卡片/文本
```

#### 路径 2：REST OpenAPI 触发

```
POST /v1/commands/exec
  Authorization: Bearer <jwt>
  Body: { "command": "/duty sre", "conv_id": "oc_xxxx" }

  → AuthMiddleware（JWT 验证）
  → CommandHandler.Exec
      → 构造 DynamicRuntime{Source: RequestSourceAPI, IsSRE: true, ...}
      → RestResponder（捕获 cobra stdout + result）
      → NewChatCommandTree(ctx, sr, RestResponder)
      → cmd.ExecuteContext(ctx)
      → 返回 HTTP JSON: { "raw": {...}, "text": "...", "markdown": "..." }
```

还支持按命令名直接调用（参考 opsassist `command_rest.go` 的 `/v1/cli/<cmdname>` 模式）：

```
POST /v1/cli/duty
  Body: { "module": "sre" }     # 字段自动映射为 --module sre
→ MapProtoToFlags 反射转换 → 同上执行路径
```

#### 路径 3：MCP Tool 触发

```
MCP tool call: "duty" { "module": "sre" }
  → cobrax.MCPServer（通过 AnnotationMCPTool 过滤，只暴露标记了的命令）
  → withMCPToolMiddleware：
      → 构造 DynamicRuntime{Source: RequestSourceMCP}
      → MCPResponder（捕获输出为字符串）
      → NewChatCommandTree(ctx, sr, MCPResponder)（per-invocation 新实例）
      → cmd.ExecuteContext(ctx)
      → 返回 MCP tool_result 文本
```

#### 路径 4：harness TUI 触发（WebSocket）

```
harness chat TUI 发送 WS frame:
  { "type": "command", "request_id": "r1", "conv_id": "oc_xxx",
    "payload": { "cmd": "/askai 分析告警" } }

  → WS Hub 路由到 CommandHandler
      → 构造 DynamicRuntime{Source: RequestSourceTUI, ...}
      → TUIResponder（向该 client 推送流式 command_output 帧）
      → NewChatCommandTree(ctx, sr, TUIResponder)
      → cmd.ExecuteContext(ctx)
      → 流式推送: { "type": "command_output", "payload": {"chunk": "..."} }
      → 完成时: { "type": "command_done", "request_id": "r1" }
```

### 8.6 cmdregistry — 命令工厂注册表

统一的命令注册机制，使 REST / MCP / TUI 都能按名称调用命令，
无需持有 Cobra 命令树实例：

```go
// internal/apiserver/pkg/cmdregistry/registry.go

// CommandFactory 按需构造一个新的 cobra.Command 实例
type CommandFactory func(out runtime.Responder) *cobra.Command

// Register 注册命令工厂（在各命令文件的 init() 中调用）
func Register(name string, factory CommandFactory)

// Names 返回已注册的全部命令名
func Names() []string

// Execute 按名称执行命令，输出捕获为字符串返回（供 REST/MCP 使用）
func Execute(ctx context.Context, name string, args []string) (string, error)

// ExecuteWithResponder 使用指定 Responder 执行命令（供 TUI/Lark 使用）
func ExecuteWithResponder(ctx context.Context, name string, args []string, out runtime.Responder) error
```

每个命令在 `init()` 中自注册：

```go
// internal/apiserver/command/duty/duty.go
func init() {
    cmdregistry.Register("duty", func(out runtime.Responder) *cobra.Command {
        return NewDutyCmd(context.Background(), nil, out) // sr 从 ctx 取
    })
}
```

---

## 9. 自定义命令支持

### 9.1 目录约定

```
.harness/
├── commands/
│   ├── harness-deploy         # 可执行文件，命令名 "deploy"
│   ├── harness-status         # 命令名 "status"
│   └── harness-restart.sh     # shell 脚本也支持（需有执行权限）
└── config.yaml
```

命名规则：`harness-<command-name>`（与 kubectl plugin 一致）。

### 9.2 自动发现与注册

服务启动时（或 harness chat 启动时）扫描 `.harness/commands/`，
将每个可执行文件注册到 `cmdregistry`：

```go
// internal/apiserver/pkg/cmdregistry/custom.go

// RegisterCustomCommands 扫描 dir，将 harness-* 可执行文件注册为命令
func RegisterCustomCommands(dir string) error {
    entries, _ := os.ReadDir(dir)
    for _, e := range entries {
        if !isExecutable(e) || !strings.HasPrefix(e.Name(), "harness-") {
            continue
        }
        name := strings.TrimPrefix(e.Name(), "harness-")
        binPath := filepath.Join(dir, e.Name())
        Register(name, buildCustomFactory(name, binPath))
    }
    return nil
}

// buildCustomFactory 通过 --help 探测 flags，构造透传的命令工厂
func buildCustomFactory(name, binPath string) CommandFactory {
    // 懒加载：首次调用时解析 --help，后续复用
    var once  sync.Once
    var flags []flagDef
    return func(out runtime.Responder) *cobra.Command {
        once.Do(func() { flags = parseFlagsFromHelp(binPath) })
        return buildPassthroughCmd(name, binPath, flags, out)
    }
}
```

### 9.3 三种调用方式全部可用

自定义命令一旦注册到 `cmdregistry`，自动可通过三种方式调用：

| 调用方式 | 示例 |
|---|---|
| 飞书群聊 | 在飞书群内发送 `/deploy --env prod` |
| REST OpenAPI | `POST /v1/commands/exec` `{"command": "/deploy --env prod"}` |
| MCP Tool | 命令带 `AnnotationMCPTool: "true"` 后自动暴露为 MCP Tool |

### 9.4 注册为 MCP Tool

在 `.harness/commands/` 旁边放同名 `.meta.yaml` 文件声明 MCP 元数据：

```yaml
# .harness/commands/harness-deploy.meta.yaml
mcp:
  enabled: true
  description: "Deploy service to specified environment"
  read_only: false
```

`harness ide init` 读取 `.meta.yaml`，为 `mcp.enabled: true` 的自定义命令生成
MCP Tool schema（从 `--help` 输出的 flags 自动推导），并写入 IDE 配置文件。

---

## 10. 飞书（Lark）后端实现

### 9.1 双模式事件接收

参考 `opsassist/internal/apiserver/handler/bot_sre.go`：

| 模式 | 配置 | 说明 |
|---|---|---|
| WebSocket | `lark.event_mode: websocket` | 长连接，生产推荐 |
| Webhook | `lark.event_mode: webhook` | HTTP POST，需公网暴露 |

WS 模式使用 `larksuite/oapi-sdk-go/v3` 的 `larkws.NewClient`，代码可直接复用 opsassist 实现。

### 9.2 消息事件处理

```
Lark WS/Webhook 事件
    → im.message.receive_v1
    → LarkBackend.handleMessageEvent()
        → 转换为通用 Message 结构
        → 推送到 Backend.Events() channel
    → oai-apiserver 消费 Events() channel
        → 判断是否为命令（"/" 前缀）
        → 命令：CommandExecutor 执行，结果回写 Lark
        → 普通消息：广播到已订阅该会话的所有 harness WS 客户端
```

### 9.3 消息发送

复用 opsassist 的 `biz/v1/bot/sre/message.go` 中的实现，包装为 `LarkBackend.SendMessage`。

---

## 11. OpenIM 后端实现

### 10.1 连接方式

基于 OpenIM WS 协议（port 10001）：

```
认证：POST /auth/get_user_token { secret, platformID, userID } → JWT
WS：  ws://host:10001/?sendID=bot&token=<jwt>&platformID=5&sdkType=js
```

### 10.2 接收消息

连接后监听 `reqIdentifier=2001`（`WSPushMsg`）帧：

```go
// internal/apiserver/im/openim/ws_client.go

func (c *OpenIMWSClient) readLoop(ctx context.Context) {
    for {
        _, data, _ := c.conn.ReadMessage()
        var frame WSFrame
        json.Unmarshal(data, &frame)
        if frame.ReqIdentifier == WSPushMsg {
            var push sdkws.PushMessages
            proto.Unmarshal(frame.Data, &push)
            c.handlePushMessages(push)
        }
    }
}
```

### 10.3 发送消息

```go
// 非 admin 用户需通过 WS WSSendMsg(1003) 发送
func (c *OpenIMWSClient) SendMessage(ctx context.Context, req *SendMessageReq) error {
    msgData := &sdkws.MsgData{
        SendID:      req.SenderID,
        RecvID:      req.RecvID,
        GroupID:     req.GroupID,
        ContentType: 101, // Text
        SessionType: int32(req.SessionType),
        Content:     []byte(`{"content":"` + req.Text + `"}`),
    }
    payload, _ := proto.Marshal(msgData)
    frame := WSFrame{
        ReqIdentifier: WSSendMsg,
        Token:         c.token,
        SendID:        req.SenderID,
        Data:          payload,
    }
    data, _ := json.Marshal(frame)
    return c.conn.WriteMessage(websocket.TextMessage, data)
}
```

---

## 12. 技术栈选型

| 领域 | 库 | 版本 | 说明 |
|---|---|---|---|
| TUI 框架 | `charm.land/bubbletea/v2` | v2 | 聊天客户端 TUI |
| TUI 样式 | `charm.land/lipgloss/v2` | v2 | 布局、颜色、边框 |
| 文本渲染 | `charm.land/glamour` | latest | 消息 Markdown 渲染 |
| HTTP 框架 | `github.com/gin-gonic/gin` | v1 | oai-apiserver HTTP 层 |
| WebSocket | `github.com/gorilla/websocket` | v1 | 客户端和服务端 WS |
| 飞书 SDK | `github.com/larksuite/oapi-sdk-go/v3` | v3 | Lark 消息发送/接收 |
| OpenIM proto | `github.com/openimsdk/protocol` | latest | OpenIM WS 帧协议 |
| JWT | `github.com/onexstack/onexstack/pkg/authn/jwt` | - | 认证 |
| ORM | `gorm.io/gorm` + MySQL | - | 会话/用户持久化 |
| 命令解析 | `github.com/google/shlex` | - | 聊天命令 shell 分词 |
| DI | `github.com/google/wire` | v0.6 | 依赖注入 |
| 错误处理 | `github.com/onexstack/onexstack/pkg/errorsx` | - | 统一错误格式 |
| 日志 | `github.com/onexstack/onexstack/pkg/log` | - | 结构化日志 |

---

## 13. 认证扩展设计

```go
// internal/apiserver/pkg/authn/provider.go

// Provider 是认证插件接口
type Provider interface {
    Name() string
    // Authenticate 验证凭证，返回用户信息
    Authenticate(ctx context.Context, credentials map[string]string) (*UserInfo, error)
}

// UserInfo 认证结果
type UserInfo struct {
    UserID   string
    Name     string
    Email    string
    Provider string           // "lark", "local", "apikey"
    Metadata map[string]any   // 飞书 OpenID、内部员工 ID 等
}

// 注册的 providers
var providers = map[string]Provider{
    "lark":   &LarkProvider{},   // 飞书用户认证（验证 lark_user_access_token）
    "local":  &LocalProvider{},  // 用户名/密码
    "apikey": &APIKeyProvider{}, // API Key
}
```

JWT Payload：
```json
{
  "sub": "user:lark:ou_xxxx",
  "name": "Colin Kong",
  "provider": "lark",
  "open_id": "ou_xxxx",
  "exp": 1754000000
}
```

---

## 14. 实现阶段规划

### Phase 1：基础设施（2周）

**目标：** oai-apiserver 能启动，harness chat 能连接并收发消息

- [x] 创建 `cmd/oai-apiserver` 目录结构
- [x] 实现 Wire DI：DB + Store + WS Hub + Auth
- [x] 实现 WS Hub（`internal/apiserver/pkg/wshub/`）
  - `hub.go`：管理所有 harness 客户端连接，广播消息
  - `client.go`：单个 WS 连接的 readPump/writePump
- [x] 实现认证接口（local + apikey provider）
  - `POST /v1/auth/login`
  - JWT 签发（`onexstack/pkg/authn/jwt`）
- [x] 实现 IM 接口抽象（`internal/apiserver/im/interface.go`）
- [x] 实现客户端 `internal/harness/chat/client.go`
  - WS 连接管理（连接、重连、心跳）
  - Token 加载/保存 (`~/.harness/token`)
- [x] 实现基础 TUI 骨架（`internal/harness/chat/tui/`）
  - 三面板布局（会话列表、消息流、输入框）
  - 导航键（j/k，Enter，i/Esc）

**验收：** `harness chat --server localhost:8080 --backend local` 能登录并看到空的会话列表

---

### Phase 2：飞书集成（2周）

**目标：** 飞书群聊和私聊消息实时同步到 harness TUI

- [x] 实现 `LarkBackend`（复用 opsassist 实现）
  - WebSocket 模式事件接收
  - Webhook 模式事件接收
  - 消息发送（SendMessage → Lark API）
- [x] 实现 Lark 认证 Provider
  - `POST /v1/auth/login { provider: "lark", lark_token: "..." }`
  - 调用 Lark `/auth/v3/app_access_token` 验证 token
- [x] oai-apiserver 消费 LarkBackend Events：
  - 新消息 → 推送到订阅该会话的所有 harness WS 客户端
- [x] `harness chat` 订阅会话（`subscribe` frame）
- [x] TUI `MessageView` 实时追加新消息
- [x] TUI `ConversationList` 显示 Lark 群组/私聊列表

**验收：** 飞书群内发消息，harness TUI 实时显示；harness 发消息，飞书群可见

---

### Phase 3：聊天命令系统 + Responder（1.5周）

**目标：** `/` 前缀命令可用，多源调用架构（Lark/API/MCP/TUI）就位

- [x] 在 `pkg/cobrax/chat_annotations.go` 定义 Annotation 常量
- [x] 实现 `pkg/runtime/dynamicruntime.go`：`DynamicRuntime` + `RequestSource` + `Receiver` + context helpers
- [x] 实现 `pkg/runtime/responder.go`：`Responder` 接口 + `CommandResult`
  - `LarkResponder`（调用 LarkServices 发飞书卡片）
  - `StructuredResponder`（REST/MCP 共用，按 Source 切换行为）
  - `TUIResponder`（通过 WS Hub 推送流式 `command_output` 帧）
- [x] 实现 `pkg/cmdregistry/registry.go`：`CommandFactory` + `Register / Execute / Names`
- [x] 实现 `pkg/cmdregistry/custom.go`：`RegisterCustomCommands`（扫描 `.harness/commands/`）
- [x] 实现 `command/cmd.go`：`NewChatCommandTree` / `HideCommands` / `ValidateCommands`
  - `core/`：`/help`（按域分组）、`/version`
  - `ai/`：`/askai`（流式输出）、`/clear`
- [x] 实现 REST handler `handler/command.go`：
  - `POST /v1/commands/exec`（通用命令执行，Source=API）
  - `POST /v1/cli/:cmdname`（按名直接调用）
  - `GET /v1/commands`（列出全部命令树）
- [x] TUI `input_box.go` 实现 `/` 补全（从本地 cmdregistry 读取）
- [x] `harness chat --help` 不显示 `AnnotationChatOnly` 命令

**验收：** TUI 输入 `/askai 你好` 得到流式回复；`POST /v1/commands/exec` 返回 JSON；MCP 调用同一命令返回 tool_result 文本

---

### Phase 4：值班命令（1周）

**目标：** 对接 opsassist 值班类功能

- [x] 实现 `duty/` 域命令：`/duty`、`/oncall`、`/close`、`/invite`、`/hand`
  - 各命令在 `init()` 中向 `cmdregistry` 注册，自动可通过 Lark/API/MCP/TUI 调用
- [x] 实现群组 ticket 状态管理（DB 持久化）

---

### Phase 5：OpenIM 集成（1周）

**目标：** 切换到 OpenIM 后端

- [x] 实现 `OpenIMBackend`
  - REST `/auth/get_user_token` 认证
  - WS 连接（port 10001，json 帧）
  - `WSPushMsg(2001)` 接收，`WSSendMsg(1003)` 发送
  - 会话列表（`/jssdk/get_active_conversations`）
- [x] `harness chat --backend openim --server localhost:10002`

---

### Phase 6：自定义命令（1周）

**目标：** `.harness/commands/` 中的可执行文件自动注册为命令，三种调用方式全部可用

- [x] `buildCustomFactory`：通过 `--help` 输出懒加载解析 flags，构造透传 cobra.Command
- [x] 服务启动时调用 `cmdregistry.RegisterCustomCommands(".harness/commands/")`
- [x] 实现 `.meta.yaml` 解析（mcp.enabled 等字段）
- [x] `harness ide init` 扫描 `.harness/commands/`，为 `mcp.enabled: true` 的命令生成 MCP Tool schema

---

### Phase 7：完善与打磨（持续）

- [x] 消息历史加载（打开会话时加载最近 50 条）
- [x] 消息 Markdown 渲染（glamour）
- [x] @提及高亮
- [x] 未读消息计数
- [ ] 桌面通知（@我 时）
- [ ] 多 IM 后端同时连接
- [x] `.harness/config.yaml` 配置持久化

---

## 15. 关键参考文件

| 文件路径 | 参考内容 |
|---|---|
| `opsassist/internal/apiserver/command/cmd.go` | 命令树构建、注解过滤 |
| `opsassist/internal/apiserver/command/cmd_askai.go` | AI 流式命令实现 |
| `opsassist/internal/apiserver/biz/v1/bot/sre/message.go` | Lark 消息发送 |
| `opsassist/internal/apiserver/handler/bot_sre.go` | Lark WS/Webhook 事件接收 |
| `opsassist/internal/apiserver/pkg/runtime/` | StaticRuntime/DynamicRuntime 模式 |
| `openim-server/internal/msggateway/` | OpenIM WS 协议实现 |
| `slack-term/context/context.go` | TUI 多面板布局参考 |
| `slack-term/handlers/event.go` | 实时消息处理 |
| `harness/internal/harness/shell/model.go` | 现有 Bubble Tea shell 实现 |
| `harness/internal/harness/tpl/project/internal/apiserver/handler/gin/websocket.go` | WS Hub 模板 |

---

## 16. 配置文件设计

### oai-apiserver 配置（`configs/oai-apiserver.yaml`）

```yaml
server:
  addr: ":8080"
  mode: "release"

jwt:
  key: "change-me-in-production"
  expiry: "24h"

lark:
  app_id: "cli_xxx"
  app_secret: "xxx"
  event_mode: "websocket"   # websocket | webhook
  verification_token: "xxx"

openim:
  api_addr: "http://localhost:10002"
  ws_addr:  "ws://localhost:10001"
  admin_user_id: "imAdmin"
  secret: "openIM123"

database:
  dsn: "root:password@tcp(127.0.0.1:3306)/oai?charset=utf8mb4"
  
log:
  level: "info"
  format: "json"
```

### harness 客户端配置（`~/.harness/config.yaml`）

```yaml
default_server: "https://oai-apiserver.example.com"
default_backend: "lark"

servers:
  - name: "prod"
    addr: "https://oai-apiserver.example.com"
  - name: "local"
    addr: "http://localhost:8080"
```

---

## 17. 接口兼容性考虑

- **harness 向后兼容**：`harness chat` 当前功能（交互式 shell）在未配置 server 时降级为现有模式
- **IMBackend 扩展**：未来接入微信企业版、DingTalk 等，只需实现 `Backend` 接口
- **命令共享**：现有 `prd`、`rag` 等命令通过添加注解即可出现在聊天模式中，无需修改命令逻辑

---

*文档版本：v0.3 — 2026-08-04（重构：删除 CommandProvider 接口和群组作用域区分，新增 Responder / DynamicRuntime / cmdregistry 多源调用架构，参考 opsassist 设计）*
