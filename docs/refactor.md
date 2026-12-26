# oai-apiserver 服务拆分重构方案（docs/refactor.md）

> 目标文件：`docs/refactor.md`。本方案为重构设计文档，待确认后落地并开始实施。

---

## 一、背景与目标（Context）

当前 `harness` 项目中，`cmd/oai-apiserver` + `internal/apiserver` 是一个**单体服务**，把三类能力耦合在一起：

1. **Lark Bot 接入**（`internal/apiserver/im/lark`、`biz/v1/chat`）——IM 事件订阅、命令执行、流式卡片回复。
2. **Agent 编排**（`biz/v1/agent`、`pkg/agent`、`pkg/chatmodel`、`pkg/agentstream`）——http/eino 双引擎、会话记忆、事件流渲染。
3. **IM 网关 / TUI**（`pkg/wshub`、`biz/v1/chat` 转发逻辑）——WebSocket Hub，让 `harness chat` 连上来收发消息。

目标：按职责把单体拆分为 **oai-llmserver（智能体编排平台）**、**oai-chatserver（Lark 机器人）**、**oai-chatserver（消息转发网关）** 三个独立服务，`harness` CLI 客户端保留并调整指向。拆分后：

- **高内聚低耦合**：每个服务单一职责，服务间通过标准协议（OpenAI 兼容 HTTP / REST）通信。
- **可扩展**：LLMOps 平台可独立演进；IM 后端（Lark/OpenIM）通过 `im.Backend` 接口替换。
- **复用优先**：遵循 OneX 技术栈（wire DI、`handler→biz→store` 分层、`pkg/options`、`errorsx`、`log`），共享代码下沉到 `internal/pkg`。

已确认的决策：
- **Lark 归属**：双独立 Lark 应用（botserver 与 imserver 各绑定自己的 Lark 应用）。
- **迁移方式**：分阶段迁移（llmserver → imserver → botserver → 清理）。
- **llmserver 范围**：完整 CRUD 管理面（Agent/MCP/SKILL/Prompt/Model/知识库 + OpenAI 兼容接口）。
- **命令执行链路**：命令完全走 Lark 通道——harness chat 把 `/命令` 作为普通聊天消息发出，由 botserver 从 Lark 消息中解析执行，imserver 不感知命令。
- **持久化**：llmserver、botserver 持久化层通过接口同时支持 MySQL 与 Bitable 两种后端，默认 MySQL。
- **外部调用**：跨服务客户端集成进 Clientset，通过 Clientset 调用。

---

## 二、目标架构

```
                        ┌──────────────────────────────────────────┐
                        │           harness (CLI 客户端)             │
                        │  harness chat  ──▶  oai-chatserver (:8081)   │
                        └──────────────┬───────────────────────────┘
                                       │ WebSocket + REST (harness wire protocol)
                                       ▼
        ┌────────────── oai-chatserver (消息同步网关 :8081) ──────────────┐
        │  wshub (harness chat 客户端)                                   │
        │  im/lark (独立 Lark 应用#2：消息同步)                          │
        │  auth (JWT login) · store: message/session/user              │
        │  biz/chat: 纯消息同步 —— Lark ⇄ harness chat 双向              │
        │  （不解析 / 命令，不做 AI，不转发命令）                          │
        └──────────────┬───────────────────────────┬──────────────────┘
                       │ Lark 消息（普通聊天）       │ Lark 消息（/命令）
                       │                           │
                       ▼                           ▼
   ┌────────────── oai-chatserver (Lark 机器人 :8082) ──────────────┐
   │  im/lark (独立 Lark 应用#1：Helper bot)                         │
   │  biz/bot: ProcessMessage —— 解析 / 前缀 → 命令；@bot → AI       │
   │  command/: cobra 命令树 (core/ai/duty/msg)                      │
   │  pkg/runtime: StaticRuntime/DynamicRuntime/Responder            │
   │  pkg/cmdregistry: 命令注册 + 自定义命令                          │
   │  duty/: 值班/工单系统 · store: ticket/session (双后端)          │
   │  AI 命令 ──clientset.LLMServer()──▶ llmserver                  │
   └──────────────┬──────────────────────────────────────────────┘
                  │ OpenAI 兼容 HTTP (/v1/chat/completions)
                  ▼
   ┌────────────── oai-llmserver (智能体编排平台 :8080) ────────────┐
   │  OpenAI 兼容接口 /v1/chat/completions (SSE + sync)              │
   │  管理面 CRUD: agent/mcp/skill/prompt/model/knowledge/secret    │
   │  biz/agent: eino + http 引擎 · agentbuilder · runnercache      │
   │  store: 接口 + MySQL/Bitable 双后端 (默认 MySQL)                │
   │  pkg: mem/runstop · chatmodel · llmhttp · tools                │
   └───────────────────────────────────────────────────────────────┘
```

