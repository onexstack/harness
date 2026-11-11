---
use: lint
title: Linting Conventions
short: 'Get Go linting conventions: linter setup, static analysis, and CI integration'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Linting Conventions (Go 代码检查规范)

Linting is the first line of defense against common bugs, style violations, and performance issues. A well-configured linter setup catches problems at development time that would otherwise surface in code review or — worse — in production.

## Why Linting Conventions Matter

| Problem | Description |
|---|---|
| Inconsistent code style | Different contributors format code differently, creating noisy diffs |
| Missed bugs | nil dereferences, unchecked errors, resource leaks go undetected |
| Wasted review time | Reviewers spend time pointing out mechanical issues instead of architectural ones |
| Security vulnerabilities | SQL injection, hardcoded secrets, crypto weaknesses not caught early |

---

## Core Configuration (建议)

### Recommended `.golangci.yml`

The OneX project uses `golangci-lint` as the standard linter. All projects should include a `.golangci.yml` at the repository root.

Key linter categories:

| Category | Linters | Purpose |
|---|---|---|
| **Correctness** | `govet`, `staticcheck`, `errcheck`, `ineffassign` | Catch bugs, unchecked errors, dead code |
| **Style** | `gofmt`, `goimports`, `revive`, `gocritic` | Enforce formatting and idiomatic Go |
| **Complexity** | `gocyclo`, `funlen`, `cyclop` | Limit function/file complexity |
| **Performance** | `prealloc`, `bodyclose`, `sqlclosecheck` | Detect allocation and resource issues |
| **Security** | `gosec`, `noctx`, `errname` | Prevent common security vulnerabilities |

---

## nolint Directives

When suppressing a lint warning, always specify the linter name and a justification:

```go
// ✓ Good — justified suppression
//nolint:gocyclo // complexity is necessary due to business rule branching
func ComplexBusinessLogic(input Input) (Output, error) { ... }

// ✗ Bad — blanket suppression, no justification
//nolint
func Foo() { ... }
```

---

## CI Integration

```yaml
# GitHub Actions example
lint:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4
    - uses: golangci/golangci-lint-action@v6
      with:
        version: latest
        args: --timeout=5m
```

---

## Key Linting Rules (强制)

| Rule | Linter | Details |
|---|---|---|
| No unchecked errors | `errcheck` | All error returns must be checked or explicitly ignored with `_` |
| No unused variables | `ineffassign` | Unused assignments are a code smell |
| Use context-aware functions | `noctx` | HTTP requests, DB queries must pass context |
| Close HTTP response bodies | `bodyclose` | Unclosed response bodies leak connections |
| Close SQL rows | `sqlclosecheck` | Unclosed rows leak database connections |
| Check type assertions | `govet` | Comma-ok pattern prevents panics |
| Avoid `math/rand` for security | `gosec` | Use `crypto/rand` for tokens, keys |
| Go 1.22+ loop variable semantics | `exportloopref` | No need for `item := item` in Go 1.22+ |

---

## Auto-Fix

Many lint violations can be fixed automatically:

```bash
# Auto-fix formatting issues
golangci-lint run --fix ./...

# Format code
gofmt -w ./...
goimports -w ./...
```

---

## Legacy Codebase Adoption

For existing projects, use `--new-from-rev` to only lint new/changed code:

```bash
# Lint only changes since the main branch
golangci-lint run --new-from-rev=origin/master ./...
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Blank `//nolint` without linter name | Always specify the linter: `//nolint:gocyclo` |
| No `.golangci.yml` in repo | Add a project-wide configuration |
| Linting not in CI | Add lint step to CI pipeline |
| Ignoring lint output | Treat lint failures as build failures |

> **Level:** 建议 (Recommended). Linting catches bugs before they reach review. All new projects should include golangci-lint configuration and CI integration.
