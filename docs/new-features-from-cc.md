# oai-chat-apiserver 从 cc-connect 迁移的新特性 — 功能说明与体验方法

> 本文档说明本次整合从 `cc-connect` 迁移进来的设计，以及**每一项怎么亲手验证**。
> 整合方案原文见 `/Users/colin/.claude/plans/cmd-oai-chat-apiserver-users-colin-workspac-jiggly-frost.md`。

## 0. 迁移范围与原则

| 原则 | 含义 |
|---|---|
| 保留 harness 架构 | 仍是 Clean Architecture（handler → biz → store）+ Wire 注入；**不引入** cc-connect 的 `Engine`/插件内核 |
| 只面向飞书 | **不做**多平台抽象；`im.Platform`、`im/registry.go`、`im/card/`、`im/lark/platform.go` 一律不引入，`pkg/larkcard` 不搬家 |
| 选择性移植 | 只搬"设计"，不搬"框架"；每一处都落到仓库既有的包与约定里 |
| 白送的边界才留 | 入站复用已有的 `im.Event`，出站复用 `stream.Sink`——**零新增适配层**，将来接第二个平台时改动局限在 sink 实现 |
| 出厂安全 | 让 chat 能驱动本机进程的那一项（`agents.cli.enabled`）**出厂关闭**，且与宽松鉴权叠加时服务拒绝启动 |

**一个字都没动的资产**：`pkg/larkcard/rich.go`（692 行 markdown 净化 / 表格切分 / 28KB 压缩，飞书体验的核心）、`pkg/larkcard/card.go`·`render.go`、`pkg/runtime/responder.go` 的接口签名、`pkg/command/**` 既有命令、`pkg/clientset/**`、`duty/**`、`handler/auth.go`、`internal/chat/biz/v1/auth/**`、`store/**`、`model/**`。

### 迁移清单总览

| # | 特性 | 主要落点 | 体验入口 |
|---|---|---|---|
| 1 | 配置骨架（复现现状的默认值） | `pkg/options/chat_options.go` | §1 |
| 2 | 会话持久化 + generation 忙锁 + 排队 | `internal/chat/pkg/session/` | §2 |
| 3 | 流式原语：单点 seq + 双阈值节流 + 失败降级 | `internal/chat/pkg/stream/` | §3 |
| 4 | 9 级入站漏斗 + 审批文本短路 + 队列上限 + 每级指标 | `internal/chat/biz/v1/bot/funnel.go` | §4 |
| 5 | 共享 CLI Agent 运行时 + `harness code --stream` | `pkg/agentcli/`、`internal/harness/cmd/code/` | §5 |
| 6 | Agent 后端端口化 | `internal/chat/pkg/agent/`(+`/llm`) | §6 |
| 7 | 本机 CLI Agent 作为第二后端 + `/new` `/switch` `/dir` | `internal/chat/pkg/agent/cli/`、`pkg/command/ai/` | §7 |
| 8 | i18n / RBAC / `/sessions` `/doctor` / instance lock | `pkg/i18n`、`pkg/command/core/`、`cmd/oai-chat-apiserver/app/` | §8 |

---

## 1. 配置骨架：`chat.*`（复现现状的默认值）

**是什么**：新增 `ChatOptions`，与 `LarkOptions`/`AgentOptions` 平级，一个嵌套块管住会话生命周期、流式、进度、去重、角色、Agent 后端、i18n 七个方面。

**关键性质**：**每个字段的默认值都等于"这个块存在之前的行为"**。因此没有 `chat:` 块的 YAML 与改动前启动逐字段一致——不需要一次配置迁移。

| 字段 | 默认 | cc-connect 出处 |
|---|---|---|
| `session.idle-timeout` | 15m | `workspaceIdleTimeoutMins` |
| `session.event-idle-timeout` | 2h | `defaultEventIdleTimeout` |
| `session.close-timeout` | 150s | `closeTimeout` |
| `session.busy-stale-lock-max-held` | 2m | `busyStaleLockMaxHeld` |
| `session.max-queued-messages` | 5 | `defaultMaxQueuedMessages` |
| `session.turn-timeout` | 5m | 取代原先硬编码的 `aiTurnTimeout` |
| `session.data-dir` | `""`（用 `WithDirInHome`） | cc-connect `DataDir` |
| `streaming.{interval,min-delta-chars,max-chars}` | 1500ms / 30 / 2000 | `streamPreview` |
| `streaming.{print-frequency-ms,print-step,print-strategy}` | 50 / 2 / `fast` | 原先硬编码在 `streaming_card.go` |
| `progress.{style,max-entries,interval}` | `card` / 10 / 250ms | `progressStyle` + `maxEntries` |
| `dedup.{enabled,ttl-sec,max-entries}` | true / 300 / 4096 | 去重 TTL + 有界容量 |
| `agents.default-backend` | `llm` | — |
| `agents.cli.enabled` | **false** | CLI Agent 的完整安全面（见 §7） |
| `i18n.language` | `zh` | `zh \| zh-TW \| en` |

### 体验方法

**(a) 看默认值是否真的"复现现状"**——不需要起服务：

```bash
go test -v -run 'TestChatOptions' ./pkg/options/...
```