服务端口建议（flag 可覆盖）：llmserver `:8080`、imserver `:8081`、botserver `:8082`。

### 命令执行链路（关键）

```
harness chat 输入 /xxx（作为普通消息 send 帧发出，而非 command 帧）
  → oai-chatserver 把该消息同步到 Lark（群聊 / 用户↔Helper bot 私聊窗口）
  → oai-chatserver（Helper bot，应用#1）经 Lark WebSocket 收到该消息
  → strings.HasPrefix(text, "/") 判定为命令 → cobra 命令执行
  → 结果回复到 Lark 群聊 / 私聊（Helper bot 身份）
  → oai-chatserver（应用#2）同步到该回复 → 推送给 harness chat 显示
```

| 环节 | 归属 |
|---|---|
| `/命令` 的下发 | harness chat → 普通消息（`send` 帧）→ imserver → Lark |
| `/命令` 的解析执行 | oai-chatserver（Lark WebSocket 收消息，解析 `/` 前缀） |
| 结果回显 | botserver → Lark → imserver → harness chat |

> 命令执行完全收敛到 botserver 一处；imserver 是纯消息通道，不感知命令。

---

## 三、服务边界与代码迁移映射

### 3.1 oai-llmserver（智能体编排平台）

**职责**：Agent 编排运行 + 完整资源管理 + OpenAI 兼容接口。**不感知 Lark、不感知 harness chat**。

| 来源（当前 `internal/apiserver/`） | 去向（`internal/llmserver/`） | 说明 |
|---|---|---|
| `biz/v1/agent/*` | `biz/v1/agent/*` | Agent 编排（http/eino 引擎、并发控制、超时、取消） |
| `pkg/agent/*` | `pkg/agent/*` | Agent API 定义（`AskRequest`/`Event`/`IAgentBiz`） |
| `pkg/chatmodel/*` | `pkg/chatmodel/*` | eino OpenAI 兼容 chatmodel |
| `pkg/llmhttp/*` | `pkg/llmhttp/*` | LLM 重试/降级 |
| `pkg/tools/*` | `pkg/tools/*` | 工具注册表 |
| `pkg/mem/*` | `pkg/mem/*` | Agent 会话记忆（Redis/内存） |
| `pkg/runstop/*` | `pkg/runstop/*` | run 取消（跨 Pod） |
| `store/resource.go` `store/mysql/*` `store/bitable/*` `store/cache/*` | 同构迁移 + 扩展为完整 CRUD | 见「四、持久化层设计」 |
| `types/resource.go` | `types/resource.go` | 资源领域类型，新增 Prompt/Model |
| `pkg/agentstream/stream.go` | `pkg/agentstream/stream.go` | 事件泵（`Pump`），sink 改为 OpenAI SSE 实现 |

**新增（参考 opsassist + 全新）**：
- `handler/chat_completions.go`：OpenAI 兼容 `/v1/chat/completions`（SSE 流式 + 同步 JSON），参考 `opsassist/internal/apiserver/handler/chat_completions.go`。
- `pkg/agentbuilder/`：eino adk `deep.New` 编排组装（base tools + 资源 + middleware），参考 `opsassist/internal/apiserver/pkg/agentbuilder`。
- `pkg/runnercache/`：Runner 缓存（单飞 + stale-while-revalidate）。
- `biz/v1/{agent,mcp,skill,prompt,model,knowledgebase,secret,module}/`：各实体完整 CRUD biz。
- `handler/{agent,mcp,skill,prompt,model,knowledgebase,secret,module}.go`：CRUD REST handler。
- `store/`：新增 `PromptRecord`、`ModelRecord` 等实体 + CRUD store 接口（见第四节）。

### 3.2 oai-chatserver（Lark 机器人）

**职责**：Lark 机器人后端，cobra 命令，AI 命令经 Clientset 调用 llmserver。

