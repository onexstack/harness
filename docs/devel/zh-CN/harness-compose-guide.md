# harness compose 使用指南

> 面向使用者：怎么用 `harness compose` 把一套本地后端服务跑起来、看着它们、并在出错时读懂发生了什么。
> 设计动机与取舍见 `docs/design/service-supervisor.md`。
>
> 这一版覆盖到：`compose config` / `exec` / `run` / `pause` / `unpause`，`up --no-deps` / `--scale`，
> `ls --status` / `-q`，`vars` 模板、`env_cmds`、`replicas`、`description`，看板的统计行、四个新键、
> "顶部一行 + 空格展开服务列表"、`R` 重启全部 / `B` 编译重启，
> 以及控制面的图、端口、信号、暂停和两条 WebSocket。

## 目录

1. [它是什么](#1-它是什么)
2. [五分钟上手](#2-五分钟上手)
3. [命令参考](#3-命令参考) — `up` `start`（含 `--restart`） `stop` `list` **`config`** **`exec`** **`run`** **`pause`/`unpause`** `logs` `build` `init` `api`
4. [`.harness.yaml` 参考](#4-harnessyaml-参考) — 含 4.10 变量与模板、**4.11 副本**、**4.12 `x-*`**
5. [常用配方](#5-常用配方)
6. [控制面与 `compose api`](#6-控制面与-compose-api)
7. [排错](#7-排错)
8. [从旧 schema 迁移](#8-从旧-schema-迁移)

---

## 1. 它是什么

`harness compose` 管理**这个 checkout 的本地后端进程**：一个服务一个进程，每个有二进制、端口、以及一个判断"它在不在服务"的方法。

它有两种用法，区别只在于**退出之后谁还在看管**。判据是"要不要守着它"，不是"要不要先停旧的"，后者只是一个开关：

|        | 不先停旧的 | 先停再起 |
|---|---|---|
| **没人守着**（起完就返回） | `compose start` | `compose start --restart` |
| **有人守着**（前台常驻） | `compose up` | 由 `up` 自己的重启策略决定 |

`start` 与 `up` 的其余差别：

| | `compose start` | `compose up` |
|---|---|---|
| 形态 | 起完就返回 | 前台常驻，Ctrl-C 才停 |
| 进程死了 | 没人管 | 按重启策略拉起 |
| 探测开始失败 | 只知道这次没起来 | 停下来并重新拉起 |
| 输出 | 一行结果（表格/JSON） | 实时看板（或逐行事件，顶部一行是选中的服务，空格展开全部） |
| 状态从哪来 | 数据库里的动作记录 | 活跃监管器的内存快照 |
| 作用域 | `-a` 可跨多个 checkout | 只监管一个 checkout（锁住它） |

**什么时候用哪个**：CI 里"起一下然后跑测试"用 `start`；本机开发时想让它一直活着用 `up`。`start` 起完的进程就是无主的 —— 这正是它能保持可脚本化的原因。

> `start` / `start --restart` / `up --keep` 这三种"留下无人看管的进程"的收尾，都会在 stderr 打一行提示告诉你没人守着。有 `up` 正在监管同一个 checkout 时不打 —— 那时它们确实有人守着。
>
> 曾经有第三个动词 `restart`（先 stop 再 start）。它不是第三种东西：它就是 `start` 把 stop 那半打开，被当成 `up` 的兄弟来读，正是"一个被监管着的栈被悄悄降级成无主"的来源。`compose restart` 和 `rs` 仍然可用，但已隐藏并会提示改用 `start --restart`。

### 三个名词

| 名词 | 含义 |
|---|---|
| **namespace** | 一个 checkout。决定读哪份 catalog、状态写哪一行、日志进哪个目录、以及 `up` 的那把锁。CLI 上是 `-a/--all` 和 `-n/--namespace`。 |
| **service / process** | catalog 里的一个条目。 |
| **group** | 进程上的一个标签（`group: [core]`），用来按组启停。**不是** namespace。 |

---

## 2. 五分钟上手

```bash
# 1. 让 agent 看清这个仓库有哪些服务，写出 catalog
harness compose init              # 想先看看它写了什么：--dry-run

# 2. 编出来
harness compose build

# 3. 起来并看着
harness compose up
```

`compose up` 的看板长这样：

```
harness compose up · harness
  2/4 running · 1 paused · 268 MiB · 12% cpu

▶ agent   8188  ready   pid 12345   ⚠ 1 个服务需要关注：chat   ⌄ 空格看全部
──────────────────────────────────────────────────────────
agent  level=info msg="listening on :8188"
chat   level=error msg="could not bind :9180"
···
──────────────────────────────────────────────────────────
[R 重启全部]  [B 编译重启]   ↑↓ select · enter pin · space list · p pause · r restart · s stop · x signal · i info · t graph · / filter · ctrl+o raw · ? help · ctrl+c stop and exit
```

顶部**只画一行**：光标所在的那个服务，以及它此刻在干什么。剩下的高度全归日志面板（只扣掉标题、合计、选择行、两条分隔线和提示行这几行固定开销），**与服务数量无关** —— 项目有二十个服务也不该只剩四行日志。`↑↓` 换服务（这一行跟着换），空格把完整列表展开：

```
▶ agent      8188  ready      pid 12345                                  ⌃ 空格收起
──────────────────────────────────────────────────────────
▶ agent      8188  ready      pid 12345
  chat       9180  error      退出码 2；4s 后重试
  mqserver   8888  paused     pid 34567 · 3 restarts
  jobserver     -   scheduled  waiting for its first run
  ···
──────────────────────────────────────────────────────────
[R 重启全部]  [B 编译重启]   ↑↓ select · enter pin · r/s/p act on the cursor · esc close
```

展开的列表**盖住日志**（和 `i` / `t` / `x` 那几个面板同一套机制），服务多于一屏时跟着光标滚动（`pgup` / `pgdn` / `g` / `G` 在列表里翻的是**光标**，不是面板：面板永远跟着光标）；`enter` 钉住选中的服务并收起，`esc` 收起但不改动钉住的那个。列表开着时 `r` / `s` / `p` / `x` 直接作用在光标行上 —— 连着收拾两个卡住的服务，一次一个键，不必每次回到日志。

日志面板有**两种状态**，来回靠 `enter` 和 `a`：

- **全部进程的合并流**（默认）：每行前面带进程名。底部提示行左边会写着 `showing all processes`。
- **某一个进程**（`enter` 钉住光标所在的那个）：行前面不再有名字，因为都是它的。提示行会写 `showing <名字> · a for all`。

所以"从全部回到单个"是：`↑↓`（或空格展开列表后 `↑↓`）选好那个服务，按 `enter` —— 也就是提示行里那个 `enter pin`。反向是 `a`（钉住时提示行会明说 `a for all`）；在日志视图里 `esc` 也等于取消钉住。再按一次 `enter` 同样取消。

底部最左边那两个方括号是**整套服务**的动作，其余按键都只作用在光标所在的那一个（所以它们排在最前面：终端把画不下的右端裁掉，键位表的尾巴掉了没人会注意，按钮掉了就没人按）。按钮上写的是大写：`R` **必须大写**（小写 `r` 是"重启选中的那个"），`B` / `b` 都行（小写 `b` 在这块看板上没有别的意思，写着 B 却对小写没反应只会像坏掉）：

- **`R` 重启全部** —— 等价 `compose start --restart`：把这次监管的服务按依赖顺序逐个重启。整栈几乎不会同时下线：每个进程由它自己的监管者停掉再拉起，回来的那个还会先等它依赖的服务就绪（`dependenciesMet`），顺序、退避、等待都是引擎里本来那一套。**没有二次确认**，按下即执行。
- **`B` 编译重启全部** —— 等价 `compose start --restart --build`：先编，成功了才重启。编译命令就是 catalog 里 `build.command` 那一条（默认 make），make 自己的输出实时带前缀进日志面板；**编译失败就不重启** —— 把一套能跑的服务停掉再拿同一批二进制拉起来，不是任何人想要的。

两个动作进行中，再按会被挡下并回一句"上一个动作还没结束"。进度都写在日志面板里（`· ` 开头的行）：`· 重启全部：13 个服务，按依赖顺序` → `· 重启完成：12/13 就绪`（没起来的会点名；`paused` 的跳过并说明，因为重启会顺带把它解挂）。

与 CLI 的两点差别：作用范围是**这次监管的那些服务**，不是整个 catalog；"重启"是逐个进程就地重启，不是"整体停一遍再整体起一遍"。

折叠状态下如果**有服务需要关注**，那一行末尾会点名，例如 `⚠ 2 个服务需要关注：chat、media`。点名的是两类：`error`（已经放弃、不会自己回来）和「还在 Running 但两分钟没说过话」（`ready` 和"卡死"在其它字段上一模一样）。`paused` 不算，`pending` / `restarting` 这类中间态也不算 —— 它们在上一行 `N/M running` 里已经看得见。

标题下面那行是**整片**的合计（2 秒采样一次，CPU 是两次采样的差而不是进程一生的平均），不是某一个服务的。

`up -a` 监管多个 checkout 时，同一块看板只在这两处不一样：标题写 `· 2 checkouts · 19 services`，服务名带 checkout（`onex/agent`、`harness/agent`），其余（选择行、列表、日志行前缀、警示行、`t` 依赖图的分段、`R`/`B`/`Ctrl-C`）都照旧 —— 只有一个 checkout 时连这两处也不写，输出和以前逐字节相同。

| 按键 | 作用 |
|---|---|
| `↑↓` / `j k` | 选进程（顶部那一行跟着换） |
| `空格` | 展开 / 收起服务列表（一次看全部服务的状态） |
| `Enter` | 把日志面板钉在这个进程上 —— 就是"只看这一个"的日志（再按一次取消）；列表展开时是"钉住并收起" |
| `a` | 回到全部进程的合并日志（钉住的反操作） |
| `esc` | 关掉当前面板；在日志视图里等于取消钉住 |
| `p` | 暂停 / 恢复选中的那个（SIGSTOP/SIGCONT：进程还在，端口和内存都留着） |
| `r` / `s` | 重启 / 停止选中的那个 |
| `R` | **重启全部**（要大写：小写 `r` 只重启选中的那个。按依赖顺序，等价 `start --restart`；已暂停的跳过） |
| `B` / `b` | **编译后重启全部**（大小写都行，等价 `start --restart --build`；编译失败就不重启） |
| `x` | 给它发一个信号（弹出全部可选信号，`enter` 发送） |
| `i` | 它的详情：描述、二进制、端口（含来源）、配置、日志路径、重启策略、依赖、计划或监听 |
| `t` | 依赖图（树形，`enter` 折叠/展开一个分支，`esc` 关闭） |
| `/` | 过滤日志行 |
| `f` | 跟随/取消跟随 |
| `Ctrl+O` | 全屏 raw（未加工的合并输出） |
| `?` | 帮助：就地替换日志面板（再按收起） |
| `q` | 与 `Ctrl+C` 相同：停止全部并退出 |
| `Ctrl+C` | **停止全部并退出** —— 这是正常退出方式，退出码 0 |

没有终端时（管道、CI）它会自动逐行输出到 stderr —— 包括**进程自己说的话**，因为那是"服务为什么起不来"在没有看板时唯一的答案：

```
[13:24:11] ticker   Running
[13:24:14] ticker   Terminating  watch: watched.conf changed; restarting
[13:24:15] ticker   level=info msg="retry 2 of 5"
[13:24:15] ticker   Running
```

---

## 3. 命令参考

所有 verb 都接受 `-a/--all`（所有已注册 namespace）与 `-n/--namespace <namespace 名|目录>`（目录优先，同名时按路径走）。

**`init` 是唯一的例外**：它直接拒绝 `-a`（它写的是你脚下那个目录的 catalog）。

### `compose up [service...]`

前台监管一组服务。**默认只监管一个 checkout**（你所在目录解析到的那个）：状态行、日志目录、up 锁、socket 全部按 checkout 划分。

带 `-a/--all` 时监管**所有已注册 checkout**，一块看板看全部 —— `-a` 在 up 上读法和别的 verb 一样（注册表是作用域、位置参数只收窄），区别只在于"所有 namespace"在这里意味着**多个 supervisor**：

```bash
harness compose -a up                   # 所有已注册 checkout，一块看板
harness compose -a up iam               # 所有定义了 iam 的 checkout（可在任意目录执行）
harness compose -n onex up              # 只要 onex 这一个
```

- 每个 checkout 照旧**各自**一把锁、一个 socket、一个日志目录、一份状态行空间；它是 N 个 supervisor 在同一块屏幕上，不是把它们合成一个。
- 看板上的服务名带 checkout：`onex/agent`、`harness/agent` —— 两个 checkout 同名也必须分得清（它们的日志、`enter` 钉住、`r`/`s`/`p`/`x` 各归各）。
- 整项目动作跨全部 checkout：`R`（重启全部）、`B`（编译后重启全部）、`Ctrl-C`。`B` 是每个 checkout 一次编译，任何一次编译失败就都不重启。
- 标题会写清楚这次覆盖了几个 checkout、共几个服务：`harness compose up · 2 checkouts · 19 services`；统计行是全部 checkout 的合计。
- **`--api`（TCP）与 `-a` 互斥**：TCP 是一个地址服务不了 N 个 supervisor，而每个 checkout 的 unix socket 照旧都在（`ls -a` / `stop -a` 一样够用）。任一 TCP 相关的开关（`--api` / `--api-addr` / `--api-token` / `--api-insecure`）配 `-a` 都会被拒绝。
- `-a` 的作用域**就是注册表**：里面有什么就会管什么。不想管的 checkout 从 `~/.harness/namespaces.yaml` 删掉（手改是支持的）。
- 某个 checkout 的 catalog 读不出来 → **整个 run 拒绝并点名是哪一个**，在任何锁被拿之前就报错（悄悄少管一个 checkout 不是"覆盖全部"）。
- `--groups` 匹配不到的 checkout 直接**跳过**（只有全部 checkout 都落空才报错）；`--scale` 只要求"至少一个 checkout 有这个服务"。
- `--no-tui` 下会先打一行说明这次覆盖了哪些 checkout（多 checkout 时每一行的服务名前缀带 checkout）。

**这不是守护进程**：仍然前台，`Ctrl-C` 全部停掉，进程退出后没人再看管这些服务 —— 每个 checkout 依然各自一把锁、一个 socket，没有任何东西活过这个终端。

| flag | 默认 | 说明 |
|---|---|---|
| `--tui` / `--no-tui` | auto | 强制开/关看板。两者都给会报错；`--tui` 而没有终端也报错。 |
| `--keep` | false | Ctrl-C 时**不停**服务，留着它们继续跑（"起完就走"的形态） |
| `--groups core,ai` | | 只监管带这些标签的服务 |
| `--no-watch` | false | 忽略 catalog 里声明的文件监听 |
| `--no-deps` | false | 只起点名的，不等它们声明的依赖（依赖应当已经在跑） |
| `--scale name=N` | | **这一轮**把某个服务跑成 N 份；不写任何文件，catalog 不变 |
| `--allow-env-cmds` | false | 执行 catalog 里 `env_cmds` 声明的命令（见 4.10） |
| `--shutdown-timeout` | 30s | 整个停止过程的上界；超时会被报告而不是一直等 |
| `--api` | false | 额外开一个 TCP 监听（默认只开 unix socket） |
| `--api-addr` | `127.0.0.1:8091` | TCP 监听地址 |
| `--api-token` | | TCP 要的 bearer token（也可用 `HARNESS_COMPOSE_TOKEN`） |
| `--api-insecure` | false | 允许 TCP 无 token 运行，并且**你已知道那意味着什么** |

```bash
harness compose up                      # 全部 + 看板
harness compose up agent chat           # 只这两个
harness compose up --no-tui             # 逐行输出
harness compose up --keep               # 起完就走，服务留着（会提示它们已无人监管）
harness compose up --groups core        # 按组
harness compose up --scale worker=4     # 这一轮跑 4 份 worker
harness compose -a up                   # 所有已注册 checkout，都监管起来
harness compose -a up iam               # 所有定义了 iam 的 checkout（可在任意目录执行）
```

看板上有四个键是这一波新加的：`p` 暂停/恢复选中进程（SIGSTOP/SIGCONT，进程还在，端口和内存都留着）、`i` 看它的详情（描述、端口、配置、日志路径、重启策略、依赖）、`t` 打开依赖图（`enter` 折叠/展开一个分支）、`x` 打开信号对话框（选一个发给它）。行里还会多出两种说法：`paused`（被暂停，不是某个状态，因为进程还在 Running）和 `no output for 3m`（进程还在跑但两分钟没说过话 —— `ready` 和"卡死"在其它字段上一模一样）。空格展开服务列表也是这一波加的：顶部只留光标所在的那一行，日志面板因此与服务数量无关。`R` 重启全部与 `B` 编译重启同样是这一波加的 —— 一条命令改完代码之后想整套重来的那条路，现在不用离开看板，见上面的看板一节。

**同一个 checkout 只能有一个 `up`。** 第二个会被拒绝，并报出持有者的 pid：

```
error: another harness compose up for harness (pid 61234) is already running (lock ~/.harness/locks/compose-….lock)
```

不同 checkout 各跑一个 `up` 是正常的，它们各有各的锁和 socket —— `up -a` 只是把这几把锁一次性都拿上（**全拿或全不拿**：其中一个被占，整个 run 拒绝并点名），所以它与单独 `up` 同一个 checkout 互斥，方向也一样。

### `compose start [service...]`

起来并等到每个都真的在服务，然后返回。就绪失败的进程**会被停掉**（一个起不来还占着端口的半初始化进程比没有进程更糟）。

`start` 也认 `depends_on`：它按依赖顺序启动，并且等每个依赖就绪。但它**不能**等一个进程"跑完"（它不持有自己启动的进程），所以用了 `process_completed*` 条件的 catalog 会被明确拒绝，并告诉你改用 `up`。

`--restart` 让它先停再起，停和起各自整段完成、不交错（停的时候 ox-jobserver 排最前，让它尽早开跑租约窗口；起的时候排最后，免得它的等待挡住早就绪的服务）。`--build` 会**在停之前**重建，构建失败就不会动到正在跑的服务。`--force` 作用于停的那一半：连外来占用端口的进程也一起杀（仍然不会打死 harness 自己），并把宽限期缩到 3s。

`--force` 单独出现在 `start` 上会被**拒绝**，而不是隐含 `--restart`：「确保它在跑」不该悄悄变成「杀掉挡路的」。

### `compose stop [service...]`

停服务：先给整个进程组 SIGTERM，宽限期后 SIGKILL。`--force` 会把端口从**任何**持有者手里抢回来（但永远不会打死 harness 自己或它的祖先进程）。

如果有一个 `up` 在看着，`stop` 会**优先通过它** —— 因为它是唯一能停掉"正处在两次重生之间"的进程的一方，也是唯一能让"已在飞行中的重启"不把这次停止撤销的一方。

### `compose restart [service...]`（已退役）

等价于 `compose start --restart`，仍然可用但已隐藏，并且会打一行提示告诉你新写法。保留它只是为了让 `rs --build iam` 这种肌肉记忆和脚本不被打断。

### `compose list`（别名 `ls`）

`-o table|wide|json|yaml`，`--history N` 显示每个服务最近 N 次动作，`--status running,error` 只列这些状态（写错的状态词会被拒绝并列出全部合法词），`-q` 只打印服务名（给脚本用）。

`-o wide` 比默认表格多两列：`DESCRIPTION`（catalog 里写的描述）和 `DETAIL`（状态说不下的那句话）。

**有 `up` 在跑时，表格读的是监管器的实时状态**，而不是数据库里的旧记录：`ready`、退避剩余时间、重启次数都只有它知道。JSON 里的 `supervised: true` 说明这个答案来自哪里。

```bash
harness compose ls --status crashed            # 有没有东西挂了
harness compose ls -q --status running         # 正在跑的服务名，一行一个
harness compose ls -o wide | grep -i 网关       # 按描述找服务
```

### `compose config [service...]`

打印 **监管器解析之后** 的 catalog，也就是"起一次到底会拿什么去起"。默认 `-o yaml`，也支持 `-o json`（一个 namespace 时就是这个对象本身，`-a` 时是数组）。

它和源文件的差别正是它的用处：

- 没写端口的服务有端口了，还带了就绪探测 —— 那是约定补上的；
- `replicas: 3` 显示成它变成的三个进程，因为监管器看到的就是三个进程；
- `extends` 和 `templates:` 不见了（已经应用），
- shell 变量已经替换成值，所以 `.env` 和机器环境里的值会直接出现。

名字看起来像凭据的变量值会被打码（`DB_PASSWORD: <masked>`），因为这份输出最容易被粘到问题单里；`--reveal-secrets` 打印原文。

```bash
harness compose config                      # 整个解析后的 catalog
harness compose config agent                # 只看 agent
harness compose config -o json | jq '.catalog.processes.agent.port'
```

### `compose exec <service> [-- cmd...]`

用**该服务的环境和目录**跑一条命令。环境是按监管器的同一套栈拼的（`.env`、catalog 的 `environment`、`env_cmds` 的结果、进程自己的 `env_file`/`env`、以及 `ONEX_PROC_NAME` 这些），所以这里看到的就是服务看到的。

它不碰服务：不启、不停、也不问。不带命令时起 `$SHELL`，也就是"拿这个服务的环境开一个 shell"。服务名之后的都是那条命令，所以 `--` 是给"第一个词可能被当成 harness 的 flag"用的。退出码是那条命令的。

```bash
harness compose exec agent                          # 一个 shell
harness compose exec agent -- env | sort            # 它到底看到哪些变量
harness compose exec agent -- ls -l /tmp            # 自己的 flag 也照传
```

### `compose run <service> [-- args...]`

前台跑**这个服务自己的命令**：同一个二进制、同一个 `--config`、同一个目录和环境，但没有任何监管 —— 不记状态、不等探测、不重启，退出码就是它的退出码。

这是"它为什么起不来"的答案：被监管的服务头几秒写在日志文件里，等你读到日志，进程已经被重启或者已经放弃了。`run` 把同样的输出放到你眼前，并让它继续跑着。

```bash
harness compose run agent                    # 前台跑，Ctrl-C 停
harness compose run agent -- --log.level=debug
harness compose run migrate && harness compose start   # 一次性任务，成功才继续
```

### `compose pause` / `compose unpause [service...]`

暂停 / 恢复：`SIGSTOP` 和 `SIGCONT`。和 `stop` 的区别就是全部意义 —— 停掉的服务是"没了"，要重新起；暂停的服务是"放一放"，从一个进程原地继续，端口、打开的文件、没做完的活都还在。

暂停期间**不再监管它**：健康检查不算、监听的文件不看。必须如此，否则对一个内核没在跑的进程做探测必然失败，监管器就会因为它答不上来的检查而重启它 —— 暂停被监管器自己撤销了。

暂停的服务仍然占着端口、仍然出现在 `ls` 里。停它或重启它都可以，会先 `SIGCONT`（对停止的进程发信号要等它被继续才会送达，否则整个宽限期都会被耗光，最后走 SIGKILL）。

它们是**发给监管器的命令**，所以需要有一个 `up` 在跑；没有监管器时 `pause` 说清楚这一点，而不是静默成功。

```bash
harness compose pause agent          # 放一放
harness compose unpause --groups core
```

### `compose logs <service>`

`--tail N`（默认 50，负数为不限）、`-f/--follow`（需要终端；管道里要显式放开 `HARNESS_ALLOW_NONTTY_FOLLOW=1`）、`--error`（只看 error/fatal/panic；看板里没有这个键，用这里的 `compose logs --error`）、`--since 30m`。

### `compose build`

一次 `make` 调用编出选择集里的全部二进制。`--dry-run` 只打印那条命令。

### `compose init`

驱动一个 Claude Code agent 看清仓库并写出 `.harness.yaml`。`--print-prompt` 打印它被问的话，`--overwrite` 覆盖已有文件，`--migrate` 见第 8 节。

### `compose api [path]`

直接问正在跑的监管器。见第 6 节。

---

## 4. `.harness.yaml` 参考

文件放在 checkout 根目录。**只写与约定不同的部分。**

### 4.1 约定

```
bin    = ox-<name>-apiserver
port   = mesh.http-addr            # 从服务自己的 config 文件里读
health = http GET /healthz == 200
```

一个什么都不写的条目就是"这个服务，全部按约定来"：

```yaml
version: 2
processes:
  iam:
  content:
  agent:
```

**声明顺序就是启动顺序。**

### 4.2 分层

低 → 高，按 key 合并（map 递归，list/标量整体替换）：

```
1. CLI 内置的 default.yaml
2. <checkout>/.harness.yaml                    本 checkout 的共享基线
3. ~/.harness/harness.yaml 的 service: 块        本机自己的覆盖
4. --service-config <file>
5. ONEX_* 环境变量
```

**`processes:` 同时是"选择"和"描述"**：最高一层声明了 `processes` 的那层决定跑哪些，更低层提到其中某个名字是在描述它，不是再声明一次。所以在层 3 里调一个服务的超时不需要重述整个列表。

### 4.3 进程字段

| 字段 | 说明 |
|---|---|
| `bin` | 二进制名 |
| `command` | 一整行命令，**交给 shell 跑**（默认 `/bin/sh -c`）。写了它就不再注入 `--config`，`args` 会作为文本追加到这一行末尾 |
| `port` | 点号路径（`mesh.http-addr`）、字面数字（`8188`）、或 `none`（不监听） |
| `port_fallback` | 读不到 config 时的兜底端口号 |
| `config` | 钉住配置文件，覆盖约定 |
| `args` / `env` / `env_file` / `working_dir` | 追加参数、环境、工作目录 |
| `group` | 运行期分组标签，见 4.7 |
| `depends_on` | 见 4.4 |
| `readiness_probe` / `liveness_probe` | 见 4.5 |
| `restart` / `max_restarts` / `backoff_*` | 见 4.6 |
| `success_exit_codes` | 除 0 之外哪些退出码也算"成功"（参与重启决策、就绪判定和 `process_completed_successfully`） |
| `schedule` / `watch` | 见 4.8 |
| `shutdown` / `lease` | 见 4.9 |
| `replicas` | 副本数，见 4.11 |
| `description` | 一句话说明，进 `ls -o wide` 和控制面 |
| `log_location` | 这个进程的输出写到哪里（相对 checkout 或绝对路径）；不写就是 `<log_dir>/<namespace>/<name>.log` |
| `truncate_log` | 每次启动时**清空监管器记忆里的输出**（文件不动），看板因此只显示这一轮 |
| `disable_ansi_colors` | 入库前剥掉转义序列（文件里保留） |
| `vars` | 这个进程自己的模板变量，覆盖项目级的，见 4.10 |
| `is_template_disabled` | 只关掉 `command` 的模板渲染（shell 花括号和模板花括号会打架的那个字段） |
| `x-*` | 给别的工具看的注解键，见 4.12 |
| `extends` | 引用 `templates:` 里的模板 |

**`command` 是命令行的行，不是可执行文件。** `command: "echo one | tr a-z A-Z"` 里的管道就是管道；`command: "/bin/sh"` 加 `args: ["-c", "…"]` 会变成 shell 里再套一个 shell，第二个 shell 拿不到你想要的脚本 —— 要一串 shell 语法，就把它整行写在 `command` 里。二进制的形态仍然只有一种：不写 `command`，`bin` + 注入的 `--config`。

### 4.4 依赖

```yaml
web:
  depends_on:
    db:        {condition: process_healthy}
    migrations: {condition: process_completed_successfully}
```

五种条件：

| 条件 | 含义 |
|---|---|
| `process_started`（默认） | 只要它被启动过 |
| `process_completed` | 它退出了（成功与否都算） |
| `process_completed_successfully` | 它成功退出 |
| `process_healthy` | 它 running **且** 就绪 |
| `process_log_ready` | 它的日志里出现了 `ready_log_line` |

**上游失败不会级联停止**：下游被标成 `Skipped`，不启动，而已在跑的进程不会被碰。

`compose start` 认前三种之外的前两种之外的……准确说：`start` 支持 started/healthy/log_ready，遇到 completed* 会明确报错让你改用 `up`。

### 4.5 探测

```yaml
readiness_probe:
  http_get: {path: /healthz, status_code: 200}   # 或 exec: {command: "curl -fsS …"} 或 tcp: {}
  initial_delay_seconds: 5
  period_seconds: 2
  timeout_seconds: 1
  success_threshold: 1
  failure_threshold: 3
liveness_probe:
  tcp: {port: 8188}
  period_seconds: 10
  failure_threshold: 3
liveness_action: restart    # restart(默认) | notify | stop
```

- **readiness 连续失败到阈值 → 进程被杀**（然后按重启策略处理）。
- **liveness 失败 → 重启**（`up` 存在的意义就是没人在盯）。liveness **只在 readiness 通过之后**才开始采样。
- `ready_log_line: "Successfully started watch server"` 是 readiness 的替代信号，**不能与 `readiness_probe` 同时写**。它存在是因为有的服务的 `/healthz` 在真正就绪之前就应答了。

### 4.6 重启

```yaml
restart: on_failure        # no(默认) | always | on_failure | exit_on_failure
max_restarts: 5            # 0 = 不限；连续失败计数，稳定一段时间后归零
backoff_seconds: 1         # 初始间隔
backoff_factor: 2.0        # 倍数
backoff_cap_seconds: 60    # 上限
```

退避是**等抖动**（半个区间 + 随机半个区间），不是全抖动 —— 全抖动会给出接近 0 的间隔，对 crash-loop 等于自旋。

`max_restarts` 是**连续**失败计数：一个服务稳定跑够一段时间后计数归零。

### 4.7 group

```yaml
iam:    {group: [core]}
web:    {group: [core, edge]}
worker: {group: [jobs]}
```

```bash
harness compose up --groups core
harness compose list --groups jobs
```

**group 不是 namespace**。namespace 是一个 checkout（决定状态、日志、锁、socket），group 是进程上的一个标签。给 process-compose 用户一句话：**凡你写 `namespace: [x]` 的地方写 `group: [x]`**。

### 4.8 调度与文件监听

```yaml
minutes:
  schedule:
    cron: "*/5 * * * *"      # 或 interval: 30m
    timezone: Asia/Shanghai  # 只对 cron 有意义
    run_on_start: true       # 启动时先跑一次，再回到定时
    concurrency: forbid      # 只实现了 forbid，见下
  args: ["--config", "{config_path}"]

ticker:
  watch:
    watch: ["configs/**/*.yaml"]   # 支持递归通配
    ignore: ["*.tmp", "docs/**"]
    restart: true                  # false 则只报告不重启
    cascade: true                  # 默认 true：连依赖它的服务一起重启
    debounce_seconds: 0.5          # 静默多久才算一次变化
    disable_default_excludes: false
```

- 调度的进程在 `Scheduled` 和 `Running` 之间循环。**一次错过的调度只补一次**（不是补三次）。
- `restart: on_failure` 对调度进程的含义是"**本轮内**重试失败的那次运行"，而不是"3 点失败了明年 3 点再来"。
- `concurrency` 只有 `forbid`（默认）：一个受监管的名字只有一个进程槽位，没有第二个 run 可放行、也没有上一个可替换。写 `allow`/`replace` 会在校验期被拒绝。
- 文件监听是**轮询**而不是 fsnotify：编辑器保存通常是"写临时文件再 rename"，会让订阅的 inode 失效。每一秒走一遍被监听的树，默认跳过永远不是源码的目录（`.git`、`node_modules`、`vendor`、`build`、`dist`、`__pycache__` …）和文件名（`*.log`、`*.swp`、`*~`、`.DS_Store` 等），也不把**它自己的日志**算作变化。要连同那些目录一起看，写 `disable_default_excludes: true`。
- 通配规则借自"实现上的老师"：**带 `/` 的模式匹配相对于 checkout 的路径，不带的匹配文件名**。所以 `ignore: ["*.tmp"]` 在任何层级都生效（用 basename 匹配），`ignore: ["docs/**"]` 只匹配 docs 底下。
- `**` 是通配符而不是两段路径，递归目录用 `watch: ["**/*.go"]`。
- 变化后等 `debounce_seconds`（默认 0.5s）静默才触发一次重启：编辑器一次保存是三个事件，一次构建是几十个。
- `cascade: false` 只重启自己，不碰依赖它的服务。默认级联，因为一个依赖还连着已经被换掉的服务，正是监听要消除的不一致。
- **一个进程如果在一分钟内被自己的变化重启了 10 次**，监管器会认为它在盯着自己的输出（典型例子：构建产物就在被监听的目录里），把它这一轮的文件监听收掉，并在看板上说清楚发生了什么、以及怎么改（排除它写的东西，或者把 `watch` 收窄）。
- **文件变化不会复活被显式停掉的服务**（`restart: false`、`compose stop` 过、或者 `compose pause` 暂停中的）。

### 4.9 停止与租约

```yaml
jobserver:
  shutdown:
    signal: SIGTERM          # 默认
    timeout_seconds: 30      # 宽限；默认取全局 20（jobserver 30）
    command: ""              # 发信号之前跑一次的命令
  lease:
    key: public.locks
    wait_seconds: 12         # 被强制停掉后，它的锁可能还held着多久
```

`lease` 是 ox-jobserver 那类服务需要的：它的 `/healthz` 在拿到锁之前就应答，所以真实的"起来了"信号是日志里那行，而强制停掉之后下一次启动必须等锁过期。

### 4.10 变量与模板

```yaml
version: 2
environment:
  SHARED_PORT: "7777"
env_file: [.env]
processes:
  widget:
    args: ["--listen=:${SHARED_PORT}", "--token=${TOKEN:-dev}"]
```

- 语法：`${VAR}`、`${VAR:-默认值}`、`$$`（字面美元）。
- 优先级（低→高）：`.env` → 机器环境变量 → 项目 `environment` → 进程 `env_file` → 进程 `environment`。
- **key 不参与展开**（一个变量命名的进程会让输出取决于环境）。
- `disable_env_expansion: true` 整体关闭。

**`vars` + `{{ }}` 模板**是另一件事，用在值随机器而变的地方：

```yaml
version: 2
vars:
  root: /srv/onex
processes:
  worker:
    vars: {who: worker}
    command: "run --home {{.root}}/{{.who}}"
    working_dir: "{{.root}}/{{.who}}"
    log_location: "{{.root}}/logs/{{.who}}.log"
    description: "{{.who}} 跑在 {{.root}}"
    env:
      HOME_DIR: "{{.root}}"
```

- 变量表是"项目的，被进程自己的覆盖"；`vars` 的值里可以用 `${VAR}`（展开在前、渲染在后）。
- 能渲染的字段：`command`（除非 `is_template_disabled`）、`working_dir`、`description`、`log_location`、`env` 的每个值、探测里命名"东西在哪"的那些字段。**不**渲染 `args`、`ready_log_line`、`shutdown.*`、`watch.paths` —— 那些是 catalog 决定的。
- **沙箱就是"没有 FuncMap"**：不注册 `readFile`/`exec`/`env` 之类，模板只能读变量表、比较、打印。文本来自一个别人会 clone 下来跑的仓库，替换是"把一个值写出来"，不能是别的。
- 值里没有 `{{` 就根本不进解析器，所以路径里带花括号是数据，不是语法。
- 写错的模板在**读取时**就报错，而不是等到启动；引用了不存在的变量渲染成 `<no value>`（一个带它的路径一眼就能看出来，静默变空看不出来）。

**`env_cmds`：把命令的输出变成变量值。**

```yaml
env_cmds:
  GIT_SHA: "git rev-parse --short HEAD"
  MY_IP: "ipconfig getifaddr en0"
environment:
  GIT_SHA: unknown     # env_cmds 的值覆盖它
```

- 值 = 命令 stdout 去掉首尾空白；每个命令 2 秒超时；失败的命令会被报告并跳过（其余变量的值照常保留）。
- 它们只跑一次，在第一个服务启动之前，工作目录是 checkout。
- **默认不执行**，要 `harness compose up --allow-env-cmds`。整个 catalog 里只有这一项是"代码"而不是"名字"，而 checkout 是别人会 clone 下来跑的东西 —— 所以答案不是不要这个功能，而是不静默地执行它。声明了却没给 flag 时，运行会明确告诉你少了几个变量。
- 优先级（低→高）：`.env` → 项目 `environment` → `env_cmds` → 进程 `env_file` → 进程 `env`。

可复用片段用 `templates:` + `extends`：

```yaml
templates:
  apiserver:
    health_mode: http
    readiness_probe: {http_get: {path: /healthz}, period_seconds: 2}
processes:
  agent:
    extends: apiserver
    bin: oai-agent-apiserver
```

### 4.11 副本

```yaml
processes:
  worker:
    port: none                      # 必须显式写 none
    replicas: 3
    command: "work --shard {{.replica}}/{{.replicas}}"
    log_location: "logs/worker-{{.replica}}.log"
```

- 读取时展开成 `worker-000`、`worker-001`、`worker-002`：**副本不是引擎的一个功能，就是"多几个进程"**。图、状态、看板、日志、控制面看到的都是普通进程。
- 名字里的数字补零到三位（超过一千位就自然变宽），所以 `ls` 的排序和人读的顺序一致，而且**默认日志路径天然不同名**（`<name>.log` 里的 name 已经是 `worker-000`）。
- `{{.replica}}`（从 0 开始）和 `{{.replicas}}`（总数）可用；环境里也有 `ONEX_REPLICA_NUM` / `ONEX_REPLICAS`，所以不读模板的服务同样知道自己是第几个。
- **基础名仍然可寻址**：`harness compose start worker` 表示全部三个（`compose ls` 里列的也是三个）。单独点某一个就写全名 `worker-001`。
- `depends_on` 指向一个被复制的进程时，展开成对**每一份**的依赖 —— 依赖方需要三份都起来，而不是一个抽象。
- `replicas > 1` 时**不能**有：`port`（显式 `port: none` 是必须的，不写会被约定塞进一个端口）、`schedule`、`watch`，以及对自己所在组的依赖。都在读取时拒绝，而不是等到两个服务抢一个端口。
- `harness compose up --scale worker=4` 只改**这一轮**的份数：不写任何文件，catalog 还是它自己写的数字，下一次不带这个 flag 就按文件跑。

### 4.12 `x-*` 注解键

```yaml
x-generated-by: harness compose init
processes:
  agent:
    x-owner: platform
```

- 以 `x-` 开头的键会被保留下来，给读这个文件的**别的**工具用（编辑器、生成器、你自己写的脚本）。
- 别的未知键仍然会被报告成 `unknown field "…" (ignored)` 然后丢掉 —— 这正是 `resrtart: no` 这种拼错不会悄悄变成"保持默认行为"的原因。`compose init` 写文件时更严格：未知键直接拒绝写。

---

## 5. 常用配方

**只跑几个服务**（依赖在外面的就不写）：

```bash
harness compose up agent chat
```

**重建后再起**：

```bash
harness compose start --build agent       # 一次性
harness compose up                        # 前台
```

**起完就走，服务留着**（CI、批量任务）：

```bash
harness compose up --keep --no-tui
```

**盯着 JSON 做断言**：

```bash
harness compose ls -o json | jq '.[] | select(.summary != "running")'
```

**看某个服务的日志**：

```bash
harness compose logs agent --tail 100
harness compose logs agent -f --error
```

**只跑带某标签的一组**：

```bash
harness compose up --groups core
```

**只起一个，其它已经在跑**（不等它的依赖）：

```bash
harness compose up --no-deps agent
```

**一次性任务，成功才继续**：

```bash
harness compose run migrate -- --dry-run && harness compose start --build
```

**在别处按这个服务的环境跑脚本**：

```bash
harness compose exec agent -- sh -c 'psql "$DB_URL" -c "select 1"'
```

**临时多起几份压一压**（关掉就恢复）：

```bash
harness compose up --scale worker=6
```

**看某个服务解析后的端口和日志路径**：

```bash
harness compose config agent | yq '.catalog.processes.agent | {port, log_location, readiness_probe}'
```

---

## 6. 控制面与 `compose api`

一个正在跑的 `up` 会在 `~/.harness/run/<hash>.sock`（模式 0600）回答一个小的 HTTP 接口：

```bash
curl --unix-socket ~/.harness/run/<hash>.sock http://unix/v1/state
```

CLI 封装：

```bash
harness compose api                                  # 默认 /v1/state
harness compose api /v1/processes/agent
harness compose api /v1/processes/agent/log?tail=20
harness compose api -X POST /v1/processes/agent/restart
harness compose api /openapi.yaml                    # 完整接口文档
```

| 路由 | |
|---|---|
| `GET /v1/healthz` | 监管器还活着 |
| `GET /v1/state` | 整个项目，按依赖序 |
| `GET /v1/project` | 在监管什么、从什么时候开始、几个在跑、catalog schema 版本 |
| `GET /v1/graph` | 依赖图：节点、每条边的条件 |
| `GET /v1/groups` | catalog 给的标签（`--groups` 认的那些） |
| `GET /v1/processes[?group=]` | 扁平列表 |
| `GET /v1/processes/{name}` | 单个 |
| `GET /v1/processes/{name}/log?tail=N` | 最近的输出 |
| `DELETE /v1/processes/{name}/log` | 让监管器忘掉它记着的输出（**文件不动**） |
| `GET /v1/processes/{name}/ports` | 机器认为它在听哪些端口（和 catalog 说的可能不一样） |
| `POST /v1/processes/{name}/restart` | 重启一个（**返回时只是被接受**，不是已经回来） |
| `POST /v1/processes/{name}/stop` | 停一个（**返回时它确实已经停下**） |
| `POST /v1/processes/{name}/signal` | body `{"signal":"SIGUSR1"}`，发一个信号给整个进程组 |
| `POST /v1/processes/{name}/pause` · `/unpause` | 暂停 / 恢复 |
| `POST /v1/project/stop` | 全部停，逆依赖序 |
| `GET /v1/config` | catalog 视图，**不含任何环境变量** |
| `GET /v1/events` | WebSocket：先发一整份状态，之后每帧一个变化 |
| `GET /v1/processes/{name}/log/ws?tail=N` | WebSocket：先补上最近几行，再逐行推 |
| `GET /openapi.yaml` | 文档本身（漂移有测试盯着：路由和文档必须一致） |

两条 WebSocket 是给**程序**用的：别的工具、控制台、测试。`up` 自己的输出是给人读的（终端或 `--no-tui` 的管道），一个程序没有终端可读，而每秒轮询状态等于让它自己决定错过了什么。信号名是**严格解析**的（写错会报错并列出全部合法名），因为 wire 上的调用方是一个程序，用一个它没选的信号回答它是那种会杀掉进程的"帮忙"。

TCP 是可选的，而且**必须给 token**：

```bash
harness compose up --api --api-token "$(openssl rand -hex 16)"
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:8091/v1/state
```

不给 token 直接 `--api` 会拒绝启动；确实要裸奔得显式 `--api-insecure`，它会在 stderr 打一条警告。

**控制面不持有任何状态** —— 它读监管器的快照、把命令转发给它。没有 `up` 在跑时，`compose api` 会说"没有监管器在跑"，而其它命令会照旧从数据库读。

---

## 7. 排错

**`another harness compose up for X (pid N) is already running`**
同一个 checkout 已经有一个 `up`。`kill N`，或者给另一个 checkout 用 `--namespace`。锁是 advisory flock，进程被杀（哪怕是 `kill -9`）内核会自动释放，不会留下需要手工清理的残留。

**服务起来又立刻 `Error`，DETAIL 说 `restart is off`**
它崩了而 `restart` 是默认的 `no`。要它自己回来就写 `restart: on_failure`。

**`did not become ready within 45s; readiness probe failed`**
就绪探测没通过。前 30 行日志已经打在失败旁边了；通常是它的依赖没起来，或者 `port` 指错了 key（端口显示成 `noport` 就是这个）。

**`depends_on` 的下游显示 `Skipped`**
上游没到就绪就失败了。`DETAIL` 会说是哪个上游、等的是什么条件。

**`no service is in X (groups here: …)`**
`--groups` 写错了，或者那个 checkout 的 catalog 里没有任何 `group:`。

**`--tui needs a terminal on stdin and stderr`**
在管道或 CI 里跑，用 `--no-tui`。

**`start` 报 `cannot wait for a process to finish`**
catalog 里用了 `process_completed*` 条件，而 `start` 持有不了自己启动的进程。改用 `harness compose up`。

**端口显示 `noport`**
端口没能从服务自己的 config 里读出来。检查 `port` 的点号 key 是否真的存在于那个文件里，或者给个 `port_fallback`。

**状态显示 `unmanaged`**
端口上有人在听，但不是"这个 checkout 用这个二进制启动的"那个进程（手起的、旧脚本起的、或另一个 checkout 的副本）。

**"它到底为什么起不来"**
先 `harness compose run <service>` —— 前台跑它的命令，输出就在眼前，而且不重启。想知道它看到什么环境用 `compose exec`；想知道解析后的 catalog（包括约定补上的端口和探测）用 `compose config`。这三条就是"被监管的服务头几秒写在日志里、而日志要等"的答案。

**看板某一行显示 `paused`**
有人按过 `p`，或者 `compose pause` 过。进程还在内存里、端口还占着，只是不再被调度；按 `p` 或 `compose unpause` 继续。暂停期间**不监管**它（探测不算、文件不看），这是刻意的：否则探测必然失败、监管器会把它重启，暂停当场被撤销。

**看板某一行显示 `no output for 3m`**
进程在跑（可能是 `ready`），但两分钟没写过一行。`ready` 和"卡死"在其它字段上长得一样，这一句是唯一能分开它们的地方。不会因此重启它。

**`X would run as N replicas and has a port`**
`replicas > 1` 的进程必须显式写 `port: none`：N 份会抢同一个地址，而"什么都不说"会被约定塞进一个端口，所以沉默是唯一确定错的答案。`--scale` 同样受这条约束。

**`start` / `config` 报某个模板字段是 `<no value>`**
`{{.名字}}` 里的变量不在 `vars`（项目级 + 进程级）里。渲染成 `<no value>` 是刻意的：一个带它的路径一眼看得出来，静默变空看不出来。

**日志在哪**
`/tmp/onex-logs/<namespace>/<service>.log`。重启是 **append** 并插入 `=== restart #N at … (exit X after Ys) ===` 分隔行 —— crash-loop 时崩溃前那几行还在。

**状态存在哪**
`~/.harness/harness.db`：`local_services`（上次动作做了什么）、`local_service_runtime`（监管器现在看到什么）、`local_service_events`（动作流水）。

---

## 8. 从旧 schema 迁移

旧格式（`services:` 列表 + `overrides:` 映射 + `health:`/`stop:`/`start:`）**读取永久支持**，但它现在会在每次命令上打一行提示。要升到新格式：

```bash
harness compose init --migrate --dry-run      # 先看它要写什么
harness compose init --migrate                # 写；原件存为 .harness.yaml.v1.bak
harness compose init --migrate --namespace onex    # 另一个 checkout，按名字或路径
```

迁移在 YAML 节点树上做**结构化搬运**，所以**注释全部保留** —— 这类文件的注释就是读者要学的部分。它只会把缩进规范成两空格、吞掉顶层空行。

写完会打印迁移后的预览（用**那个 checkout 自己的**路径解析端口）。

`version: 2` 的文件会被拒绝（"already schema 2, nothing to do"）；`version` 比当前高的会被拒绝加载，而不是猜着读。
