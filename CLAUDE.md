# CLAUDE.md

`harness` 仓库 = 1 个 CLI + 6 个服务端，基于 onexstack 技术栈（Cobra / k8s cli-runtime / Clean Architecture）。

## 二进制
| 二进制 | 职责 |
|---|---|
| `harness` | CLI 脚手架：生成项目、追加 api/cmd/job/mq 资源、PRD 自主执行、semver 发布 |
| `oai-agent-apiserver` | LLM 网关：OpenAI 兼容 chat/completions、agent、mcp、skill、知识库、prompt、model |
| `oai-chat-apiserver` | 飞书/Lark 机器人 + IM 服务：聊天、鉴权、session/message、AI/命令 |
| `oai-jobserver` | 异步 job + cronjob 消费 |
| `oai-mqserver` | Kafka 消费者 |
| `oai-mcpserver` | MCP 工具服务器（stdio / SSE） |

## 架构
- CLI：`cmd/harness/main.go` → `internal/harness/cmd/cmd.go`（`NewDefaultharnessCommand`）
  - `internal/harness/{cmd,tpl,types,validation,semver,rag,prd,shell,chat,file,helper}`
  - 模板 `tpl/` 经确定性 zip 嵌入（`tplgen/assets.zip` + `//go:embed`），通过 `tpl.FS` 访问
- 服务端（每服务一套 Clean Architecture，Wire 注入）：
  `internal/<svc>/{handler,biz,store,model}` + `server.go`（`NewServer`）、`wire.go`/`wire_gen.go`
  - 依赖方向 handler → biz → store；biz 定义接口，store 实现

## Commands
- `make build` / `make format`
- 改 `internal/harness/tpl/` 后：`go generate ./internal/harness/tplgen/...`（重生成嵌入资源）
- 改 RAG 语料后：`go generate ./internal/harness/rag/builtin/...`
- 单测：`go test -v -run <Test> ./<pkg>`（禁止 `go test ./...`）
- 本地部署：`harness cmp start declserver controller-manager agent chat`（`cmp` 是 `compose` 的别名；服务目录见 `.harness.yaml`，`harness cmp list` 看状态，日志在 `/tmp/onex-logs/harness/`）
- 控制面基线（SRE/admin 名单）：`kubectl --kubeconfig ~/.harness/declserver.kubeconfig apply -f hack/rbac-bindings-seed.yaml`
- onexi mcp server启动命令：harness mcp --mcp-transport streamable-http

## 开发规范
- 写码前用 MCP 工具加载对应规范（`harness convention <sub>`，如 coding/error-return/logging/rest-api/architecture）
- 工具清单见 `.claude/commands/harness.md`；规范加载流程见 `.claude/skills/convention.md`
- 强制：复用 onexstack 包（`harness convention onexstack-reuse`）

## Token Guardrails
- 禁读：`internal/harness/tplgen/assets.zip`、`internal/harness/rag/builtin/vectors_gen.go`、`*.pb.go`、`go.sum`
- 规范按需加载：只调当前任务相关的单个 `convention_*`（合计约 440 KB，禁批量）
- 精简表达，探索输出管道过滤（`| grep`、`| head -n 20`）

## harness 后端服务配置
- oai-chat-apiserver 配置：/Users/colin/.harness/oai-chat-apiserver.yaml
- oai-agent-apiserver 配置：/Users/colin/.harness/oai-agent-apiserver.yaml

## 服务及资产清单
- harness 模版路径：/Users/colin/workspace/golang/src/code.feizaonet.com/zcloud/harness/internal/harness/tpl

## 依赖升级（`go get -u=patch ./...` 可安全执行）
本仓库现在能直接承接 `go get -u=patch ./...`，**无需手工回退**任何模块。下面三条是刻意的选择，改动前先看清楚：

- **k8s 栈固定为 `v0.38.0-alpha.2`**（api / apimachinery / client-go / cli-runtime / kubectl / component-base / component-helpers / metrics / streaming / code-generator）。
  v0.37.1 用 `structured-merge-diff/v6`，而当前的 `k8s.io/kube-openapi` 已改用 v7，两者混用会在 `apimachinery/pkg/util/managedfields/internal` 报类型不匹配。v0.38 目前**只有 alpha**，所以这是唯一的自洽组合；k8s v0.38 GA 后应尽快落回正式版。
- **onexstack 不得低于 `v1.0.5`**。
  v1.0.4 的 `pkg/options/nacos_options.go` 把 `nacos-sdk-go` v1 的 client 传给 kratos nacos registry，而当前 registry 已改用 `nacos-sdk-go/v2`，会报 `missing method BatchRegisterInstance`。v1.0.5 已按 v2 迁移（见该仓库 `fix(options): port the nacos registry to nacos-sdk-go/v2`）。
- **`github.com/feizaonet/cobrax` 用 `third_party/cobrax` 覆盖**（`go.mod` 里的 `replace`）。
  v0.0.1 的 `redirect_unix.go` 用了 `syscall.Dup2`，而 linux/arm64 没有这个符号，`make build.multiarch` 会在 `linux_arm64` 上失败；`execute.go` 还会丢弃布尔 `false`，导致 MCP 无法关闭默认开启的开关；
  并且会静默忽略未知参数（拼错 `with_otel` 就按默认值执行）。fork 修这三处（改用 `golang.org/x/sys/unix`、显式传 `--flag=false`、校验未知参数）。
  上游发版修复后删掉这条 `replace`，详见 `third_party/cobrax/LOCAL-PATCH.md`。

## 注意事项
- 请用中文回答
- 本机可能已经运行了某些服务，如果你需要连线测试，可以kill掉已运行的服务，启动你自己的服务进行测试
- 要求整个方案、实现从性能、扩展能力、功能、易用性、简洁性等方面做到极致，符合最佳实践
- 更新配置时，要同时更新  /Users/colin/.harness/<服务名字>.yaml 中的YAML文件和onex/configs/<服务名字>.yaml 下的YAML文件。不要遗漏或者只更新其中一个
- 我目前是采用本地部署，不需要构建和更新kubernees服务
- 所有跟声明式相关的变更、所有好的变更、优化，都要看看，是否有价值先更新harness create xxx 脚手架模版，然后再更新本仓库代码

## 测试凭证：
- 可用的 onex 平台的密钥：
  - 会员 AKSK：
    - AccessKey：ak-sqI7Licflh2eVl3dGGmP
    - SecretKey：sk-YvZuGgZinRYDc4kZORv8FACmre8VLaID
  - 非会员 AKSK：
    - AccessKey：ak-z815B2GHtFAoHc5RHLnX
    - SecretKey：sk-aUd0VUw8u4BjdaeI0SOZZAP2JWzNHVHr


