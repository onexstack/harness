# onexai Development Skills

## What is onexai

onexai is the CLI scaffolding tool for the [OneX](https://github.com/onexstack/onex) technology stack. It generates production-ready Go projects and can add REST API resources, CLI commands, async jobs, or message queue consumers to existing projects. All generated code follows the OneX Clean Architecture pattern (Handler → Biz → Store).

## Available MCP Tools

Use `onexai` MCP tools to accelerate development:

### Project Scaffolding & Resource Generation
- `onexai create api` — Create API resources
- `onexai create clitool` — Create a command-line tool (CLI) project
- `onexai create cmd` — Create a new CLI command
- `onexai create job` — Add async job handlers for specific resource kinds to an existing JobServer
- `onexai create jobserver` — Create an async job / cron job consumer project
- `onexai create mcp` — Create a new MCP tool namespace
- `onexai create mcpserver` — Create an MCP (Model Context Protocol) tool server project
- `onexai create mq` — Create MQ consumers
- `onexai create mqserver` — Create a message queue (Kafka) consumer project
- `onexai create project` — Create a new project from a YAML config file (requires onexstack.yaml)
- `onexai create quickstart` — Create a demo/example project for learning only (NOT for real applications)
- `onexai create webserver` — Create a REST API / web server project (primary command for web apps and APIs)
- `onexai create` — Create a new project

### Development Standards
- `onexai convention architecture` — Get Clean Architecture conventions: layered design, dependency rules, testability, and the miniblog reference implementation
- `onexai convention coding` — Get the full Go coding standard: formatting, naming, imports, functions, packages, testing, and best practices
- `onexai convention commit` — Get commit conventions: Conventional Commits format, branching strategy, and merge request guidelines
- `onexai convention dev-system` — Get the standardised development system design: the three-step methodology, convention catalog, and implementation strategy
- `onexai convention directory` — Get directory structure conventions: cmd/, internal/, pkg/ layout, naming, and file organisation rules
- `onexai convention error-return` — Get error return conventions: HTTP response patterns, semantic error codes, and error message security rules
- `onexai convention errorsx` — Get the ErrorX error package design: struct definition, API, error wrapping, and integration patterns
- `onexai convention id-generation` — Get ID generation conventions: resource ID format, reference ID patterns, and generation rules
- `onexai convention klog` — Get klog logging conventions for Kubernetes-ecosystem components: klog.InfoS/ErrorS, log levels, structured KObj/KRef usage
- `onexai convention logging` — Get mandatory logging rules: English-only, structured KV format, log levels, past tense, no sensitive data
- `onexai convention misc` — Get miscellaneous coding conventions: pointer handling with ptr package, avoiding unnecessary nil/empty checks
- `onexai convention onexstack` — Get the complete onexstack package catalog: all reusable packages with APIs, signatures, and usage patterns
- `onexai convention onexstack-reuse` — MANDATORY RULE: Always check and reuse onexstack/onexstack packages BEFORE writing any new code
- `onexai convention overview` — Get the complete index of Go development conventions with importance levels, recommended Go packages, and tools
- `onexai convention prd` — Get the PRD methodology: format, workflow, and best practices for AI-driven development
- `onexai convention rest-api` — Get REST API design conventions: URI naming, HTTP methods, versioning, error responses, and pagination
- `onexai convention scaffold` — Mandatory post-creation build steps after onexai create commands
- `onexai convention semver` — Get the pre-release version auto-generation rules used by onexai semver tag
- `onexai convention slog` — Get log/slog conventions: context-aware logging, flat key-value pairs, snake_case keys, sensitive data protection
- `onexai convention version` — Get semantic versioning conventions: MAJOR.MINOR.PATCH format, version bump rules, and onexai semver integration

### Knowledge Base Search
- `onexai rag` — Semantic search over the OneX knowledge base using RAG

### Release Management
- `onexai semver bump` — Bump the semantic version within files
- `onexai semver changelog` — Create or update a changelog with the latest semantic release
- `onexai semver check` — Check if a configuration file is valid
- `onexai semver release` — Release the next semantic version of a repository
- `onexai semver tag` — Tag a git repository with the next calculated semantic version
- `onexai semver` — Semantic versioning the easy way

### Utility Commands
- `onexai cleanup-zombies` — Clean up zombie processes for the current user
- `onexai prd done` — Mark a user story as done (or set its status)
- `onexai prd init` — Create a complete PRD workspace directory
- `onexai prd new` — Generate a standard PRD template
- `onexai prd next` — Return the next story to implement
- `onexai prd progress` — Read or append progress.md learnings for a PRD
- `onexai prd report` — Generate a comprehensive final report
- `onexai prd retry` — Reset a story for retry with logging
- `onexai prd run` — Run autonomous PRD execution loop
- `onexai prd status` — Parse a PRD file and return story status summary
- `onexai prd step` — Read or update workflow steps in progress.md
- `onexai prd verify` — Run verification checks for a user story
- `onexai version` — Print the client version information
- `onexai chat` — Enter interactive shell mode with command auto-completion
- `onexai options` — Print the list of flags inherited by all commands
- `onexai plugin list` — List all visible plugin executables on a user's PATH
- `onexai plugin` — Provides utilities for interacting with plugins
- `onexai addlicense` — Add license headers to source code files
- `onexai color` — Print colors supported by the current terminal
- `onexai cmd` — Create a new cobra sub-command
- `onexai emoji` — Display and search emoji characters with their codes
- `onexai sysload` — Display system load information for performance troubleshooting

## Development Workflow

A typical development flow with onexai:

**1. Scaffold the project**
```bash
onexai create webserver ./my-project --binary-name mb-apiserver --storage-type mysql --with-user
onexai create jobserver ./my-project --binary-name mb-jobserver --storage-type mysql
onexai create clitool ./my-project --binary-name mbctl
```

**2. Generate resources**
```bash
onexai create api --kinds post,comment --binary-name mb-apiserver
onexai create job --kinds post --binary-name mb-jobserver
onexai create cmd --kinds post-manage,user-manage --binary-name mbctl
```

**3. Develop with conventions**
```bash
# Before writing code, consult the relevant conventions
onexai convention coding          # Go coding standards
onexai convention error-return    # Error response format
onexai convention logging         # Logging rules
onexai convention rest-api        # REST API design
onexai convention architecture    # Clean Architecture pattern
onexai convention directory       # Directory layout
```

**4. Commit with conventional commits**
```bash
# Follow the commit convention
onexai convention commit
git commit -m "feat(post): add post creation API"
```

**5. Release**
```bash
onexai semver tag      # Tag the release
onexai semver release  # Full release pipeline
```

## Key Conventions Reference

When developing with onexai-generated projects, always follow these conventions.
Use `onexai convention <name>` to retrieve the full document.

### ⚠️ Mandatory

| Convention | Command | Summary |
|-----------|---------|---------|
| Error Return Conventions | `onexai convention error-return` | Error Return Conventions |
| ErrorX Package Design | `onexai convention errorsx` | ErrorX Package Design |
| KLog Conventions | `onexai convention klog` | KLog Conventions |
| Logging Conventions | `onexai convention logging` | Logging Conventions |
| Miscellaneous Conventions | `onexai convention misc` | Miscellaneous Conventions |
| OneXStack Package Catalog | `onexai convention onexstack` | OneXStack Package Catalog |
| OneXStack Reuse-First Principle | `onexai convention onexstack-reuse` | OneXStack Reuse-First Principle |
| Go Conventions Overview | `onexai convention overview` | Go Conventions Overview |
| REST API Conventions | `onexai convention rest-api` | REST API Conventions |
| Scaffold Post-Creation Steps | `onexai convention scaffold` | Scaffold Post-Creation Steps |
| Slog Conventions | `onexai convention slog` | Slog Conventions |

### Recommended

| Convention | Command | Summary |
|-----------|---------|---------|
| Architecture Conventions | `onexai convention architecture` | Architecture Conventions |
| Go Coding Standard | `onexai convention coding` | Go Coding Standard |
| Directory Structure Conventions | `onexai convention directory` | Directory Structure Conventions |
| ID Generation Conventions | `onexai convention id-generation` | ID Generation Conventions |
| PRD Methodology | `onexai convention prd` | PRD Methodology |

### Reference

| Convention | Command | Summary |
|-----------|---------|---------|
| Commit Conventions | `onexai convention commit` | Commit Conventions |
| Development System Design | `onexai convention dev-system` | Development System Design |
| Semver Pre-release Rules | `onexai convention semver` | Semver Pre-release Rules |
| Versioning Conventions | `onexai convention version` | Versioning Conventions |

## When to Use Each Tool

| Scenario | Command |
|----------|---------|
| "I need to create a new web API service" | `onexai create webserver` |
| "I need to add a new REST resource (e.g., orders)" | `onexai create api --kinds order` |
| "I need background job processing" | `onexai create jobserver` + `create job` |
| "I need a CLI admin tool" | `onexai create clitool` |
| "I need to check Go coding standards" | `onexai convention coding` |
| "I need to design a REST API" | `onexai convention rest-api` |
| "I need the correct error response format" | `onexai convention error-return` |
| "I need to know the logging rules" | `onexai convention logging` |
| "I want to search all conventions at once" | `onexai rag "my question"` |
| "I need to release a new version" | `onexai semver tag` |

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
onexai create api --kinds order --binary-name mb-apiserver
```
This generates: proto, handler, validation, conversion, store, biz, model, and errno files — all wired together automatically.

## PRD-Driven Autonomous Development

Execute a Product Requirements Document (PRD) autonomously from start to finish:

```bash
# Create a complete PRD workspace
onexai prd init ./my-project --name "Blog API"

# After filling in user stories, run the autonomous execution loop
onexai prd run ./my-project/prd.md
```

`prd run` spawns a Claude Code agent for each story in sequence:
- Each iteration has a fresh context window but inherits learnings
- Automatic crash retry (3x with backoff) + watchdog timeout
- Breakpoint resume: re-run the same command after interruption
- Story-level Workflow tracking: 5-step checkboxes per story
- Final report with story summary, patterns, and retry stats

Manual control tools (for debugging or step-by-step execution):
- `onexai prd status <prd.md>` — overall completion status
- `onexai prd next <prd.md> --with-context` — next story + patterns
- `onexai prd step <prd.md> --story ID` — read workflow steps
- `onexai prd step <prd.md> --story ID --done N` — mark step done
- `onexai prd verify <prd.md> --story ID` — run quality checks
- `onexai prd retry <prd.md> --story ID` — reset for retry
- `onexai prd report <prd.md>` — generate final report
