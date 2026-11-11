# 设计：本地服务监管（`harness compose`）

> 状态：已实现
> 范围：`internal/harness/service`（catalog + 引擎 + 控制面）、`internal/harness/cmd/compose`（CLI）、`internal/harness/tui/serviceboard.go`（看板）、`pkg/lock`（单实例锁）
> 参考：process-compose（`F1bonacc1/process-compose`，能力清单与 schema 形态的来源）、docker compose（`up/down/ps/logs` 的动词与"前台即监管"的形态）、本仓既有的 Procfile 式一次性路径（`compose start`）

## 0. 组织原则：两个老师

每个候选能力都被问两遍，顺序不能颠倒：

1. **它在 docker compose 里放在哪一层？** 如果在 **dockerd**（守护进程）或者**客户端的 attach 流**里，那它在"无守护 + CLI 即监管者"的模型里**没有正确的实现**，硬做只会是四不像。
2. **它在 process-compose 里是怎么实现的？** 那才是可以抄的代码。

这条原则一次解释了两件事：为什么 `is_daemon`/`is_elevated`/`is_foreground`/PTY/`send_keys` 应当排除（compose 的对应物是 `tty:`/`stdin_open:`/`attach` 和守护进程），以及为什么第一版定的"无守护"是对的。

它也解释了**接口层抄什么**：compose 的动词里，凡靠守护进程或 attach 流实现的（`create`/`start` 分离、`attach`、`top`、`down -v`）一律不抄；剩下的是纯粹的人机接口（`config`/`exec`/`run`/`pause`/`ps --status`/`-q`/`--no-deps`/`--scale`），可以放心抄。

而"实现层的老师已经做到了"的情形也有一个：compose 有 `--parallel` 控制并发启动，本引擎**天生就是并发的**（`Start` 把每个进程的 goroutine 都起来，各自在 `Pending` 里等依赖），所以这个 flag 不加 —— 加了会是一个什么都不做的开关。

**这一条同样适用于"照抄会照抄到错的地方"**：process-compose 的 `monitor_for` 名字听着是"盯着它，出事重启"，实际上**从不重启**，只是 TUI 里的一行提示（`tui/monitor.go`）；它的 `is_daemon` 也**不是**"找到真正的子进程"，而是等一个只被 `shutdown.command` 和 liveness 致命失败两处调用的事件，没写 `shutdown.command` 的 daemon 会**永久挂起**。抄语义之前先读实现。

## 1. 背景与目标

在 `compose up` 之前，`harness compose` 只有**一次性**的启动：`Launch` 用 `Setsid` 起进程后 `cmd.Process.Release()` 交给 init，命令执行完就退出。这是对的 —— 它让 CLI 可脚本化、可被 MCP 调用后立即返回 —— 但它意味着**没有任何东西在看管那些进程**：崩了不会重启，探测开始失败也没人管，`ls` 只能报告"上次那条命令做了什么"。

要补的四件事，全部来自 process-compose：

1. **依赖图**：`depends_on` + 5 种就绪条件，取代静态 `start_order`（以及 jobserver 的硬编码特判）。
2. **双探测**：liveness / readiness，各自带阈值与节奏。
3. **重启策略**：策略 + 指数退避 + 预算。
4. **TUI**：多进程实时面板。

不变的三条约束：`.harness.yaml` 向后兼容（读取旧 schema 永久支持）、不引入新的运行时依赖、**不引守护进程**。

## 2. 形态：四层

```
cmd/compose (cobra 组合根)
  ├─► service/engine   (监管器内核：状态机/依赖图/探测/重启/调度/监听)
  ├─► service/api      (unix socket 优先的控制面 + client)
  └─► service          (catalog/schema + 进程原语 + 一次性 verb)
        │
        └─► store      (SQLite：动作记录 + 运行期状态)
```

铁律：`service` 与 `service/engine` **永不 import** `tui`/`api`/`cobra`。所以引擎能脱离终端被测试 —— 21 个进程级测试全部通过 re-exec 测试二进制完成的，没有一个需要 TTY。

控制面的方向是单向的：`api` 依赖 `engine`，`engine` 不知道 `api` 存在。一次性命令要问监管器时，问的是 `service.Supervisor` 这个**由领域层定义、由 `api.Client` 实现**的接口 —— 和 `StateStore`/`Lease` 同一个模式，好处是 `service` 不必知道 socket 是什么。

