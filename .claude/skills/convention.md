# Go Convention-Guided Coding (Harness AI Coding)

## Purpose

This skill tells you which convention documents to load before writing Go
code, so your output follows the OneX team's established standards.  Always
load the relevant conventions **before** generating code — this is **Harness
AI Coding**: the conventions constrain and guide the output, producing
higher-quality, team-compatible code.

## When To Use Convention Tools

Invoke the convention tools when:
- Writing new Go code (functions, packages, tests)
- Designing a REST API endpoint
- Setting up logging or error handling
- Creating a new project or adding resources to an existing one
- Reviewing Go code for compliance
- Writing commit messages or branching
- Making architecture decisions
- Learning the project methodology and design philosophy

## Recommended Workflow

### Overview: Finding vs. Fetching

There are two complementary paths to convention content:

| Path | Tool | Purpose | Returns |
|---|---|---|---|
| **RAG (Find)** | `harness ai rag "<query>"` | Semantic search — discover WHICH conventions are relevant to a topic | Chunks + `fetch_command` field |
| **Convention (Fetch)** | `harness convention <subcommand>` | Full-text retrieval — get the COMPLETE convention document | Entire document |

**Key insight:** RAG results include a `fetch_command` field that tells you
exactly which `harness convention <subcommand>` to call to get the **full**
document text.  RAG returns partial, scored chunks — `fetch_command` gives you
the complete document.

### Step 0: RAG-first discovery (推荐首选)

When you are unsure which conventions apply, or the user asks a broad question
about Go development standards, **start with RAG**:

```
harness ai rag "How should I handle errors in Go REST APIs?"
```

The RAG result will include a `fetch_command` field like:
```
fetch_command: harness convention error-return
```

**After receiving RAG results that are relevant, invoke the `fetch_command`**
to get the full convention document.  This creates a closed loop:
- **RAG** tells you WHERE to look
- **Convention** gives you the COMPLETE rules

**IMPORTANT:** In RAG results, the `fetch_command` field is your authoritative
source for how to fetch the full document.  Do NOT guess or construct convention
commands from the Source path — always use the `fetch_command` exactly as
provided.

### Step 1: Get the overview (路由索引)

First, call `harness convention overview` to get the **routable conventions
index**.  This index is machine-readable: every convention entry includes the
exact `harness convention <subcommand>` invocation you should call to fetch
its full text.  Treat the overview as your **routing table** — look up the
convention you need, note the command, and invoke that command in Step 2.

**IMPORTANT:** Do NOT attempt to access any external URLs from the overview.
All convention documents are accessible ONLY through the `harness convention`
commands listed in the index.  If a document has no corresponding convention
subcommand, it is not yet available — skip it and proceed with the available
ones.

### Step 2: Load task-specific conventions

> **MCP tool naming rule:** the tool name is `convention_<subcommand>` — hyphens
> in the subcommand are **preserved**; only the space between `convention` and
> the subcommand becomes `_`. So the `error-return` convention is the tool
> `convention_error-return` (CLI form: `harness convention error-return`).
> Never rewrite `-` as `_` in the subcommand.

**Writing any Go code (always start here):**
→ `convention_coding` — full Go coding standard: formatting, naming, imports, functions, packages, testing

**Core Principles (check before writing any new code):**
→ `convention_onexstack-reuse` — MANDATORY: check and reuse onexstack packages before writing new code
→ `convention_onexstack` — complete onexstack package catalog: APIs, signatures, usage

**Error handling:**
→ `convention_error-return` — HTTP response patterns, semantic codes, message security
→ `convention_errorsx` — ErrorX struct definition, wrapping, helpers

**Logging:**
→ `convention_logging` — mandatory rules (English, KV, levels, past tense, no Fatal)
→ `convention_slog` — log/slog: context-aware, flat key-value pairs, snake_case keys
→ `convention_klog` — klog for k8s-ecosystem components (InfoS/ErrorS, levels, KObj/KRef)