关键用例：`TestChatOptionsDefaults`（空配置产出的值与今天行为逐字段一致）、`TestChatOptionsYAMLDecode`、`TestChatOptionsDefaultsValidate`（默认值必须能过校验）、`TestChatOptionsCLIEnabledRequiresWorkspaceRoot`（CLI 后端开启时必须有 `workspace-root`）。

**(b) 用 dev 配置起一次服务**：`configs/oai-chat-apiserver.dev.yaml` 里这一整块**是注释掉的**，注释本身写明了"取消注释一行就是改一个值，删掉就是撤销"。把对应行取消注释后再启动：

```bash
go build ./cmd/oai-chat-apiserver/...
./oai-chat-apiserver --config configs/oai-chat-apiserver.dev.yaml
```

> ⚠️ **绝不**把线上配置 `~/.harness/oai-chat-apiserver.yaml` 的内容打印出来（含 Lark app-secret、MySQL 密码、JWT key、LLM API key）。需要核对某个键时用 `grep -n '^\s*<key>' ~/.harness/oai-chat-apiserver.yaml` 取行号与键名，不要 `cat`。

同样的键也可用 `--chat.session.idle-timeout=10m` 这类 flag 覆盖。

---

## 2. 会话持久化 + generation 忙锁 + 排队

**是什么**：会话状态从 `botBiz` 的 5 个内存 map 里搬出来，成为 `pkg/session` 的 `Session`，落成**磁盘快照**；每个会话带一把**带 generation 的忙锁**，第二次提交进入队列而不是并发跑。

**三个设计要点**：

1. **磁盘快照**（照搬 cc-connect）：`<data-dir>/chat/sessions/<sanitized-key>.json`。写是"临时文件 + `os.Rename`"原子替换；读容忍缺失与**损坏**（损坏则丢弃重建，不阻断启动）。快照只存 **agent 绑定 + workspace + resume id + mode + 活跃时间**；对话历史一律归 agent——边界写死，分歧因此**可检测**而非可能发生。
2. **generation 忙锁**：`TryLock(holder) (gen, ok)` / `Unlock(gen)`，**gen 不匹配则 no-op**。这是 cc-connect 最值得抄的一处并发设计：卡死的 turn 被 `BreakStale` 抢锁、用户重发、随后**原 turn 的 goroutine 终于跑完并调 `Unlock`**——只传 `bool` 就会误释放"重试"的锁，两个 turn 并发写同一张卡。
3. **锁不持久化**（锁必须随进程消失）。重启后 `RecoverAfterRestart` 扫一遍 `backend=="cli"` 的会话，把进程已不存在的标为已结束。

> ⚠️ **现状（第二轮开工前核实）**：上面第 2、3 点里的两个函数——`Lock.BreakStale`
> （`pkg/session/lock.go:95`）与 `Manager.RecoverAfterRestart`（`pkg/session/manager.go:224`）——
> **目前都没有任何生产调用者**。它们各自的单测通过（`TestBreakStaleAfterMaxHeld`、
> `TestRecoverAfterRestartFlagsCLISessions`），但服务运行时从不调用它们，因此：
>
> - 重启后**不会有**任何"上一个会话已结束、请 `/new`"的提示送达用户；
> - `session.busy-stale-lock-max-held` 虽然被 `providers.go:203` 一路传进 Manager，
>   但因为没人调 `BreakStale`，这个配置项**当前完全没有效果**。一次卡死（turn 阻塞超过所有
>   超时，不是 panic——panic 由 `defer s.lock.Release(gen)` 兜住）会让该会话永久拒绝后续每条消息。
>
> 这是**接线缺失，不是实现缺失**。修在第二轮 Phase 3（见 `docs/` 对应的整合方案）。

### 体验方法

**(a) 单测**（忙锁部分建议带 `-race`）：

```bash
go test -race -v -run 'TestTryLock|TestUnlockWrongGeneration|TestBreakStale|TestForceUnlock|TestLockConcurrentAcquire|TestLockNotPersisted' ./internal/chat/pkg/session/...
go test -v      -run 'TestStateRoundTrip|TestCorruptSnapshot|TestLoadMissingSnapshot|TestDeleteIsIdempotent|TestFileName' ./internal/chat/pkg/session/...
go test -v      -run 'TestSessionSubmitSecondMessageQueues|TestConcurrentSubmitsRunTurnsSerially|TestSubmitReleasesLockOnPanic|TestSubmitRejectsWhenClosed|TestReapClosesIdleSessionsOnly|TestRecoverAfterRestartFlagsCLISessions' ./internal/chat/pkg/session/...
```

`TestConcurrentSubmitsRunTurnsSerially` 是这把锁真正要证明的事：并发提交**串行**执行，不会两个 turn 同时跑。

**(b) 看快照文件真的落在盘上**：起一次服务并发一条消息，然后：

```bash
ls -l ~/.harness/chat/sessions/
```

用一个不存在的 key 或改成非法 JSON 再重启，服务应**正常启动**并把该会话当新会话处理（`TestCorruptSnapshotIsDiscarded`）。

**(c) 手工验证 G10 修复**（"连发两条看到红卡"→"排队中"）：飞书里对同一会话**连发两条**消息。第二条应提示"排队中"，**不是**一张变红的卡。相关用例：`TestRunAIQueuesSecondMessage`、`TestRunAITurnThrottlesCardWrites`。