| 来源 | 去向（`internal/botserver/`） | 说明 |
|---|---|---|
| `command/*`（core/ai/duty/msg） | `command/*` | cobra 命令树（`NewChatCommandTree`/`HideCommands`/`ValidateCommands`） |
| `pkg/cmdregistry/*` | `pkg/cmdregistry/*` | 命令注册 + 自定义命令透传 |
| `pkg/runtime/*` | `pkg/runtime/*` | StaticRuntime/DynamicRuntime/Responder（LarkResponder/StructuredResponder） |
| `pkg/annotations/*` | `pkg/annotations/*` | 命令注解常量 |
| `pkg/validation/*` | `pkg/validation/*` | 校验 |
| `duty/*` | `duty/*` | 值班/工单系统 |
| `store/ticket.go` `store/session.go` | 抽象为接口 + MySQL/Bitable 双后端 | 见第四节 |
| `im/interface.go` | `internal/pkg/im`（共享） | IM 抽象 |
| `im/lark/*` | `internal/pkg/im/lark`（共享） | Lark 适配器（应用#1） |
| `biz/v1/chat/chat.go` 的 `ProcessIMEvent`（命令分支） + `pipeline.go`（`handleLarkMessage`/`runAI`/`handleCardAction`） | `biz/bot/sre.go` + `biz/bot/message.go` | Lark 消息处理（命令解析、@bot AI、卡片回调），参考 `opsassist/.../bot/sre` |
| `handler/command.go` | `handler/command.go` | REST `/v1/commands/*` + `/v1/cli/:cmdname`（供 MCP / 外部 API 直调，不再供 imserver 转发） |

**AI 命令调用 llmserver 的方式**：botserver 的 `/askai`、`/clear`、`/agent` 等命令不再直接持有 Agent engine，而是通过 **`clientset.LLMServer().ChatCompletions()`** 指向 llmserver 的 `/v1/chat/completions`，把返回的流式输出渲染成 Lark 流式卡片（复用 `im/lark/streaming.go` + `agentstream` sink 思路）。

### 3.3 oai-chatserver（消息同步网关）

**职责**：harness chat ⇄ Lark 双向消息同步。**不解析命令、不做 AI、不转发命令**——纯消息通道。

| 来源 | 去向（`internal/imserver/`） | 说明 |
|---|---|---|
| `pkg/wshub/*` | `pkg/wshub`（共享） | WebSocket Hub + 帧协议 |
| `biz/v1/chat/chat.go` 的 `ProcessIMEvent`（仅消息广播 + 缓存）+ `SendToIM` + `persist` + `SearchMessages` + `ListMembers` + `ListConversations` + `GetHistory` | `biz/v1/chat/*` | 纯消息同步（移除命令执行与 AI 分支） |
| `biz/v1/chat/history.go` `send.go` | `biz/v1/chat/*` | 历史/发送 |
| `handler/chat.go` `handler/auth.go` | `handler/chat.go` `handler/auth.go` | WS + 会话/成员/搜索 + 登录 |
| `biz/v1/auth/*` | `biz/v1/auth/*` | JWT 登录 |
| `store/message.go` `session.go` `user.go` | `store/*`（保持 GORM） | 消息缓存、会话读状态、用户 |
| `model/session.go` `user.go` `fake.go` | `model/*` | 领域模型 |
| `im/interface.go` + `im/lark/*` | `internal/pkg/im` + `internal/pkg/im/lark`（共享） | Lark 适配器（应用#2） |
| `pkg/middleware/auth.go` | `internal/pkg/middleware/gin`（共享） | JWT 认证中间件 |

> 移除项：`ExecuteTUICommand` / `ExecuteAPICommand` / `executeCommand` / `executeCommandWithResponder` / `CommandTree` / `handleLarkMessage` / `runAI` / `handleCardAction` 均**不进入 imserver**（分别归属 botserver 或删除）。

### 3.4 harness CLI（保留并调整）

- `cmd/harness`、`internal/harness/*` 整体保留。
- `harness chat` 的 `--server` 默认指向 **oai-chatserver**（原 `oai-apiserver:5555` 改为 imserver 地址）。
- `harness chat login` 登录接口同样指向 imserver。
- **客户端 `/` 命令发送方式调整**：`internal/harness/chat/tui/` 的 `submitInput` 不再区分命令/普通消息走不同帧——输入 `/xxx` 也统一走 `SendMessage`（`send` 帧），作为普通文本发给 imserver，最终经 Lark 由 botserver 解析执行。
- **保留能力**：`/` 命令补全（`internal/harness/chat/commands/tree.go` 的 `Candidates`）仍从服务端命令树拉取做 TAB 补全；`SendCommand` 帧类型可保留于协议定义但客户端不再主动使用（向后兼容），或随协议清理移除。
- 客户端 WS 帧协议（`send`/`message`/`ack`/`subscribe`/`ping`）、`tui/*`、`renderer/*` 基本不变。

