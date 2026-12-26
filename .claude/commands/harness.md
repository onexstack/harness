# harness Development Skills

## What is harness

harness is the CLI scaffolding tool for the [OneX](https://github.com/onexstack/onex) technology stack. It generates production-ready Go projects and can add REST API resources, CLI commands, async jobs, or message queue consumers to existing projects. All generated code follows the OneX Clean Architecture pattern (Handler → Biz → Store).

## Quota Gate（额度门控）

`standard`、`create`、`convention`、`mcp` 的**每一次叶子执行**都先向平台记账：
`POST /v1/usage/consume`（metric = `agent`，amount = 1，note = 命令路径），平台同意才运行。

### 谁能用

平台档位（`content.tiers.included_quota`）：

| 档位 | agent 额度 | 设备（AK/SK） |
|---|---|---|
| `free`（免费版） | **200 次，累计不重置** | 1 台 |
| `vip`（会员） | 不限（按月窗口） | 2 台 |

所以**免费用户也能用 CLI**：只要在控制台「密钥管理」创建一把密钥（免费档允许 1 把），
写进 `~/.harness/harness.yaml`，用到 200 次为止。额度记在平台的 `agent.usage_record` 里，
删本地数据库、换机器都不会重置。

### 行为

| 情况 | 结果 |
|---|---|
| 未配置 AK/SK | 拒绝，并提示去控制台创建密钥（**不发请求**） |
| 平台 200 | 放行；剩余 ≤ 20 次时在 stderr 提示 |
| 平台 429（`TierRateLimited`） | 拒绝："AI 调用额度已用尽（免费版 200 次累计）" |
| 平台 401 / AK/SK 被拒 | 拒绝："凭据被平台拒绝" |
| 平台 403 `MachineScope` | 拒绝："平台未向机器凭据开放该路由"（部署配置问题） |
| 平台不可达 / 5xx / 超时 | **拒绝**（fail-closed） |

- 计数单位是**叶子命令执行**：父命令（`harness create`、`standard config`）与
  `--help` 都不计。
- `harness mcp` 启动记一次；每个 MCP 工具调用是子进程，各自再记一次；
  非门控工具（`sysload`、`compose`、`cleanup-zombies` 等）不记。
- 令牌缓存 10 分钟，正常情况下每次执行只有一次 HTTP 往返。
- **离线不可用**：这是 fail-closed 的代价。
- CLI 的脚手架调用与聊天助教**共用同一份 agent 额度**。

### 已移除

`--metered`、`HARNESS_METERED`、`HARNESS_QUOTA_ENDPOINT`、`HARNESS_TOKEN` 都不再
生效；仍带 `--metered` 的脚本会报 `unknown flag`。

## Available MCP Tools

Use `harness` MCP tools to accelerate development:

### Project Scaffolding & Resource Generation
- `harness create api` — Create API resources
- `harness create clitool` — Create a command-line tool (CLI) project
- `harness create cmd` — Create a new CLI command
- `harness create console` — Create a modern Web frontend project (micro-frontend monorepo)
- `harness create job` — Add async job handlers for specific resource kinds to an existing JobServer
- `harness create jobserver` — Create an async job / cron job consumer project
- `harness create mcp` — Create a new MCP tool namespace
- `harness create mcpserver` — Create an MCP (Model Context Protocol) tool server project
- `harness create micro` — Create a micro-frontend sub-application for an existing Web console project
- `harness create mq` — Create MQ consumers
- `harness create mqserver` — Create a message queue (Kafka) consumer project
- `harness create project` — Create a new project from a YAML config file (requires onexstack.yaml)
- `harness create quickstart` — Create a demo/example project for learning only (NOT for real applications)
- `harness create webserver` — Create a REST API / web server project (primary command for web apps and APIs)
- `harness create` — Create a new project

### Development Standards
- `harness convention architecture` — Get Clean Architecture conventions: layered design, dependency rules, testability, and the miniblog reference implementation
- `harness convention coding` — Get the full Go coding standard: formatting, naming, imports, functions, packages, testing, and best practices
- `harness convention code-quality` — MANDATORY: ptr.From/FromOr instead of nil guards, no redundant defensive checks, no meaningless strings.TrimSpace, protobuf @gotags and thin handlers
- `harness convention commit` — Get commit conventions: Conventional Commits format, branching strategy, and merge request guidelines
- `harness convention dev-system` — Get the standardised development system design: the three-step methodology, convention catalog, and implementation strategy
- `harness convention directory` — Get directory structure conventions: cmd/, internal/, pkg/ layout, naming, and file organisation rules
- `harness convention error-return` — Get error return conventions: HTTP response patterns, semantic error codes, and error message security rules
- `harness convention errorsx` — Get the ErrorX error package design: struct definition, API, error wrapping, and integration patterns
- `harness convention id-generation` — Get ID generation conventions: resource ID format, reference ID patterns, and generation rules
- `harness convention klog` — Get klog logging conventions for Kubernetes-ecosystem components: klog.InfoS/ErrorS, log levels, structured KObj/KRef usage
- `harness convention logging` — Get mandatory logging rules: English-only, structured KV format, log levels, past tense, no sensitive data
- `harness convention misc` — Retired: use `harness convention code-quality` for pointer handling, defensive checks, TrimSpace, and protobuf tags
- `harness convention onexstack` — Get the complete onexstack package catalog: all reusable packages with APIs, signatures, and usage patterns
- `harness convention onexstack-reuse` — MANDATORY RULE: Always check and reuse onexstack/onexstack packages BEFORE writing any new code
- `harness convention overview` — Get the complete index of Go development conventions with importance levels, recommended Go packages, and tools
- `harness convention prd` — Get the PRD methodology: format, workflow, and best practices for AI-driven development
- `harness convention rest-api` — Get REST API design conventions: URI naming, HTTP methods, versioning, error responses, and pagination
- `harness convention scaffold` — Mandatory post-creation build steps after harness create commands
- `harness convention semver` — Get the pre-release version auto-generation rules used by harness semver tag
- `harness convention slog` — Get log/slog conventions: context-aware logging, flat key-value pairs, snake_case keys, sensitive data protection
- `harness convention version` — Get semantic versioning conventions: MAJOR.MINOR.PATCH format, version bump rules, and harness semver integration
- `harness convention web-frontend` — Get the web frontend standards: React 19 + Rsbuild + Wujie micro-frontend, monorepo layout, naming, components, stores, routing, i18n, styling, and commit rules

### Knowledge Base Search
- `harness rag` — Semantic search over the OneX knowledge base using RAG

### Release Management
- `harness semver bump` — Bump the semantic version within files
- `harness semver changelog` — Create or update a changelog with the latest semantic release
- `harness semver check` — Check if a configuration file is valid
- `harness semver release` — Release the next semantic version of a repository
- `harness semver tag` — Tag a git repository with the next calculated semantic version
- `harness semver` — Semantic versioning the easy way

### Utility Commands
- `harness addlicense` — Add license headers to source code files
- `harness color` — Print colors supported by the current terminal
- `harness prd done` — Mark a user story as done (or set its status)
- `harness prd init` — Create a complete PRD workspace directory
- `harness prd new` — Generate a standard PRD template
- `harness prd next` — Return the next story to implement
- `harness prd progress` — Read or append progress.md learnings for a PRD
- `harness prd report` — Generate a comprehensive final report
- `harness prd retry` — Reset a story for retry with logging
- `harness prd run` — Run autonomous PRD execution loop
- `harness prd status` — Parse a PRD file and return story status summary
- `harness prd step` — Read or update workflow steps in progress.md
- `harness prd verify` — Run verification checks for a user story
- `harness sysload` — Display system load information for performance troubleshooting
- `harness chat` — Enter interactive shell mode with command auto-completion
- `harness cleanup-zombies` — Clean up zombie processes for the current user
- `harness cmd` — Create a new cobra sub-command
- `harness plugin list` — List all visible plugin executables on a user's PATH
- `harness plugin` — Provides utilities for interacting with plugins
- `harness emoji` — Display and search emoji characters with their codes
- `harness options` — Print the list of flags inherited by all commands
- `harness version` — Print the client version information

## Development Workflow

A typical development flow with harness:

**1. Scaffold the project**
```bash
harness create webserver ./my-project --binary-name mb-apiserver --storage-type mysql --with-user
harness create jobserver ./my-project --binary-name mb-jobserver --storage-type mysql
harness create clitool ./my-project --binary-name mbctl
```

**2. Generate resources**
```bash
harness create api --kinds post,comment --binary-name mb-apiserver
harness create job --kinds post --binary-name mb-jobserver
harness create cmd --kinds post-manage,user-manage --binary-name mbctl
```

**3. Develop with conventions**
```bash
# Before writing code, consult the relevant conventions
harness convention coding          # Go coding standards
harness convention error-return    # Error response format
harness convention logging         # Logging rules
harness convention rest-api        # REST API design
harness convention architecture    # Clean Architecture pattern
harness convention directory       # Directory layout
```

**4. Commit with conventional commits**
```bash
# Follow the commit convention
harness convention commit
git commit -m "feat(post): add post creation API"
```

**5. Release**
```bash
harness semver tag      # Tag the release
harness semver release  # Full release pipeline
```

## Key Conventions Reference

When developing with harness-generated projects, always follow these conventions.
Use `harness convention <name>` to retrieve the full document.

### ⚠️ Mandatory

| Convention | Command | Summary |
|-----------|---------|---------|
| Error Return Conventions | `harness convention error-return` | Error Return Conventions |
| ErrorX Package Design | `harness convention errorsx` | ErrorX Package Design |
| KLog Conventions | `harness convention klog` | KLog Conventions |
| Logging Conventions | `harness convention logging` | Logging Conventions |
| Code Quality & Signal Hygiene | `harness convention code-quality` | Code Quality & Signal Hygiene |
| Miscellaneous Conventions (Retired) | `harness convention misc` | Retired: use code-quality |
| OneXStack Package Catalog | `harness convention onexstack` | OneXStack Package Catalog |
| OneXStack Reuse-First Principle | `harness convention onexstack-reuse` | OneXStack Reuse-First Principle |
| Go Conventions Overview | `harness convention overview` | Go Conventions Overview |
| REST API Conventions | `harness convention rest-api` | REST API Conventions |
| Scaffold Post-Creation Steps | `harness convention scaffold` | Scaffold Post-Creation Steps |
| Slog Conventions | `harness convention slog` | Slog Conventions |

### Recommended

| Convention | Command | Summary |
|-----------|---------|---------|
| Architecture Conventions | `harness convention architecture` | Architecture Conventions |
| Go Coding Standard | `harness convention coding` | Go Coding Standard |
| Directory Structure Conventions | `harness convention directory` | Directory Structure Conventions |
| ID Generation Conventions | `harness convention id-generation` | ID Generation Conventions |
| PRD Methodology | `harness convention prd` | PRD Methodology |

### Reference

| Convention | Command | Summary |
|-----------|---------|---------|
| Commit Conventions | `harness convention commit` | Commit Conventions |
| Development System Design | `harness convention dev-system` | Development System Design |
| Semver Pre-release Rules | `harness convention semver` | Semver Pre-release Rules |
| Versioning Conventions | `harness convention version` | Versioning Conventions |

## When to Use Each Tool

| Scenario | Command |
|----------|---------|
| "I need to create a new web API service" | `harness create webserver` |
| "I need to add a new REST resource (e.g., orders)" | `harness create api --kinds order` |
| "I need background job processing" | `harness create jobserver` + `create job` |
| "I need a CLI admin tool" | `harness create clitool` |
| "I need to check Go coding standards" | `harness convention coding` |
| "I need to design a REST API" | `harness convention rest-api` |
| "I need the correct error response format" | `harness convention error-return` |
| "I need to know the logging rules" | `harness convention logging` |
| "I want to search all conventions at once" | `harness rag "my question"` |
| "I need to release a new version" | `harness semver tag` |

## OneX Architecture Pattern

Generated projects follow **Clean Architecture** with three layers:

```
┌─────────────────────────────────┐
│  Handler Layer (HTTP/gRPC)       │  ← Request parsing, response formatting
│  internal/<app>/handler/         │
├─────────────────────────────────┤
│  Biz Layer (Business Logic)      │  ← Core domain logic, workflows
│  internal/<app>/biz/v1/          │
├─────────────────────────────────┤
│  Store Layer (Data Access)       │  ← Database operations, caching
│  internal/<app>/store/           │
└─────────────────────────────────┘
```

**Key principles:**
- Inner layers never depend on outer layers
- All interfaces defined at the biz layer, implemented at the store layer
- Dependency injection via Google Wire
- Models live in `internal/<app>/model/`
- Proto definitions in `pkg/api/<app>/v1/`

**Adding a new resource (e.g., "order"):**
```bash
harness create api --kinds order --binary-name mb-apiserver
```
This generates: proto, handler, validation, conversion, store, biz, model, and errno files — all wired together automatically.

## PRD-Driven Autonomous Development

Execute a Product Requirements Document (PRD) autonomously from start to finish:

```bash
# Create a complete PRD workspace
harness prd init ./my-project --name "Blog API"

# After filling in user stories, run the autonomous execution loop
harness prd run ./my-project/prd.md
```

`prd run` spawns a Claude Code agent for each story in sequence:
- Each iteration has a fresh context window but inherits learnings
- Automatic crash retry (3x with backoff) + watchdog timeout
- Breakpoint resume: re-run the same command after interruption
- Story-level Workflow tracking: 5-step checkboxes per story
- Final report with story summary, patterns, and retry stats

Manual control tools (for debugging or step-by-step execution):
- `harness prd status <prd.md>` — overall completion status
- `harness prd next <prd.md> --with-context` — next story + patterns
- `harness prd step <prd.md> --story ID` — read workflow steps
- `harness prd step <prd.md> --story ID --done N` — mark step done
- `harness prd verify <prd.md> --story ID` — run quality checks
- `harness prd retry <prd.md> --story ID` — reset for retry
- `harness prd report <prd.md>` — generate final report