---

## 3. 流式原语：单点 `Sequence` + 双阈值节流 + 失败降级

**是什么**：把 `seq` 从 `runAI` 的局部变量收归 `stream.Sequence` 单点持有；按 cc-connect `core/streaming.go` 移植**双阈值节流**；任一 sink 更新失败即**降级**而不是无声丢内容。

**为什么必须有单点 `Sequence`**：cardkit 拒绝非单调 sequence，而**失败是静默的**——用户看到的是一张不再更新的陈旧卡片，日志里什么都没有。原实现里 `seq` 是局部变量、answer/reasoning/progress 三条 lane 共用、还与 TUI 镜像并行发生。现在 `Preview` 独占 `Sequence` 与三个 buffer，所有 sink 调用在临界区内串行化。

**双阈值**：flush 需**同时**满足 `interval` 已过 **且** 新增 ≥ `minDeltaChars`。默认沿用 cc-connect：1500ms / 30 字符 / 预览上限 2000 字符。飞书有原生打字机效果（`print_frequency_ms=50`），可用 `streaming.enabled: false` 或调参旁路。

**降级**：`UpdateText` 失败 → 该 sink 置 degraded，后续只写最终态；飞书流式卡失败时退化为一次性写全文，**绝不丢答案**。

**结构性护栏**：`UpdateCard*Text` 接受 `*stream.Sequence` 而非 `int`，使 `CloseStreamingCard(ctx, cardID, card, seq+1)` 这类手写算术**编译不过**——把"靠 code review 记得别乱加"变成"编译器不答应"。

### 体验方法

**(a) 单测**，seq 那条务必带 `-race`（100 个 goroutine 并发 Next）：

```bash
go test -race -v -run 'TestSequence' ./internal/chat/pkg/stream/...
go test -v      -run 'TestDualThreshold|TestThrottleDisabled|TestLanesThrottleIndependently|TestSetProgressShrinking|TestMaxChars' ./internal/chat/pkg/stream/...
go test -v      -run 'TestDegrade|TestFinishAfterDegrade|TestFinishFlushesPending|TestFreeze|TestNilSink|TestPreviewPublishesNothingWhenNoLaneChanged' ./internal/chat/pkg/stream/...
```

**(b) 手工看节流真的生效**：配 `streaming.interval: 5s`，飞书上问一个会输出长答案的问题。答案应**成块**更新（每 5 秒一次），而不是一个字一个字跳。再把它改回 1500ms 对比。

**(c) 手工看降级不丢答案**：临时把 sink 指向一个必然失败的更新路径（或在测试里看 `TestDegradeStopsPublishingAndKeepsText`），最终答案仍应以完整文本送达。

---

## 4. 9 级入站漏斗 + 审批文本短路 + 队列上限 + 每级指标

**是什么**：`biz/v1/bot/funnel.go` 把入站消息的处理整理成一条**优先级阶梯**（纯函数，可单测）：

```
0 GUARD           载荷不完整            → drop（绝不 panic）
1 RECALL          撤回消息              → forgetMessage(msgID)
2 DEDUP/STALENESS 重复 eventID / 时间戳过旧 → drop
3 ALLOWLIST       来源 / 群聊 / 仅群聊   → 静默 drop
4 MEMBER CHANGE   机器人被拉入 / 移出    → ensureSession / closeSession
5 ★ PENDING PERM  有未决审批 && 纯文本 && 不以 "/" 开头 → 完成审批并 return
6 CARD ACTION     卡片回调 → 前缀路由（既有逻辑不变）
7 SLASH COMMAND   以 "/" 开头 → 命令树 Execute
8 PROMPT          shouldRouteToAI || IsP2P → 队列深度检查 → turn
```

**三个承重约束**（改这个文件前必须看懂）：

- **第 5 步的 `/` 守卫是承重的。** 谓词是 `isText && !strings.HasPrefix(text, "/")`，且**仅在确有未决审批时**评估。否则用户在审批挂起时输入 `/stop`，会被当成字面回答 "stop" 写进 CLI 的 stdin。这是它必须排在**第 7 步之上**的唯一理由；也必须排在**第 8 步之上**——一条裸文本恰好就是 CLI 正阻塞等待的答案，路由成新 turn 会把旧 turn 永久卡死。
- **`shouldRouteToAI` 降级为叶子谓词**，不再是闸门。函数体不变，只在第 8 步被查询。200+ 命令不受影响，因为它们永远走不到第 8 步。
- **每一处 drop 都要计数，不能静默 return。** 每个终态分支发 `metrics.M.RecordFunnelStep(ctx, step, outcome)`，计数器 `opsassist_inbound_funnel_steps_total` 带 `step`/`outcome` 标签。"机器人不理我"从此是可查询的直方图。**每个分支一次调用，是整个整合里性价比最高的可观测性投入。**

**队列深度**在第 8 步强制（`max-queued-messages`，默认 5）。注意它与忙锁**语义不同**：忙锁决定"这轮现在跑不跑"，队列深度决定"这轮收不收"。

### 体验方法

**(a) 单测**——漏斗本身是纯函数，这是最容易看清的一层：