---

## 四、持久化层设计（接口 + MySQL/Bitable 双后端）

> 要求：llmserver、botserver 的持久化层通过接口同时支持 MySQL 与 Bitable 两种后端，默认 MySQL。

### 4.1 统一 Store 接口模式

复用并扩展现有 `AIStore` + `ResourceLoader` 的双后端雏形，形成「聚合接口 + 每实体子接口 + 双实现」：

```go
// IStore 聚合接口（llmserver / botserver 各自定义所需子集）
type IStore interface {
    Agents() IAgentStore
    MCPs() IMCPStore
    Skills() ISkillStore
    Prompts() IPromptStore          // 新增实体
    Models() IModelStore            // 新增实体
    KnowledgeBases() IKnowledgeBaseStore
    Secrets() ISecretStore
    Modules() IModuleStore
    Tickets() ITicketStore          // botserver：工单
    Sessions() ISessionStore        // botserver：群会话元数据
}

// 每个子接口：Get/List/Create/Update/Delete，写操作返回 error
type IAgentStore interface {
    Get(ctx, name) (*types.AgentM, error)
    List(ctx) ([]*types.AgentM, error)
    Create(ctx, *types.AgentM) error
    Update(ctx, *types.AgentM) error
    Delete(ctx, name) error
}
```

现有 `AIStore`（只读 Get/List 无 error）升级为上述**可写**接口，写方法统一返回 `error`（可被 cache 装饰器刷新）。

### 4.2 后端选择与注入

- 复用 `pkg/options/resource_options.go` 的 `Source` 字段（`mysql` | `bitable`），语义扩展为「持久化后端选择」，默认 `mysql`。
- wire 里新增 provider：`ProvideAIStore` 按 `Source` 返回对应实现（MySQL 或 Bitable），外层套 `cache` 装饰器（stale-while-revalidate + singleflight，读缓存 + 写后刷新）。
- botserver 的 ticket/session 同理：`ITicketStore`/`ISessionStore` 双实现，默认 MySQL。

```go
func ProvideAIStore(cfg) store.AIStore {
    var loader store.ResourceLoader
    switch cfg.Source {
    case "bitable": loader = bitable.NewLoader(client, cfg.Bitable)
    default:        loader = mysql.NewLoader(db)  // 默认 MySQL
    }
    return cache.NewAIStore(loader, cfg.RefreshInterval)
}
```

### 4.3 两种实现

| 后端 | 现有基础 | 需扩展 |
|---|---|---|
| **MySQL（默认）** | `store/mysql/loader.go`（GORM 只读）+ `records.go`（`AgentRecord/SkillRecord/MCPRecord/KnowledgeBaseRecord/ModuleRecord/SecretRecord` + `toDomain`） | ① 补齐 `fromDomain` 反向映射 + `Create/Update/Delete`；② 新增 `PromptRecord`、`ModelRecord`（+ botserver `TicketRecord`/`SessionRecord`）；③ `registry.Register` 自动迁移 |
| **Bitable** | `store/bitable/loader.go`（只读 `fetchAll` + `asString/asStringList/asInt/asInt64/asFloat` 字段解码） | ① 扩展可写：用 Lark Bitable record `create/update/delete` API 实现 `Create/Update/Delete`；② 复用字段类型映射（文本/单选/多选/数字/日期）；③ 分页读取 `fetchAll` 已支持 |

### 4.4 Bitable 写入注意事项（写入方案时注明，不阻塞）

- Bitable 写操作受 API 限流，适合**配置型资源**（agent/skill/mcp/prompt/model/kb/secret/module、ticket/session 这类低频写入）；高频运行时数据（如 imserver 的 message 缓存）不在 Bitable 后端范围（用户仅要求 llmserver + botserver）。
- 列表字段（`[]string`）在 Bitable 中映射为多选列，存储 JSON 或分隔符。
- 默认 MySQL 保证开箱即用；Bitable 作为已实现的可选后端，通过 `resource.source: bitable` 切换。