## 3. 引擎：单循环 + 定时步进

每个进程一个 goroutine，**不阻塞**在任何等待里：

```go
for {
    select {
    case c := <-p.cmds:   p.handle(c)      // 命令
    case n := <-p.exits:  p.onExit(n)      // 退出通知（带 generation）
    case <-t.C:           p.step()         // 每 100ms 推进状态机
    case <-p.ctx.Done():  p.hardStop(); return
    }
}
```

所有状态变更只发生在这一个 goroutine 里，热路径无锁。**依赖等待、就绪等待、退避、信号宽限全部表达成"下一 tick 再看一眼"** —— 这样就没有"goroutine 卡在 45 秒就绪等待里、听不到 stop"的问题，也不需要为每个等待点配一套取消通道。代价是 100ms 的响应上界，与日志 follower 已有的 200ms 轮询同级。

### 3.1 状态机

保留 10 态：`Pending / Launching / Running / Restarting / Terminating / Completed / Skipped / Error / Scheduled / Stopped`。

相对 process-compose 的 12 态裁掉 4 个、加 1 个：

| 裁掉 | 理由 |
|---|---|
| `Disabled` | 是配置不是运行态 |
| `Foreground` | "输出在不在终端上"是视图属性 |
| `Launched` | "就绪"已经是独立字段 `Ready bool` —— 理由与本包既有的一条一致：`runtime.go` 早就把"进程活着"与"端口是我们的"拆成两个字段，合进一个枚举就得为每一对组合编一个词 |
| `Watching` | 与 `Running` 无可观测差异 |
| **加** `Stopped` | process-compose 用 `Completed` 兼表"从没起过"和"正常退出"，而 `ls` 里这两个意思完全不同 |

### 3.2 依赖与就绪条件

`depends_on` 支持 5 种条件：`process_started`(默认) / `process_completed` / `process_completed_successfully` / `process_healthy` / `process_log_ready`。

拓扑排序用 **Kahn** 而非 DFS：Kahn 天然给出"同层可并行"，且环检测是"出队数 < 节点数"，能报出环上的**具体名字**而不是"存在环"。

**失败传播不级联停止**：上游失败 → 下游标 `Skipped`，只是不启动，不去动已经在跑的。

### 3.3 readiness 杀进程，liveness 重启进程

**这两条与 process-compose 相反，是有意的。**

- **readiness 失败必须杀。** 一个起不来还占着端口的半初始化进程，比没有进程更糟：下一次 start 撞端口，`ls` 把它报成"没人管的"。顺路修掉了一个真 bug —— 旧的一次性路径在 `WaitReady` 失败后**既不停止刚起的进程组、也不落库**。
- **liveness 失败必须重启。** process-compose 只通知，那意味着必须有人盯着 TUI —— 而 `up` 存在的全部意义就是**没人在盯**。
- liveness **只在 readiness 通过之后**才开始采样，否则慢启动的服务会被自己的探针打死。

### 3.4 stop epoch：一个被真踩过的坑

要防的时序：

```
t0  p 是 Running
t1  liveness 失败 → Restarting，退避 30s 开始
t2  另一个进程执行 `compose stop p`
    → 此刻进程已在 Terminating，stop 成了空操作
t3  退避到期 → relaunch → 进程静默复活，而用户以为已经停了
```

（process-compose 在 commit 673850d 修的就是这个。）

**我们的做法是把它持久化**，因为 stop 来自另一个进程：

1. `local_service_runtime` 表加 `stop_epoch` + `desired_state`；
2. **任何 stop 先在同一个事务里** `desired_state='stopped', stop_epoch+1` 再发信号；
3. owner goroutine **进退避前记 `epoch0`，退避醒来重读 row**，变了就放弃 relaunch；
4. **`Spawn` 前再查一次**；
5. **退出观察也看 `desired_state`**，否则 `restart: always` 下 SIGTERM 刚造成的退出会立刻被重启；
6. 手动重启会重新声明 `desired=running` 并把 `epoch` 对齐 —— 否则"重启一个已停止的进程"会被它正在撤销的那次 stop 挡下。

