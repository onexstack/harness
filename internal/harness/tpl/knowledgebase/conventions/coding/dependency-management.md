---
use: dependency-management
title: Dependency Management Conventions
short: 'Get dependency management conventions: go.mod, version selection, and vulnerability scanning'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Dependency Management Conventions (Go 依赖管理规范)

Go modules (`go.mod`) provide reproducible builds, version selection, and vulnerability scanning. Proper dependency management prevents version conflicts, security vulnerabilities, and unexpected breaking changes.

## Why Dependency Management Conventions Matter

| Problem | Description |
|---|---|
| Version conflicts | Incompatible transitive dependencies cause build failures |
| Security vulnerabilities | Known CVEs in dependencies go undetected |
| Stale dependencies | Outdated packages miss bug fixes and performance improvements |
| Unvetted dependencies | Adding packages without review introduces supply chain risk |
| Binary bloat | Unused or oversized dependencies inflate binary size |

---

## Core Principles (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Use `go mod tidy` regularly | Removes unused dependencies and adds missing ones |
| 2 | Run `govulncheck` in CI | Catch known vulnerabilities before they reach production |
| 3 | Review new dependencies before adding | Check license, maintenance status, vulnerability history |
| 4 | Use `go.sum` and commit it | Ensures reproducible builds across all environments |
| 5 | Do NOT vendor dependencies | Use Go module proxy (default) unless air-gapped |
| 6 | Use `go.work` for multi-module repos | Avoids `replace` directives for local modules |
| 7 | Prefer onexstack packages over third-party | `onexstack-reuse-principle.md` — always check onexstack first |
| 8 | Do NOT commit breaking changes without version bumps | Follow SemVer for library packages |

---

## Everyday Commands

```bash
# Add a dependency
go get github.com/example/package@v1.2.3
go get github.com/example/package@latest

# Upgrade all dependencies
go get -u ./...

# Remove unused dependencies
go mod tidy

# Verify checksums
go mod verify

# List available upgrades
go list -m -u all
```

---

## Vulnerability Scanning

```bash
# Scan for known vulnerabilities (mandatory in CI)
go tool govulncheck ./...

# Install govulncheck
go install golang.org/x/vuln/cmd/govulncheck@latest
```

---

## Go Workspaces (`go.work`)

For multi-module repositories, use a `go.work` file instead of `replace` directives:

```
// go.work
go 1.22

use (
    ./cmd/server
    ./pkg/shared
    ./api/proto
)
```

```go
// ✗ Bad — replace directive for local modules
// (in go.mod)
replace github.com/myorg/shared => ../pkg/shared

// ✓ Good — go.work handles local module resolution
// The workspace file is developer-local and should be in .gitignore
```

---

## Tool Management (Go 1.24+)

Go 1.24+ supports `tool` directives in `go.mod` for tracking tool dependencies:

```
// go.mod
go 1.24

tool (
    golang.org/x/vuln/cmd/govulncheck
    github.com/golangci/golangci-lint/v2/cmd/golangci-lint
)
```

For Go <1.24, use a `tools.go` pattern.

---

## Automated Dependency Updates

Use Dependabot or Renovate to automate dependency updates:

```yaml
# .github/dependabot.yml
version: 2
updates:
  - package-ecosystem: "gomod"
    directory: "/"
    schedule:
      interval: "weekly"
    open-pull-requests-limit: 10
```

---

## Dependency Auditing

Before adding a new dependency, evaluate:
- [ ] Is the capability already provided by `onexstack/onexstack`?
- [ ] Is the capability already in the Go standard library?
- [ ] Is the package actively maintained? (last commit within 6 months)
- [ ] What is the license? (must be compatible with the project)
- [ ] What are the transitive dependencies? (`go mod graph`)
- [ ] Does it have known vulnerabilities? (`govulncheck`)
- [ ] What is the API surface? (prefer small, focused packages)

---

## Binary Size Awareness

```bash
# Analyze binary size contributions
go build -ldflags="-s -w" ./cmd/harness
ls -lh harness

# Check dependency weight
go mod graph | sort
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Not committing `go.sum` | `go.sum` must be in version control |
| Using `replace` for local modules | Use `go.work` instead |
| Skipping `govulncheck` in CI | Add vulnerability scanning to CI pipeline |
| Blind `go get -u` without testing | Upgrade incrementally; run full test suite |
| Adding large framework for one function | Use small, focused libraries |
| Not pinning dependency versions | Use semantic versions, not `@latest` for production code |
| Ignoring indirect dependencies | `govulncheck` scans all dependencies, direct and transitive |

> **Level:** 强制 (Mandatory). Dependency management directly affects build reproducibility, security posture, and long-term maintainability. These rules apply to all Go projects.