---

## 五、Clientset 跨服务客户端

> 要求：调用外部客户端时，客户端集成在 Clientset 中，通过 Clientset 方式调用。

### 5.1 设计

沿用现有 Clientset 模式（`clientset.Interface` + typed client + fake + 全局单例 `CS`，见 `internal/apiserver/pkg/clientset`）。新建共享包 `internal/pkg/clientset`，聚合「对其他服务」的类型化客户端：

```go
// internal/pkg/clientset/clientset.go
type Interface interface {
    LLMServer() llmserver.Interface   // 调 oai-llmserver
    // BotServer()/IMServer() 按需预留，本次仅 botserver 调 llmserver
}
```

每个 typed client 基于 resty（与 `typed/oss` 一致）+ `fake` 实现用于测试：

| 客户端 | 位置 | 封装方法 | 使用方 |
|---|---|---|---|
| `llmserver.Interface` | `internal/pkg/clientset/typed/llmserver` | `ChatCompletions(ctx, *v1.ChatCompletionRequest) (*Response, error)` + `ChatCompletionsStream(...)`（SSE 回调） | botserver 的 `/askai` 等 AI 命令 |

每个 typed client 提供 `fake.Interface`（内存 mock），供单元测试注入。

> 说明：命令执行完全走 Lark 通道后，imserver 不再调用 botserver，故 `BotServer()` 客户端本次**不实现**（如未来有服务间直调需要再按同模式扩展）；`IMServer()` 亦暂不实现。

### 5.2 配置与注入

- 目标地址通过 options 注入：botserver 配 `llmserver.addr`（新增 `pkg/options` 的 `LLMServerOptions`，含 `addr` + `api-key`/`aksk`）。
- wire 注入 `clientset.Interface`，biz 层通过 `clientset.LLMServer()` 调用，不直接持有 resty client。

---

## 六、API 定义（Protobuf，`pkg/api/<server>/v1`）

遵循：**每个服务的 API struct 用 protobuf 定义**，`go_package` 指向 `pkg/api/<server_name>/v1;v1`，service 名按 `LLMServer`/`BotServer`/`IMServer`（对应 PROJECT 的 `grpcServiceName`）。

### 6.1 `pkg/api/llmserver/v1`（新）

- `chat_completion.proto`：OpenAI 兼容 `ChatCompletionRequest/Response/Choice/Message/Usage/StreamResponse/StreamChoice`（对齐 opsassist `pkg/api/apiserver/v1/chat.proto`：`SessionID/Agent/Model/Messages/Temperature/MaxTokens/TopP/Stream/SenderID`）。
- `agent.proto`、`mcp.proto`、`skill.proto`、`prompt.proto`、`model.proto`、`knowledge_base.proto`、`secret.proto`、`module.proto`：各实体 CRUD 消息（`Create/Update/Delete/Get/List XxxRequest/Response` + `Xxx` 实体，字段对齐 `types/resource.go`，Prompt/Model 新增）。
- `healthz.proto`：健康检查（从 apiserver 平移）。

### 6.2 `pkg/api/botserver/v1`

- `command.proto`：`ExecCommandRequest/Response`（`command`/`conv_id` → `raw/text/markdown`）、`ListCommandsResponse`、`CommandNode`（命令树序列化）——供 MCP / 外部 API 直调。
- `healthz.proto`。

### 6.3 `pkg/api/imserver/v1`

- `conversation.proto`、`message.proto`、`member.proto`：会话/消息/成员结构（REST；WS 帧仍用 `wshub` JSON）。
- `auth.proto`：`LoginRequest/Response`（`provider/username/password/api_key` → `token/user_id/name/expires_at`）。
- `healthz.proto`。

### 6.4 处置

- `pkg/api/apiserver/v1` 的 `example.proto`/`fake.proto`（脚手架示例）、`user.proto`（遗留模板）、`wsmessage.proto`（与现网 wshub JSON 协议脱节）随 apiserver 一并清理或归档说明。
- 生成流程（scaffold 强制步骤）：`make protoc` 生成 `.pb.go`，`go generate ./internal/...` 生成 wire。

---

## 七、分阶段迁移计划

> 每个阶段以「可编译、可运行、可验证」为验收门槛。全程保留 `oai-apiserver` 直到 Phase 4。