**正确性不依赖控制面是否可达**：`compose stop` 优先走 socket，socket 不可达就回落到直接发信号，而 1–5 条保证回落路径也对。

### 3.5 进程原语：`Spawn`/`Adopt`，不是 `Launch`

`Launch` 的 `cmd.Process.Release()` 是为了让 CLI 立刻退出 —— 对监管器是致命的，**不 Wait 就观测不到退出**，整个重启策略无从谈起。所以新增可 `Wait` 的 `Spawn`，与 `Adopt`（接管非本进程启动的进程，无 wait status 可读）共用同一套 `SysProcAttr`。

**继续用 `Setsid`**：Ctrl-C 不会误伤子进程（级联由我们显式做）、`pid==pgid==sid` 一次 `kill(-pgid)` 全覆盖、监管器被 SIGKILL 时子进程不跟着死（与"无守护"语义一致，孤儿由下一次命令通过 row 发现）。

### 3.6 日志：tail 文件，不接管 pipe

接管 pipe 意味着监管器持有写端，**监管器一崩所有子进程 SIGPIPE 死掉** —— 对监管器不可接受的失败模式。所以每个进程照旧写自己的文件，引擎读它。代价是 200ms 延迟，终端反正看不出来。

`SpawnSpec.Truncate`：`start` 与首次 spawn 为 true，**重启为 false**（append）并插入分隔行 —— 否则 crash-loop 时永远看不到崩溃前那几行。

### 3.7 事件扇出必须非阻塞

```go
select { case ch <- ev: default: dropped++ }
```

慢消费者丢事件，绝不拖住引擎 —— 否则一个卡住的 TUI 会停止所有重启。丢了多少可查，读者据此重同步。

## 4. schema v2

### 4.1 顶层

`version` / `repo` / `bin_dir` / `config_dir` / `fallback_config_dir` / `log_dir` / `goos` / `goarch` / `build` / `timeouts` / `environment` / `env_file` / `disable_env_expansion` / `log_length` / `log_level` / `ordered_shutdown` / `processes` / `templates` / `start_order` / `stop_order`。

### 4.2 进程级

`bin` / `command` / `port`（点号 key 或字面数字，或 `none`）/ `port_fallback` / `config` / `args` / `working_dir` / `env` / `env_file` / `group` / `depends_on` / `readiness_probe` / `liveness_probe` / `liveness_action` / `ready_log_line` / `restart` / `max_restarts` / `backoff_seconds` / `backoff_factor` / `backoff_cap_seconds` / `exit_on_end` / `exit_on_skipped` / `shutdown` / `lease` / `replicas` / `disabled` / `schedule` / `watch` / `extends`。

### 4.3 约定（在代码里，不在 YAML 里）

```
bin    = ox-<service>-apiserver
port   = mesh.http-addr            (从服务自己的 config 文件读)
health = http GET /healthz == 200
```

**只有与这些不同的才写出来。** 约定住在 `applyConventions` 而不是 `default.yaml`：十二份同样的三行是十二次漂移的机会，而漂移过的那份看起来仍然是对的。

### 4.4 合并与选择

`processes:` 同时是**选择**和**描述**，角色的区别由层级决定：

- **最高层声明了 `processes` 的那一层决定跑哪些**；
- 更低层提到其中某个名字，是**描述它**而不是再声明一次。

这正是 v1 里 `services:`（列表）与 `overrides:`（映射）两个键的职责。合并规则沿用 `mergeMaps`：**map 递归、list/scalar 整体替换**。

`extends` 在**原始 map 层**解析，且在所有层合并之后 —— 因为"键不存在"才是真正的"未设置"，Go 结构体分不清 `restart: no` 和没写 `restart:`。

### 4.5 变量

`${VAR}` / `${VAR:-default}` / `$$`；`.env` 用 `godotenv`。优先级（低→高）：`.env` → `os.Environ()` → 项目 `environment` → 进程 `env_file` → 进程 `environment`。

**key 永不展开**：一个变量命名的进程会让 `ls` 的输出取决于机器的环境变量，而每条想说清是哪个进程的错误信息都得再说清是在哪个环境下读的。

## 5. namespace 与 group：两级，两个词