```bash
go test -v -run 'TestFunnelGuard|TestRecallShortCircuits|TestStaleMessageDropped|TestStaleBoundDisabled' ./internal/chat/biz/v1/bot/...
go test -v -run 'TestAllowlistBlocks|TestGroupOnlyDropsP2P|TestAllowlistDoesNotBlockCommands' ./internal/chat/biz/v1/bot/...
go test -v -run 'TestPendingPermission|TestApprovalWordIsNotGuessed|TestQuestionKindTakesFreeText' ./internal/chat/biz/v1/bot/...
go test -v -run 'TestUnaddressedGroupMessage|TestMentionedGroupMessage|TestP2PIsAlwaysAnswered|TestUndecodableBody' ./internal/chat/biz/v1/bot/...
```

其中 `TestPendingPermissionDoesNotEatSlashCommand` 是**承重用例**，`TestApprovalWordIsNotGuessed` 保证"允许/是"是被理解的两个词而不是模糊猜的。

**(b) 去重**：

```bash
go test -v -run 'TestDuplicateDropped' ./internal/chat/handler/...
```

**(c) 手工验证审批文本短路（G5 修复）**——这是本次最直观的一处体验改善：

1. 飞书里让 agent 做一次需要审批的操作（如写文件），弹出审批卡。
2. **不点按钮**，直接回一条文本"允许"。工具必须真的执行、会话继续。
3. 再触发一次审批，这次挂起时输入 `/help`：帮助**正常渲染**，且审批**仍未决**（不被当成答案吃掉）。

**(d) 看漏斗指标**：计数器在 `internal/chat/pkg/metrics`，名称 `opsassist_inbound_funnel_steps_total`，按 `step`/`outcome` 打标签。能否在 `/metrics` 上看到取决于部署的 OTel 导出配置；本地可看 `metrics.M` 是否被初始化。

---

## 5. 共享 CLI Agent 运行时 + `harness code --stream`

**是什么**：`pkg/agentcli` 是 **CLI 与 chat 共享**的本地 CLI Agent 运行时——起进程、解 stream-json 事件、暴露 `<-chan Event`，**零渲染依赖**。

**为什么放在 `internal/pkg/`**：仓库已有一条验证过的先例——`pkg/wshub` 是两棵树唯一共享的包，且两棵树目前互不引用。新共享包必须挂在 `internal/pkg/` 下，不能挂在任一服务树下。

**它统一了三份重复实现**（这是"清理"而不只是"新增"）：

| 原位置 | 合并进 `agentcli` |
|---|---|
| `cmd/ai/prd/run.go` 的 `parseSessionID` | `codec.SessionID(line)` |
| `cmd/ai/prd/run.go` 的 `parseUsage` | `codec.Usage(line)` |
| `cmd/ai/prd/run.go` 的 `parseStreamLine` | `codec.Decode(line) ([]Event, error)` |
| `review/review.go` 的 `reconstructResult` | `codec.FinalText(events)` |

**顺手修掉的三个既有问题**：

| 问题 | 修法 |
|---|---|
| 子进程**默认跳过权限**（原 `--dangerously-skip-permissions`） | 默认改为 `--permission-prompt-tool stdio`（可交互审批）；skip 降级为显式 opt-in。**在"飞书群里能驱动本机进程"之后，旧的默认值是不可接受的** |
| 完成信号靠魔法字符串 `<harness-done/>` 子串匹配 | 改用 `type=="result"` 事件（`TestFinalTextPrefersResultEvent`） |
| scanner 行上限 1MB，一条大 `tool_result`（读大文件、`kubectl get -o json`）即 `ErrTooLong` 杀掉会话 | 统一 `MaxLineBytes = 8<<20`（`TestDecodeLargeToolResult`） |

### 体验方法

**(a) 单测**：

```bash
go test -v -run 'TestDecode|TestFinalText|TestLineOverTheLimit|TestDefaultMaxLineBytes|TestOnLineSeesEveryLine' ./pkg/agentcli/...
go test -v -run 'TestDefaultPermissionModeIsStdio|TestSkipPermissionModeIsExplicit|TestArgsCarryTheSessionOptions' ./pkg/agentcli/...
go test -v -run 'TestRedactArgs|TestRedactEnv' ./pkg/agentcli/...
go test -v -run 'TestWorkspace' ./pkg/agentcli/...
go test -v -run 'TestRunStreamsEvents|TestRunAnswersAPermissionRequest|TestRunCancelsAWedgedAgent|TestRunReportsAFailure|TestRespondPermissionNeedsARunningAgent' ./pkg/agentcli/...
go test -v -run 'TestAgentCLIImportsNothingInternal' ./pkg/agentcli/...
```

最后一条是 **R12 边界守卫**：静态扫描 `pkg/agentcli` 的所有源文件，一旦有人 import `internal/chat/**` 或 `internal/harness/**` 就失败。它防的是"共享包被塞进渲染或服务端类型"这类一旦发生就迅速失控的耦合。

**(b) 命令行体验——`harness code` 现在有三档**：

```bash
harness code                 # 现状档：Agent SDK + Bubble Tea TUI（行为不变）
harness code --native        # 现状档：exec claude，继承终端（行为不变）
harness code --stream "解释这个仓库的目录结构"   # ★ 新增档：harness 托管会话
```