### Phase 0：脚手架与共享包（准备）
1. 用 `harness create webserver` 生成 `cmd/oai-llmserver`、`cmd/oai-chatserver`、`cmd/oai-chatserver`（二进制名/grpcServiceName 按 PROJECT）。
2. 生成后执行 `make protoc` + `go generate ./internal/...`（scaffold 强制步骤）。
3. 平移共享包到 `internal/pkg`（im、im/lark、wshub、larkcard、clientset、middleware/gin）。
4. 建立 `pkg/api/{llmserver,imserver,botserver}/v1` 初始 proto（healthz + 实体骨架）。
5. 建立 `internal/pkg/clientset`（`LLMServer()` typed client + fake）。
6. 验收：`go build ./cmd/...` 通过，三个空服务可启动并响应 `/healthz`。

### Phase 1：oai-llmserver（Agent 平台）
1. 迁移 `biz/v1/agent`、`pkg/agent`、`pkg/chatmodel`、`pkg/llmhttp`、`pkg/tools`、`pkg/mem`、`pkg/runstop`。
2. 持久化层改造：`types/resource.go` + `store`（接口化 + MySQL/Bitable 双后端完整 CRUD + 新增 Prompt/Model）。
3. 实现 `handler/chat_completions.go`（OpenAI 兼容，参考 opsassist）。
4. 实现 `pkg/agentbuilder` + `pkg/runnercache`（eino adk 编排 + 缓存）。
5. 实现各实体 CRUD handler/biz/store + REST 路由。
6. 验收：`curl /v1/chat/completions` 同步/流式返回；各实体 CRUD 走通；`resource.source=mysql|bitable` 切换可运行。

### Phase 2：oai-chatserver（消息同步）
1. 迁移 `pkg/wshub`（共享）、`biz/v1/chat`（**纯消息同步，移除命令/AI 分支**）、`biz/v1/auth`、`handler/chat`、`handler/auth`、`store/message/session/user`。
2. 绑定独立 Lark 应用#2，实现 Lark ⇄ harness chat 双向消息同步。
3. 验收：`harness chat --server :8081` 登录后，Lark 群消息实时出现在 TUI；TUI 发消息同步到 Lark 群。

### Phase 3：oai-chatserver（Lark 机器人）
1. 迁移 `command/*`、`pkg/cmdregistry`、`pkg/runtime`、`pkg/annotations`、`pkg/validation`、`duty/*`。
2. 持久化层：`store/ticket`、`store/session` 抽象为接口 + MySQL/Bitable 双后端（默认 MySQL）。
3. 迁移 Lark 消息处理（参考 opsassist `bot/sre`）：`ProcessMessage`（命令解析/`/` 前缀/@bot AI）、`ProcessCard`、`SendText/Card/StreamingCard`。
4. AI 命令改造：`/askai` 等经 `clientset.LLMServer().ChatCompletions()` 调 llmserver，流式渲染 Lark 卡片。
5. 实现 `handler/command.go`（REST 命令执行，供 MCP / 外部 API 直调）。
6. 验收：Lark 群/私聊内 `/help`、`/askai`、`/oncall` 可用；AI 命令经 llmserver 流式回复；ticket/session 在 mysql/bitable 间可切换。

### Phase 4：清理与收尾
1. 删除 `cmd/oai-apiserver`、`internal/apiserver`、`pkg/api/apiserver`。
2. 更新 `harness chat` 默认 server 指向 imserver；`configs/*.yaml` 拆为三个服务配置。
3. 清理遗留项：`chat.go`/`handler/chat.go` 的 `fmt.Println("111...")` 调试输出；`handler/healthz.go` 对 `miniblog` 包的遗留引用；`msg/send_msg.go` 未注册问题（迁移到 botserver 时一并注册）。
4. 全量 `make build` + `go test ./...` + `go vet ./...`。

---

## 八、关键技术决策与最佳实践