| 级别 | 键名 | 语义 | CLI |
|---|---|---|---|
| 外层（既有） | `namespace` | **一个 checkout**：一份 catalog、一份状态行空间、一个日志目录、一把锁、一个 socket | `-a/--all`、`--namespace`、表格的 `NAMESPACE` 列 |
| 内层（新） | `group` | **运行期分组标签**，一个进程可以在多个组里 | `up --groups`、`ls --groups` |

namespace 那四个"一"是每个 checkout **各自**一份，不是整个进程一份：`up -a` 是一个前台进程里并排跑着 N 个 supervisor（N 个 engine、N 把锁、N 个 socket、N 个日志目录），一块看板在看它们。所以"一个 checkout 一个 supervisor"这条不变量没有变，变的是同一块屏幕上能看几个 —— 看板把行名写成 `ns/service`，因为两个 checkout 完全可以各有一个 `agent`。


**进程级字段故意不叫 `namespace`。** 本包已经为同类问题做过一次决定并写下了理由（`all` 被从服务名里删掉，因为它是 `-a/--all` 的一字之差、而是完全不同的破坏范围）。这里差的是**维度**而不是量级，论证更强。

给 process-compose 用户一句话：**凡你写 `namespace: [x]` 的地方写 `group: [x]`**；harness 的 namespace 是 `-a/--all` 那个，是 checkout 不是标签。

## 6. 迁移

**读取期自动兼容、零操作**：`Load` 按 `version:` 分派，v1 逐层适配成 v2 后参与合并（必须**逐层**适配：仓库文件已升 v2 而 home 层仍是 v1 时，只有先归一化再 merge 才对）。`> 2` 拒绝加载。

**写入期显式**：`harness compose init --migrate [--dry-run] [--namespace <name>]`。

在 `yaml.Node` 上做**结构化搬运**而不是解码成 map 再编码：这些 catalog 大部分是散文，注释就是读者要学的部分，一次丢掉全部文档的迁移是没人会跑的迁移。

有一条容易漏的规则：**解释某个服务的注释挂在它的 key 节点上**，而合并 `overrides.X` → `processes.X` 意味着两个 key 节点必须丢掉一个 —— 所以要先把被丢弃那个的 `HeadComment`/`LineComment`/`FootComment` 搬到存活的节点上。（第一次实现就漏了这条，注释全丢。）

残留差异是**美观的**：顶层空行会被吞、缩进被规范化（用 `Encoder.SetIndent(2)` 保持 2 空格）。迁移前自动写 `.harness.yaml.v1.bak`。

## 7. 控制面

默认**只开 unix socket**（`~/.harness/run/<hash>.sock`，0600）—— 文件权限就是访问控制，与状态数据库同一个论证。`--api` 才开 TCP，且**没有 token 就拒绝启动**（`--api-insecure` 才放开并打警告）。

全部路由见 `internal/harness/service/api/openapi.yaml`，由 `openapi_test.go` **双向**校验（路由表↔文档，连 summary 都逐字比对）—— 这给出的就是代码生成的收益，而不必引入生成器。

两条**流**（`/v1/events` 与 `/v1/processes/{name}/log/ws`）起初是被否掉的，理由是"`up --no-tui` 已经是那个流"。这条理由对终端成立，对程序不成立：控制台、另一个 checkout 的工具、测试都没有终端可读，而每秒轮询状态等于让调用方自己决定错过了什么。事件流先发一份完整快照再发增量，日志流先补最近几行再逐行推；两者分开，因为读状态的人不想在每帧里过滤掉一千行日志。

`GET /v1/processes/{name}/ports` 回答的是**机器认为**它在听什么（`lsof`），`/v1/config` 回答的是 catalog 让它听什么；两个答案可以不一样，所以两个端点都要有。

刻意**没有**的：scale 端点（副本数是配置，`up --scale` 只影响这一轮，见 4.11）、任何会把进程环境带出进程的端点（`/v1/config` 只给 name/bin/port/groups/depends_on）。`GET /v1/groups` 而不是 `/v1/namespaces`：这里的 namespace 是 checkout，和"catalog 给进程贴的标签"是两件事，一个词不能同时指两个。

## 8. 刻意不做的