`--stream` 档的相关 flag：

| Flag | 说明 |
|---|---|
| `--resume <session-id>` | 续上一次受管会话（上次运行结束时打印的 ID） |
| `--model` | 覆盖模型 |
| `--permission-mode` | `stdio`（默认，逐次询问）或 `skip`（从不询问） |
| `--workdir` | agent 运行的目录（默认当前目录） |
| `--log <path>` | 把原始 stream-json 抄本写到文件（排查用） |
| `--allowed-tools` / `--disallowed-tools` | 收窄 agent 可用的工具 |
| `--timeout` | 单次运行的时间上限 |

**最有价值的体验点是审批默认值变了**：跑一次需要写文件的操作，确认**默认走交互审批**（终端会问你），而不是像以前那样默默跳过。

```bash
go test -v -run 'TestCodeCommandWiresTheSupervisedTier|TestCodeCommandIsNotAnMCPTool|TestPromptFromArgs' ./internal/harness/cmd/code/...
```

`TestCodeCommandIsNotAnMCPTool` 守的是仓库既有约定：**任何"起子进程并跑到结束"的命令必须**在 `Annotations` 里加 `cobrax.AnnotationMCPTool: "false"`，否则会被 `harness mcp` 当成同步工具暴露、阻塞客户端且无人能应答。

**(c) 回归既有命令**：`harness prd run` 与 `harness review` 已改为调用 `agentcli`。它们现在需要**显式**传 skip 才能保持原有的无人值守行为——这是有意的方向性变更（更安全），需要单独确认：

```bash
go test -v -run 'TestPrd|TestReview' ./internal/harness/...
```

---

## 6. Agent 后端端口化

**是什么**：`internal/chat/pkg/agent` 定义 `Agent`/`AgentSession` 端口，`BackendLLM = "llm"`、`BackendCLI = "cli"` 两个实现，一个 `Registry`（`Get`/`Fallback`/`Names`/`CloseSession`）与 `ResolveBackend` 负责"这条会话该用谁"。原 `biz/v1/bot` 里对 agent 的直接调用收进 `agent/llm`（**纯重构，行为不变**）。

**一处体验修复**：agent 返回 `ErrConversationBusy` 时，原来用户看到一张**变红的卡**；现在映射为"排队中"。这是 G10 在端口层的落点。

**可选能力接口 `DirScope`**：backend 若实现 `AllowedRoots() []string`，就能回答"我的 turn 允许在哪些目录里跑"。**由配置决定、由 backend 报告、由调用方来问**——`/dir` 不假设自己手里是哪个 backend，而是问它会不会答。

### 体验方法

```bash
go test -v -run 'TestResolveBackend|TestRegistryGetAndFallback|TestBackendNamesAgreeAcrossPackages' ./internal/chat/pkg/agent/...
go test -v -run 'TestTranslateEvent|TestAgentAskStream|TestRespondPermissionDelegates|TestStopDelegates|TestAgentCloseIsIdempotent' ./internal/chat/pkg/agent/llm/...
```

`TestAgentAskStreamBusyMapsToQueued` 是"红卡变排队中"的回归用例。

**手工等价性检查**：飞书里跑一轮 `/askai`，与改动前的表现应**逐字一致**（这一层是纯重构）。

---

## 7. 本机 CLI Agent 作为第二后端（以及 `/new` `/switch` `/dir`）

**是什么**：`internal/chat/pkg/agent/cli` 把 `agentcli.Runner` 包成 `AgentSession`——**薄适配**，不含任何 stream-json 解析（解析只有一份，在 `agentcli/codec.go`）。于是飞书里可以有一个**跑在本机的 claude 会话**。

**每会话独立 workspace**：workspace 路径为 `<workspace-root>/<session-key-hash>/`，通过 `agentcli.Options.WorkDir` 传入。互不干扰，且**逃逸被拒绝**。

**两层 confinement**（这是本特性安全的骨架）：

1. 命令层用**与 backend 相同的** `agentcli.ResolveDir` 解析路径——一个"长得像"backend 检查的检查，就是会在这里放行、在用户被告知成功之后失败的东西。
2. backend 在接受 `WorkDir` 时**再按自己的 `AllowedRoots()` 查一遍**——因为这个值可能来自配置变更之前写下的快照。

**新增命令**（全部 `x-admin-only`）：

| 命令 | 作用 |
|---|---|
| `/new [--backend llm|cli]` | 新建对话（清上下文、换后端） |
| `/switch <backend>` | 切换后端；切到 CLI 时**丢弃外来的 resume id**（`TestSwitchKeepsTheContextAndDropsTheForeignResumeID`） |
| `/dir [path]`（别名 `/cd` `/workdir`） | 查看/指定本对话的工作目录；`--default` 回到会话自带目录；`--default` 与路径**同时给出会被拒绝**（否则用户以为路径生效了） |
| `/sessions` | 本机会话概况（**仅私聊**） |
| `/doctor` | 服务自检（**仅私聊**，见 §8） |

`/new` 与 `/switch` **保留 `WorkDir`**（与 `Mode` 同理）：用户把对话指向一个 checkout 之后说 `/new`，要的是"在那个 checkout 里的新对话"，不是悄悄搬回一个空目录；要丢掉它请用 `/dir --default`。