1. **分层遵循 Clean Architecture**（`handler → biz → store`，接口解耦，wire DI），复用 OneX 栈：`pkg/app`、`pkg/server`、`pkg/options`、`pkg/errorsx`、`pkg/log`、`pkg/middleware`、`pkg/otel`。
2. **错误处理**：统一 `errorsx.ErrorX` + `internal/pkg/errno` 两级错误码（`平台级.资源级`），错误在源头 wrap、上层透传。
3. **日志**：`slog`/`log` 结构化日志，消息英文、snake_case key，敏感信息脱敏。
4. **服务间通信**：命令走 Lark 通道（imserver 不直调 botserver）；仅 botserver→llmserver 的 AI 调用经 **Clientset** 类型化客户端（OpenAI 兼容 HTTP）。不引入 gRPC/消息队列做服务间 RPC（`internal/pkg/kafka` 保留给 `oai-mqserver`）。
5. **eino 编排**：llmserver 用 eino adk `deep.New` + `Runner`（复用 opsassist 成熟组合）；botserver 经 `clientset.LLMServer()` 调 llmserver。
6. **nil 指针解引用**：遵循 `convention code-quality`——对**明确不可能为 nil 的指针**直接用 `*p` 解引用（如 SDK 契约保证存在的字段、内部构造的结构体）；只有外部 API/SDK 可能返回 nil 的**可选字段**才用 `ptr.From`/`ptr.FromOr`。迁移 opsassist 代码时，把 `ptr.Deref(event.Event.Message.MessageType, "")` 这类「SDK 保证存在」的取值改为直接 `*event.Event.Message.MessageType`。禁止手写 `if p != nil { v = *p }`，也禁止手写 `&value` 取地址（用 `ptr.To`）。
7. **命名**：`LLMServer`/`BotServer`/`IMServer` 作为 proto service 名与 Go 类型前缀。
8. **幂等/去重**：消息按 `MsgID` 去重（现有 `store/message.go` 已实现，imserver 保留）。

---

## 九、验证方案（端到端）

1. **编译/静态检查**：`make build`、`go vet ./...`、`go test ./...`。
2. **llmserver**：`curl -N http://localhost:8080/v1/chat/completions -d '{"model":"...","messages":[...],"stream":true}'` 观察 SSE；CRUD 用 `curl` 增删改查各实体；`resource.source=mysql|bitable` 分别验证。
3. **imserver**：`harness chat --server http://localhost:8081` 登录 → Lark 群发消息实时显示 → TUI 发消息 Lark 群可见。
4. **botserver**：Lark 群/私聊内 `/help`、`/askai 你好`、`/oncall --list`，验证命令执行 + AI 流式卡片 + 值班功能；ticket/session 在 mysql/bitable 间切换验证。
5. **端到端命令链路**：`harness chat` 输入 `/askai 你好` → 作为普通消息 → imserver → Lark → botserver 解析执行 → 结果回显 Lark → imserver → harness chat TUI 可见。
6. **回归**：确认原有功能全部保留（会话列表、历史、@提及、未读、搜索、自定义命令、MCP 命令注册）。

---

## 附：现有功能迁移清单（防遗漏）

| 现有功能 | 目标服务 | 状态 |
|---|---|---|
| JWT 登录（local/apikey/lark provider） | imserver（chat 登录）+ 各服务 auth 中间件 | 迁移 |
| 会话列表/历史/成员/搜索 | imserver | 迁移 |
| WS Hub + 帧协议 + TUI 命令补全 | imserver | 迁移 |
| 消息本地缓存（MsgID 去重） | imserver | 迁移 |
| 消息同步（Lark ⇄ harness chat） | imserver | 迁移 |
| 命令树（core/ai/duty/msg）+ REST/MCP/TUI 多源调用 | botserver | 迁移 |
| `/命令` 解析执行（`/` 前缀） | botserver | 迁移 |
| 自定义命令（`.harness/commands/` 透传 + meta.yaml） | botserver | 迁移 |
| Lark WS/webhook 事件、卡片回调、流式卡片、@提及 | botserver（应用#1）+ imserver（应用#2） | 迁移 |
| Agent 编排（http/eino 引擎、会话记忆、run 取消） | llmserver | 迁移 |
| OpenAI 兼容 `/v1/chat/completions` | llmserver | 新增（参考 opsassist） |
| 资源管理（Agent/Skill/MCP/KB/Module/Secret，MySQL/Bitable） | llmserver（扩展 CRUD + Prompt/Model + 双后端） | 迁移+扩展 |
| 值班/工单系统（duty/oncall/open/close/hand/invite，MySQL/Bitable） | botserver | 迁移+接口化 |
| MCP 命令注册（cobrax MCPServer） | botserver（命令）+ llmserver（资源） | 迁移 |
| Clientset（跨服务 typed client + fake） | internal/pkg/clientset | 新增+复用模式 |
| 指标埋点、OTel | 三服务 | 迁移 |