| 不做 | 理由 |
|---|---|
| import process-compose | 实测（`go list -deps ./src/app`）：**37 个新模块**，其中 28 个本仓完全没有；拖进**第二套终端栈**（`rivo/tview` + `gdamore/tcell/v2` + **31 个 terminfo 子包**，而本仓已经统一在 bubbletea/lipgloss 上）；两处主版本重复（`gopsutil/v3` vs `v4`、`gopkg.in/yaml.v3` vs `go.yaml.in/yaml/v4` rc）。它的 `ProjectOpts` 字段**全部未导出**且要求 `*types.Project`，翻译层不会比本仓的 loader 小，而且**双向有损**；`src/app` 是**一个 CLI 的内部**而非库（签名随小版本变，自己的 `client` 包里还有 `panic("implement me")`）；还会撤销两处**有意**的分歧（readiness 杀/liveness 重启、持久化的 stop-epoch）。另见 §0：如果这个子命令是今天从零写的，基于它的 `src/app` 起步是站得住的 —— 之所以不适用，是因为本仓已有引擎，而且是按**相反**的语义调过的 |
| `--engine=process-compose`（exec 后端） | 虽然零依赖、可逆，但它让状态分两处（它内存一份、本仓 SQLite 一份，`compose ls` 会有两个真相），并让仓库同时存在两套配置语言 |
| 引入 tview/tcell | `charm.land/bubbletea/v2` 已在 `go.mod` |
| 守护进程 | 前台是监管者的天然形态（process-compose/docker compose/overmind 全是前台）；后台 daemon 要引入单实例锁、pidfile 陈旧、孤儿回收、状态重建、跨终端同步一整套运维面。`up -a` 不越过这条线：它仍是前台的，每个 checkout 仍各自一把锁、一个 socket，没有东西活过这个终端，退出即全停 —— 变的只是同一个前台进程负责作用域的大小 |
| `is_daemon` / `is_elevated` / `is_foreground` / `send_keys` / PTY | §0 的第一问：correspondent 全在 compose 的守护进程或 attach 流里。`is_elevated` 还要一条**交互式密码通道**（TUI 提示 → 写 stdin → 等 4 秒 → 从输出 grep `"Sorry, try again"`），与"无人值守监管"直接冲突 |
| 运行期 scale | compose 的 `up --scale` 是让系统**收敛到新配置**，不是改运行中的状态。照这条思路：副本数是配置，`--scale` 只覆盖这一轮，改了就重跑 `up` |
| 配置热重载 | compose **也没有**：它的答案是"重跑 `up`，收敛到新配置"，本仓已经是这样（Ctrl-C + `up`）。process-compose 的 reload 只对进程集合做三路 diff，**项目级字段实际不生效** |
| `monitor_for` 的重启语义 | 它在 process-compose 里**根本不重启**，只是 TUI 提示。不发明一个"老师"没有的行为：只做提示（看板自己算"多久没输出"） |
| `schedule.max_concurrent > 1` | 一个受监管的名字只有一个进程槽位：没有第二个 run 可放行。**校验期明确拒绝**，而不是接受一个什么都不做的词 |
| recipes / 自更新 / 每进程 MCP tools / swagger 生成 | 与本地服务监管无关；OpenAPI 用手写 spec + 漂移测试（pc 那条 swag→swag2op 链路依赖一个 fork） |
| `*.override.*` 自动发现 | 分层已经精确覆盖这个需求；按 glob 从文件系统吸配置会让 `ls` 的输出取决于目录里恰好躺了什么 |
| MCP 新工具 | `compose --action list` 在接上监管器之后已经覆盖了状态查询（`Result.supervised` 说明答案来自哪里），再加一个工具是同一能力的第二个拼写。新增的动词（`config`/`exec`/`run`/`pause`/`unpause`）刻意**都带 `AnnotationMCPTool: "false"`**：它们或者打印一大篇文档，或者把一个前台进程挂住，都不是一个模型该拿到的 |

## 9. 关键文件