**REST API & gRPC:**
→ `convention_rest-api` — URI naming, HTTP methods, versioning, pagination
→ `convention_grpc` — proto organization, interceptors, status errors, TLS/mTLS

**Web server (only `harness create webserver` projects or services with a Handler → Biz → Store layout):**
→ `convention_webserver` — component boundaries, layering, wiring, config, clientset, Handler/Biz/Store/Model/API rules, asyncstore, new-resource SOP

**Project structure & architecture:**
→ `convention_architecture` — Clean Architecture layers, dependency rules
→ `convention_directory` — cmd/internal/pkg layout, naming rules
→ `convention_dependency-injection` — constructor injection, wire/dig/fx, composition root

**Commits, versioning & CI:**
→ `convention_commit` — Conventional Commits format, branching strategy
→ `convention_version` — SemVer MAJOR.MINOR.PATCH, bump rules
→ `convention_semver` — pre-release auto-generation rules
→ `convention_ci` — CI/CD pipelines, lint, SAST, coverage, GoReleaser

**Project scaffolding & tooling:**
→ `convention_scaffold` — mandatory post-creation build steps
→ `convention_id-generation` — resource ID format and rules

**Methodology & design (for project leads and architects):**
→ `convention_dev-system` — three-step methodology (规范→标准→工具)
→ `convention_prd` — PRD methodology: format, workflow, best practices

**Other coding standards (load the one relevant to your task):**
→ `convention_structs-interfaces` — small interfaces, consumer-side definition
→ `convention_data-structures` — slice/map preallocation, builders, generics
→ `convention_context` — cancellation, deadlines, value propagation
→ `convention_concurrency` — goroutine ownership, channel patterns, race avoidance
→ `convention_database` — transactions, connection management, migrations
→ `convention_design-patterns` — functional options, error flow, resource management; 模式选型决策表（构造/并发/解耦/弹性 → 模式）+ 强制规则 + 58 模式 RAG 参考
→ `convention_dependency-management` — go.mod, version selection, vuln scanning
→ `convention_documentation` — godoc, README, CHANGELOG, Example tests
→ `convention_benchmark` — b.Loop, benchstat, profile-from-benchmark
→ `convention_cli` — command structure, flags, config layering, exit codes
→ `convention_cobra` — command tree, RunE hooks, Args validators
→ `convention_lint` — linter setup, static analysis, CI integration
→ `convention_viper` — layered precedence, env binding, hot reload
→ `convention_safety` — nil traps, panic prevention, defensive coding
→ `convention_security` — input validation, injection prevention, secure defaults
→ `convention_testing` — table-driven tests, coverage, test naming
→ `convention_testify` — assert/require, mock expectations, suite lifecycle
→ `convention_performance` — profile first, allocation reduction, GC tuning
→ `convention_modernize` — deprecated migrations, stdlib upgrades
→ `convention_refactoring` — coverage-adaptive, tool-driven transforms
→ `convention_troubleshooting` — root cause methodology, pprof, race detection
→ `convention_observability` — metrics, tracing, three-pillar model
→ `convention_code-quality` — ptr.From/FromOr vs nil guards, defensive checks, TrimSpace, protobuf @gotags
→ `convention_misc` — retired; redirects to code-quality

### Step 3: Apply the conventions

When generating code:
- **强制 (Mandatory)** rules: apply unconditionally, no exceptions
- **建议 (Recommended)** rules: apply unless there is a reasoned alternative
  (document the rationale)
- **参考 (Reference)** rules: use as guidance, adapt to the specific context

### Step 4: Verify compliance

After generating code, scan for violations before presenting to the user:
- Error messages in English?
- Logging structured (key=value) with past tense?
- REST URI paths lowercase, nouns in plural, hyphens (no underscores)?
- Import groups separated (stdlib / third-party / internal)?
- Directory structure following cmd/internal/pkg layout?
- Commit messages in Conventional Commits format?
- Using ErrorX package for error handling?