### 体验方法

**(a) 单测**：

```bash
go test -v -run 'TestCLISession|TestCLIAgent' ./internal/chat/pkg/agent/cli/...
go test -v -run 'TestAllowedRoots|TestResolveDir|TestWithin' ./pkg/agentcli/...
go test -v -run 'TestDir|TestNew|TestSwitch' ./internal/chat/pkg/command/ai/...
go test -v -run 'TestUnregisteredBackend|TestValidateRejectsUnknownBackendName|TestBindingCommandsAreAdminOnly' ./internal/chat/pkg/command/ai/...
go test -v -run 'TestSessions' ./internal/chat/pkg/command/ai/...
go test -v -run 'TestRequiresAdmin|TestRequiresSRERole|TestUnannotatedCommandIsAllowed|TestCommandTreeRegistersBindingCommands' ./internal/chat/pkg/command/...
```

**(b) 在 dev 配置里打开 CLI 后端**——这是唯一能让 chat 驱动本机进程的开关，出厂关闭：

```yaml
chat:
  agents:
    cli:
      enabled: true
      max-sessions: 4
      workspace-root: "/tmp/harness-workspaces"   # enabled 为 true 时必填，绝对路径
      allowed-dirs: ["/data/code"]               # 可选：再放开几个已存在的目录
      permission-mode: stdio
```

⚠️ **同时必须满足**：`auth.anonymous-auth: false` 且 `auth.authorization-mode` 不是 `AlwaysAllow`。否则服务**拒绝启动**——`agents.cli.enabled` + 宽松鉴权叠加，等于配置层面的远程代码执行。相关用例：

```bash
go test -v -run 'TestCLIBackendRefusedUnderPermissiveAuth|TestConfigCarriesChatOptions|TestDefaultServerOptionsHaveNoChatErrors' ./cmd/oai-chat-apiserver/app/...
```

**(c) 手工端到端**：

1. `/new --backend=cli` → 会话切到本机 backend。
2. 提问"看看当前目录有什么文件" → 在飞书完成一次**工具审批**，看到文件列表。
3. `/dir` → 报告本对话的工作目录（会话自带）与可用根目录；`/dir /data/code/harness` 指向一个已存在的仓库；`/dir --default` 回去。
4. `/dir /tmp`（越界）→ 被拒绝，且**快照未被写入**（对话仍指向原处）。
5. 等 `idle-timeout`（默认 15m，测试时可调小）后 `ps` 确认**无孤儿进程**。
6. 确认 workspace 在 `workspace-root` 下是**独立子目录**。

**(d) 单副本约束**：CLI 后端**仅支持单副本**——CLI 进程有本机亲和性，第二副本无法接手。**设计上**滚动重启会留下已结束的会话提示（`RecoverAfterRestart` 标记 + 建议 `/new`），但该提示**目前不会发出**——`RecoverAfterRestart` 尚无调用者，见 §3 的现状说明。这一点文档明确写出来，不假装支持。

---

## 8. i18n / RBAC / `/sessions` `/doctor` / instance lock

### 8.1 i18n

**设计**：**源字符串就是 key**（中文）。因此**未翻译的字符串按原文发出**——这是它"纯粹增量"的原因：没人翻译的字符串照原样工作，目录可以一条一条加，不需要先做一次全量清扫再让功能可用。

`Translator` 是**值**，绝不是包级全局。`zh-TW` 目前无条目、回退到 `zh`（繁体读者会觉得有些地方怪但可读，这正是回退链存在的理由）。

**体验方法**：

```bash
go test -v -run 'TestI18nFallbackChain|TestNilTranslatorRendersTheSource|TestArgumentsAreOnlyAppliedWhenGiven|TestParseLanguage|TestEveryTranslatedCallHasAnEntry' ./internal/chat/pkg/i18n/...
```

`TestEveryTranslatedCallHasAnEntry` 守反方向：调用点一旦要翻译，条目必须存在。手工体验：`chat.i18n.language: en` 后发 `/doctor`，然后换成 `zh` 对比。

> **诚实的覆盖范围**：目前只有 CLI-agent 这一批字符串（`/new`、`/switch`、`/dir`、`/sessions`、`/doctor`）有英文条目；**这几个命令自身的 help 文本**、以及服务其余 200+ 命令的字符串仍按源语言发出。这是刻意的，不是遗漏。

### 8.2 RBAC

`roles.admin-user-ids` 是 `lark.sre-user-ids` 的**超集**（取并集，不是替换），因此现有部署的权限不变。新注解 `x-admin-only` 与 `x-sre-only` 并存，闸门在 `/new`、`/switch`、`/dir`、`/sessions`、`/doctor` 上。

> **已被取代（2026-10-08）**：两个配置键都删了，名单改为 `chat.setting` 的两行
> （`harness-sre-user-id` / `harness-admin-user-id`，值为 user_id 的 JSON 数组），
> 由 `internal/chat/pkg/roleset` 每分钟重读。「admin 是 SRE 的超集」这条**不变**，
> 变的是它从哪读。见 `docs/design/console-platform.md` 第 3 节。