| 文件 | 职责 |
|---|---|
| `internal/harness/service/schema.go` | v2 类型与常量 |
| `internal/harness/service/schema_load.go` | 分层加载、选择语义、`extends`、约定（含 `shell`/`log_length` 的默认值，让打印出来的 catalog 说的是真话） |
| `internal/harness/service/schema_v1.go` | v1 只读适配器 |
| `internal/harness/service/schema_validate.go` | 冲突校验（环、双就绪、schedule×restart、watch 模式、timezone…） |
| `internal/harness/service/schema_template.go` | `vars` + `{{ }}` 渲染（**沙箱 = 不注册任何 FuncMap**） |
| `internal/harness/service/schema_replicas.go` | `replicas` 展开、`{replica}` 变量、`depends_on` 组寻址 |
| `internal/harness/service/schema_migrate.go` | `yaml.Node` 保注释迁移 |
| `internal/harness/service/schema_vars.go` | `${VAR}` 展开、`.env`、**唯一的一份环境栈**（`ProjectEnv`/`ProcessEnv`/`RunEnv`） |
| `internal/harness/service/env_cmds.go` | `env_cmds`：一次运行、2 秒超时、默认不执行 |
| `internal/harness/service/graph.go` | Kahn 拓扑排序、环检测、`Dependents` |
| `internal/harness/service/engine/process.go` | 一个进程的监管者（状态推进是核心；`paused` 会让探测和监听都停手） |
| `internal/harness/service/engine/engine.go` | 启动/停止/快照/订阅/单进程控制/信号/暂停 |
| `internal/harness/service/engine/watch.go` | 文件监听：每秒走一遍被剪枝的树、debounce、级联、**flap 检测** |
| `internal/harness/service/engine/schedule.go` | cron/interval、`CRON_TZ`、`run_on_start` |
| `internal/harness/service/engine/loghub.go` | 内存 ring、ansi 剥离、`truncate`、**最后说话时间** |
| `internal/harness/service/engine/spawn.go` | 可 `Wait` 的 `Spawn`/`Adopt` |
| `internal/harness/service/api/` | 控制面（含两条 WebSocket）与 client |
| `internal/harness/tui/serviceboard.go` | 看板（复用 `tui.LogView`/`rawPane`/`scrollViewport`） |
| `internal/harness/tui/servicegraph.go` | 依赖图的树形排布与折叠 |
| `internal/harness/cmd/compose/stats.go` | 看板的统计采样：2 秒一次，CPU 是**两次采样之间的差** |
| `pkg/lock/` | advisory flock（CLI 与 chat 服务共用） |

## 10. 第二波改掉的语义（值得单独记一笔）

- **`command` 是交给 shell 的整行**，不再被当成可执行文件；`args` 对它是追加文本。这条改了 `LaunchArgs` 的语义，也改掉了两处按旧语义写的测试固件（`command: "/bin/sh"` + `args: ["-c", …]` 会变成 shell 套 shell）。
- **`${VAR}` 与 `{{ }}` 是两件事**：前者是 shell 风格的环境展开（含 `$$` 转义），后者是 Go `text/template` 的变量渲染。展开在前、渲染在后，所以 `vars` 里可以写 `${...}`。
- **日志跟随从"文件末尾"改成"从头"**：监管器在进程启动后极短时间内接入，而服务最有价值的那一行（它绑定的地址）往往就写在那一瞬间；从末尾读会正好丢掉它。`logs -f` 仍然从末尾读，那是对的。
- **暂停会暂停监管**：探测不算、监听不看。否则探测必然失败 → 监管器重启 → 暂停被自己撤销。停止/重启一个暂停中的进程会先 `SIGCONT`（对停止的进程发信号要等它被继续才送达）。
- **`env_cmds` 默认不执行**，要 `--allow-env-cmds`：整个 catalog 里只有它是"代码"，而 checkout 是别人会 clone 下来跑的东西。
- **`replicas` 在读取期展开**，引擎不知道"副本"这个概念；基础名仍然可寻址。
- **一次规划好的"诚实"**：`shell` 与 `log_length` 的默认值从"使用时兜底"改成"在 `finalize` 里写进 catalog"，这样 `compose config` 打印出来的东西就是运行时会做的事。同一个数字只有一处定义。
- **一条环境栈**：`compose start` 曾经只把进程自己的 `env` 交给 `Launch`，而监管器拼的是完整栈 —— 同一个 catalog 在两个动词下意味着两件事。现在两边都调 `ProcessEnv`/`RunEnv`，工作目录同理（`service.WorkingDir`）。
