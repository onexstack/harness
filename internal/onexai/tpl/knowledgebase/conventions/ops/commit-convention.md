---
use: commit
title: Commit Conventions
short: 'Get commit conventions: Conventional Commits format, branching strategy, and merge request guidelines'
group: Operations
---



The specification documents have been processed into AI-friendly content

# Conventional Commits (Conventional Commits 提交规范)

## Why a Commit Convention Matters

A well-structured commit message convention provides:
- **Clear change history**: Every commit's purpose is immediately understandable, allowing fast triage (e.g., skipping docs/style commits)
- **Searchability**: Filter commits by type, e.g., `git log --oneline --grep "^feat|^fix|^perf"`
- **Automated changelogs**: Generate `CHANGELOG.md` from structured commits
- **CI/CD triggering**: Trigger builds or deployments only for specific types (e.g., `feat`, `fix`)
- **Automatic versioning**: Map commit types to SemVer bumps — `fix` -> PATCH, `feat` -> MINOR, `BREAKING CHANGE` -> MAJOR

Angular convention is the most widely adopted because it is semantically meaningful, tool-readable, and clear.

---

## Message Format

```
<type>[optional scope]: <description>

[optional body]

[optional footer(s)]
```

Rules:
- `<type>` and `<description>` (subject) are mandatory; scope, body, and footer are optional
- `scope` must be enclosed in parentheses `()`
- Colon and space must follow `<type>[<scope>]`
- Separate Header / Body / Footer with blank lines
- Limit each line to 72 characters (or 100, per project preference)

---

## 1. Header

Single line containing: `type` (required), `scope` (optional), `subject` (required).

### Type

Commits fall into two categories:

| Category | Meaning | When to use |
|---|---|---|
| **Production** | Affects end users or production code | Requires thorough testing and careful review |
| **Development** | Project management, CI, docs, tooling | Typically safe for untested release |

| Type | Category | Description |
|---|---|---|
| `feat` | Production | New feature |
| `fix` | Production | Bug fix |
| `perf` | Production | Performance improvement |
| `style` | Development | Formatting-only changes (e.g., `gofmt`, whitespace) |
| `refactor` | Production | Code changes that are not feat/fix/perf/style (e.g., simplify, rename, remove dead code) |
| `test` | Development | Add or update tests |
| `ci` | Development | CI/CD configuration changes (e.g., Jenkins, GitLab CI, systemd units) |
| `docs` | Development | Documentation updates |
| `chore` | Development | Miscellaneous (build process, dependency management, tooling) |

**Decision tree for choosing type:**

If the change touches application code (e.g., a Go function):
- Intent is new functionality -> `feat`
- Intent is bug fix -> `fix`
- Intent is performance -> `perf`
- Intent is formatting -> `style`
- Otherwise -> `refactor`

If the change touches non-application code (docs, CI, tests):
- Tests -> `test`
- CI/CD -> `ci`
- Documentation -> `docs`
- Otherwise -> `chore`

Key rule: **types must be consistent across the entire project**.

### LLM-Based Type Classification Rules (LLM 自动分类规则)

For AI coding assistants auto-selecting the commit type from a git diff or change intent:

```yaml
LLM_Classifier_Rule_Engine:
  Rules:
    - IF "modified business logic" AND "new requirement" -> feat
    - IF "modified business logic" AND "bug fix" -> fix
    - IF "modified business logic" AND "refactor without logic change" -> refactor
    - IF "modified business logic" AND "performance improvement" -> perf
    - IF "modified formatting/whitespace/spacing" -> style
    - IF "only modified *_test.go / spec files" -> test
    - IF "modified .github/workflows / Dockerfile / CI scripts" -> ci
    - IF "only modified *.md / comments" -> docs
    - IF "updated dependencies / build tool config" -> chore
```

### Scope

- Describes the area of impact; must be a noun
- Start with coarse-grained scopes (by component or feature); add new scopes as the project grows
- Scope should NOT be too specific — too many scopes are hard to maintain and misclassification defeats the purpose
- Document allowed scopes (e.g., in a `devel/` doc)
- Example scopes: `apiserver`, `authzserver`, `user`

### Subject

- Brief description of the change
- Must start with a **lowercase verb** in **present tense imperative** (e.g., `add`, not `added` or `adds`)
- Must NOT end with a period

---

## 2. Body

- Optional detailed description
- Can span multiple lines; free format
- Must start with a verb in present tense imperative (same as subject)
- Must include the **motivation** for the change and **what changed vs. the previous state**

Example:
```
The body is mandatory for all commits except for those of scope "docs".
When the body is required it must be at least 20 characters long.
```

---

## 3. Footer

Optional. Used to document breaking changes and closed issues.

Format:
```
BREAKING CHANGE: <breaking change summary>

<breaking change description + migration instructions>


Fixes #<issue number>
```

### Breaking Changes

If the current code is incompatible with the previous version, start Footer with `BREAKING CHANGE:` followed by a summary. Include description, rationale, and migration instructions.

Example:
```
BREAKING CHANGE: isolate scope bindings definition has changed and
    the inject option for the directive controller injection was removed.

    To migrate the code follow the example below:

    Before:

    scope: {
      myAttr: 'attribute',
    }

    After:

    scope: {
      myAttr: '@',
    }
    The removed inject wasn't generally useful for directives so there should be no code using it.
```

### Closed Issues

List closed issues with `Closes` keyword. Multiple issues separated by commas.

Example:
```
Change pause version value to a constant for image

    Closes #1137
```

---

## 4. Revert Commits

If reverting a prior commit, use `revert:` prefix followed by the original commit header. In the body, write `This reverts commit <hash>`.

Example:
```
revert: feat(iam-apiserver): add 'Host' option

This reverts commit 079360c7cfc830ea8a6e13f4c8b8114febc9b48a.
```

---

## Best Practices

- Avoid `git commit -m`; use `git commit` or `git commit -a` to enter the interactive editor for proper formatting
- Break commits logically — do not batch unrelated changes
- Use imperative mood throughout
- Keep the first line under 72 characters

---

## Automation Tools

| Tool | Purpose |
|---|---|
| [commitizen-go](https://github.com/lintingzhen/commitizen-go) | Interactive prompt to generate compliant commit messages |
| commit-msg (git hook) | Pre-commit validation; typically invokes `go-gitlint` |
| [go-gitlint](https://github.com/llorllale/go-gitlint) | Lint commit history against Angular convention; can run in CI |
| [gsemver](https://github.com/arnaud-deprez/gsemver) | Auto-generate semantic versions from commit history |
| [git-chglog](https://github.com/git-chglog/git-chglog) | Generate CHANGELOG from commit messages |

### Automation Categories

1. **Commit message generation & validation:** Interactive generation, pre-commit checks, historical commit linting
2. **Derivative automation:** Auto-generate CHANGELOG and SemVer from commit history