```bash
go test -v -run 'TestRequiresAdmin|TestRequiresSRERole|TestAdminAndSREBothAnnotated|TestUnannotatedCommandIsAllowed' ./internal/chat/pkg/command/...
```

### 8.3 `/doctor`

一条命令回答"这个部署现在是什么状态、哪里需要人管"：会话管理是否启用、会话目录、单轮上限、注册了哪些 Agent 后端、流式与去重参数、SRE/管理员人数、入站限制（来源/群聊白名单）、agent 与数据库是否配置、DNS 白名单是否加载。会**主动标出危险组合**，例如：

- 已启用 cli 后端但管理员名单为空 → 没人能切过去；
- 管理员名单为空 → `/new` `/switch` `/sessions` `/doctor` 无人可用；
- 已启用 cli 后端且未设来源/群聊白名单 → 任何能私聊机器人的人都能驱动本机 agent（命令本身仍限管理员）；
- 已启用 cli 后端但 `anonymous-auth` / `AlwaysAllow` 仍开着 → 服务本该拒绝启动。

**体验方法**：

```bash
go test -v -run 'TestDoctor' ./internal/chat/pkg/command/core/...
```

手工：私聊里发 `/doctor`；再把它放到群里发，应**拒绝**并说明"只能在私聊中使用：它报告的是机器人所在主机与部署的配置"（`TestDoctorRefusesOutsideAPrivateChat`）。`/sessions` 同理（`TestSessionsRefusesInGroupChats`），且**不点名其它会话**（`TestSessionsCountsWithoutNamingOtherConversations`）。

### 8.4 instance lock

flock + PID（移植 cc-connect `instance_lock.go`）：同一个 `data-dir` 上只允许一个 chat 实例，防止两个进程抢同一批磁盘快照。

```bash
go test -v -run 'TestInstanceLock' ./cmd/oai-chat-apiserver/app/...
```

`TestInstanceLockIsHeldAgainstAnotherProcess` 是真正跨进程的用例。

### 8.5 死代码清理

删除 `im.StreamHandle` / `im.StreamOptions` 这对死抽象（bot 路径零引用），以及 §5 里三份重复的解析函数与 `<harness-done/>` 魔法字符串。

```bash
go test -v -run 'TestNoDeadStreamTypes' ./internal/chat/im/...
go test -v -run 'TestBotKeepsNoConversationPreferences|TestPreferencesDoNotCreateConversationsOnRead|TestReasoningPreferenceSurvivesANewBot|TestAgentSelectionSurvivesANewBot' ./internal/chat/biz/v1/bot/...
```

后两条守的是"5 个内存 map 已迁出 `botBiz`"这件事的另一面：偏好（reasoning / agent 选择）现在活在该活的地方，跨实例可恢复，而**读偏好不会顺手创建会话**。

---

## 9. 一次跑完的回归命令

```bash
# 构建与静态检查
make build
make format
go vet ./internal/chat/... ./pkg/agentcli/... ./internal/harness/prd/... ./internal/harness/review/... ./internal/harness/cmd/code/...
# 注：本次核对过的三棵树 vet 干净。internal/harness/cmd/sysload 有 3 处**改动前就存在**的
# vet 报告（格式串参数类型不匹配 / 非常量格式串 / 不可达代码），未在本次范围内，故不列入上面这条。
go generate ./internal/chat/...   # 改过 Wire 或 tpl 后的第一步

# 新增部分的单测（禁止 go test ./...，必须点名 -run 与包）
go test -v    -run 'TestChatOptions'   ./pkg/options/...
go test -race -v -run 'TestTryLock|TestStateRoundTrip|TestCorruptSnapshot|TestConcurrentSubmits' ./internal/chat/pkg/session/...
go test -race -v -run 'TestSequence|TestDualThreshold|TestDegrade' ./internal/chat/pkg/stream/...
go test -v    -run 'TestFunnel|TestPendingPermission|TestAllowlist|TestStale|TestRecall' ./internal/chat/biz/v1/bot/...
go test -v    -run 'TestDecode|TestFinalText|TestWorkspace|TestRedactArgs|TestDefaultPermissionMode|TestAgentCLIImportsNothingInternal' ./pkg/agentcli/...
go test -v    -run 'TestTranslate|TestAgentAskStream|TestResolveBackend' ./internal/chat/pkg/agent/...
go test -v    -run 'TestCLISession|TestCLIAgent' ./internal/chat/pkg/agent/cli/...
go test -v    -run 'TestDir|TestNew|TestSwitch|TestSessions' ./internal/chat/pkg/command/ai/...
go test -v    -run 'TestDoctor' ./internal/chat/pkg/command/core/...
go test -v    -run 'TestI18n' ./internal/chat/pkg/i18n/...
go test -v    -run 'TestRequiresAdmin|TestRequiresSRERole|TestAdminAndSREBothAnnotated' ./internal/chat/pkg/command
go test -v    -run 'TestInstanceLock|TestCLIBackendRefusedUnderPermissiveAuth' ./cmd/oai-chat-apiserver/app/...
go test -v    -run 'TestCodeCommand|TestPromptFromArgs' ./internal/harness/cmd/code/...
```

