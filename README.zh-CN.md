# harness

`harness` 是 [onexai](https://github.com/onexstack/onexai) 的私有开发者 CLI，
刻意不包含在开源服务端仓库中。

## 能力

- 生成项目与资源（`create project|api|cmd|crd|controller|...`）；
- 本地服务编排（`compose build|start|stop|list|logs`）；
- 把命令树暴露为 MCP Server（`harness mcp`）；
- 驱动 PRD 流程与规范审查；
- 终端聊天/房间客户端与本地诊断。

## 构建

```bash
make build                        # _output/platforms/<os>/<arch>/harness
make build PLATFORM=linux_amd64   # 只交叉编译一个平台
make build.multiarch              # 编译 $(PLATFORMS) 里的所有平台
make test                         # -race -cover -shuffle -short
make install                      # go install ./cmd/harness
make help                         # 查看全部 target 与参数
```

本模块依赖公开的 harness 模块：

```go
require github.com/onexstack/onexai vX.Y.Z
```

开发期可用本地 `replace` 指向 harness checkout。`replace` 不具备传递性，因此本模块
自带 `third_party/cobrax` 与 `third_party/grpc-go-polaris` 的副本。

## 目录

```text
cmd/harness/          入口
internal/harness/      CLI 实现
third_party/          可复现构建所需的补丁依赖
```

## 命名

工具名为 `harness`，不保留旧名兼容。环境变量统一使用 `HARNESS_*` 前缀，所有本机
状态位于 `.harness/` 下（`.harness.yaml`、`~/.harness/harness.yaml`、
`~/.harness/harness.db`）。`github.com/onexstack/onexai` 指的是上游产品，故意保留
不变。