**手工端到端——飞书侧**（`im-backend: lark`、`event-mode: websocket`、`agent.endpoint` 指向本地 agent）：

1. P2P 发普通问题 → 流式卡出现 → 推理面板可展开 → 工具步骤更新 → 答案流式增长 → 卡片变绿、footer 显示耗时/步数。
2. 点"⏹ 停止生成" → 卡片变红、footer 显示`你停止了本次运行`（2026-09-28 起写明是谁停的，不再是与失败共用的`已停止`），agent 侧 run 终止。
3. **连发两条** → 第二条提示"排队中"而非红卡。
4. 触发需审批的工具 → **点按钮**和**回文本"允许"**两种方式都要能续跑。
5. 审批挂起时输入 `/help` → 帮助正常渲染，审批**仍未决**。
6. `/askai`、`/help`、`/new`、`/switch`、`/dir`、`/sessions`、`/doctor` → 命令与卡片渲染正常。
7. ~~重启 chat → 此前活跃的 CLI 会话被标为已结束并给出 `/new` 提示。~~ **本步当前跑不过**：`RecoverAfterRestart` 没有调用者，提示不会发出（见 §3 现状说明）。留作第二轮 Phase 3 的验收步骤，不要在它修好之前把本步当作已通过。
8. `harness chat` TUI 连 `GET /v1/ws` → 与飞书**同时**看到同一条流（验证两个 sink 并行、seq 不乱）。
9. 群里 @机器人 才触发，未 @ 不触发。
10. 打开 CLI 后端：`/new --backend=cli` → 让 agent 列目录并完成一次审批；`idle-timeout` 后 `ps` 确认无孤儿进程。

**手工端到端——CLI 侧**：

11. `harness code` / `harness code --native` → 与改动前一致。
12. `harness code --stream` → 事件流式渲染；触发一次需审批的工具，确认**默认走交互审批**。
13. `harness prd run` / `harness review` → 行为一致（若走无人值守流水线，需显式传 skip，见 §5）。
14. `harness mcp` 的工单列表里**不应出现** `code --stream`。

---

## 10. 尚未完成 / 有意不做（诚实清单）

| 项 | 状态 |
|---|---|
| `wsSink` 统一扇出 | **未做**。`CommandOutputPayload.Kind` 已经承载 answer/reasoning/progress 三条 lane，方案里新加的帧类型因此是多余的；而把 TUI 镜像折进 `Preview` 会把"累积文本"发到 `appendChunk` 期待的"增量"位置上——那是 TUI 线协议变更，且当前**没有活的 TUI 可以验证** |
| `TestFunnelStepCounted` | **未做**。验证一个 OTel 计数器需要新的手动 reader 写法，还要把包级 `metrics.M` 换成可注入的管道；性价比不足以现在做。漏斗的**分支行为**已被其它用例覆盖 |
| ristretto 去重的**同步性** | `isDuplicate` 的注释说"并发相同 eventID 不会都被处理"，但 ristretto 的写入是**异步准入**的，缓冲窗口内的两次投递可能都被视为新的。测试**记录**而非断言这一点（Lark 重试相隔数秒，够不到那个窗口；改成同步会把 cache 的开销加到每一条入站事件上）。**需要一个决定**：是否在写入后加一次 `Wait()` |
| daemon 化（systemd/launchd + 日志轮转） | **待部署决策**。需要在真实部署形态确定后再做 |
| `Lock.BreakStale` / `Manager.RecoverAfterRestart` 的**接线** | **未做**。两个函数都实现了、都有单测且通过，但**没有任何生产调用者**：重启提示不会发出，`session.busy-stale-lock-max-held` 也不生效。这是接线缺失而非实现缺失，见 §3 现状说明 |
| `/list` `/model` `/whoami` | 未做 |
| cobra help 文本 i18n | 未做（含新命令自身的 help 与既有各命令。**注**：命令树的实际规模不是 200+——`pkg/command/cmd.go` 里只有 4 处 `AddCommand`、约 30 条命令生效，另有 47 个 `New*Cmd` 构造器大多处于注释状态。原文的"200+"是笔误，此处更正以免误导后续排期） |
| 处理方案 §10 的 5 个待确认项 | 未决：`wide_screen_mode` 去留、agent 重启后续接 run 的能力、`admin` 是新角色还是 SRE 改名、CLI 权限模式默认值变更对 PRD 自动化的影响、飞书按会话限流阈值 |
| 手工飞书端到端 | **未执行**——当前环境没有活的飞书租户。§9 的飞书侧步骤是待执行清单，不是已通过的记录 |

**已知的环境限制**（与本次改动无关）：`go run ./cmd/harness` 在 `github.com/shoenig/go-m1cpu` 的 cgo 初始化处 SIGSEGV；macOS 无 `timeout`；`internal/harness/prd/display`、`semver/gpg`、`semver/task/*`、`cmd/sysload` 存在**改动前就有**的失败（`cmd/sysload/sysload_v2.go` 另有 3 处改动前的 `go vet` 报告）；`examples/` 不参与构建；`cp` 被别名成 `cp -i`（脚本里用 `/bin/cp`）。

> 本文档 §9 里的逐条命令在写入时都**实际跑过并通过**；§10 中标为"未执行/未做"的项没有跑过，两者不要混读。
