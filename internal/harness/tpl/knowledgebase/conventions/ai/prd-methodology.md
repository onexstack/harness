---
use: prd
title: PRD Methodology
short: 'Get the PRD methodology: format, workflow, and best practices for AI-driven development'
group: AI & Methodology
---



The specification documents have been processed into AI-friendly content

# PRD Methodology Convention (PRD 方法论)

> LEVEL: 建议 (Recommended)

## Overview

A Product Requirements Document (PRD) is a structured Markdown file that
decomposes a software project into discrete, implementable user stories.
When paired with an AI coding assistant, the PRD becomes the **source of
truth** that drives an autonomous development workflow.

The PRD methodology is designed to solve three problems:

1.  **Context window limits** — Each user story is small enough to be
    implemented in a single AI session with a fresh context window.
2.  **Knowledge persistence** — Learnings from each iteration are
    recorded in `progress.md`, so subsequent iterations start with
    full context.
3.  **Progress tracking** — Status fields and checkboxes provide
    machine-readable completion tracking.

---

## PRD Directory Layout

```
project/
├── prd.md          ← The PRD document (source of truth)
└── progress.md     ← Iteration learnings and patterns
```

The `progress.md` file lives alongside `prd.md` in the same directory.
Both files can be managed via the `harness prd` command group.

---

## PRD Markdown Format

### Project Heading

The first line must be a level-1 heading with the project name:

```markdown
# PRD: Project Name
```

The `PRD:` prefix is optional but recommended for clarity.

### Introduction Section

An `## Introduction` or `## Overview` section describes the project at a
high level. The first paragraph after the heading becomes the project
description.

### User Story Format

Each user story is a level-3 heading (`###`) with the story ID and title:

```markdown
### US-001: Story Title
**Status:** todo
**Priority:** 1
**Description:** As a [role], I want [feature] so that [benefit].

**Acceptance Criteria:**
- [ ] Criterion 1
- [ ] Criterion 2
```

#### Fields

| Field | Required | Description |
|-------|----------|-------------|
| `### ID: Title` | **Yes** | Story heading. ID format: `<PREFIX>-NNN` (e.g., `US-001`, `MFR-001`) |
| `**Status:**` | **Yes** | One of: `todo`, `in-progress`, `done` |
| `**Priority:**` | No | Numeric priority (lower = higher priority). Auto-assigned if omitted. |
| `**Description:**` | No | User story in "As a... I want... so that..." format |
| `**Acceptance Criteria:**` | No | Heading for the checkbox list below |
| `- [ ]` / `- [x]` | Recommended | Checkbox items as acceptance criteria |

#### Status Values

| Status | Meaning |
|--------|---------|
| `todo` | Story has not been started yet |
| `in-progress` | Story is currently being implemented (set by the AI agent before starting) |
| `done` | Story is complete and all acceptance criteria are met |

---

## progress.md Format

The progress file accumulates learnings across iterations. Each entry
is a story section with a date and content:

```markdown
## 2026-01-15 - US-001
- Implemented user registration API with email verification
- Files changed: internal/handler/user.go, internal/biz/user.go
- **Learnings for future iterations:**
  - Use errorsx.WithMessage for user-facing errors
  - Tests require a running MySQL instance
---

## 2026-01-16 - US-002
- Built the login endpoint with JWT token generation
- **Learnings:**
  - Token expiry is configured via config file, not hardcoded
  - The middleware package is in pkg/middleware/
---
```

### Codebase Patterns Section

When a reusable pattern is discovered, prepend it to `progress.md` as a
`## Codebase Patterns` section at the top of the file:

```markdown
## Codebase Patterns
- Handler functions follow the signature: `func(c *gin.Context) error`
- All business logic goes in `biz/`, never in `handler/`
- Database migrations use `golang-migrate` with numbered SQL files
```

Only add patterns that are **general and reusable**, not story-specific
details.

---

## AI Agent Workflow

An AI coding agent (Claude Code, Crush, etc.) uses the PRD tools to
drive a structured development loop:

```
1. Call harness prd next <prd.md>
   → Get the next story to implement (as JSON)

2. Call harness prd progress <prd.md>
   → Read past learnings and codebase patterns

3. Call harness rag "relevant topic"
   → Retrieve applicable OneX conventions

4. Implement the story
   → Write code, run tests, follow retrieved conventions

5. Call harness prd done <prd.md> --story US-001
   → Mark the story complete (flips checkboxes too)

6. Call harness prd progress <prd.md> --story US-001 --append "..."
   → Persist learnings for the next iteration

7. Repeat from step 1 until all stories are done
```

---

## Best Practices

### Story Granularity

- Each story should be implementable in **one AI session**
- If a story has more than 5 acceptance criteria, consider splitting it
- Acceptance criteria must be **testable** and **unambiguous**

### Priority Ordering

- Stories should be ordered by dependency (foundational stories first)
- Lower priority numbers are implemented first
- Use auto-priority (omit the field) for independent stories

### Learning Quality

- Focus on **non-obvious** patterns and gotchas
- Do not repeat common knowledge
- The `Codebase Patterns` section should be a curated list, not a dump
- Remove outdated patterns as the codebase evolves

### Git Integration

- Commit after each story completes
- Use conventional commit format: `feat: US-001 - Story Title`
- Never commit `progress.md` to version control (it's local working state)

---

## onexcode Integration

Manage PRDs with the following harness commands:

| Command | Purpose |
|---------|---------|
| `harness prd new` | Generate a PRD template |
| `harness prd status <prd.md>` | View all story statuses |
| `harness prd next <prd.md>` | Get the next story to implement |
| `harness prd done <prd.md> --story ID` | Mark a story as done |
| `harness prd progress <prd.md>` | Read accumulated learnings |
| `harness prd progress <prd.md> --append ...` | Persist new learnings |

All commands are exposed as MCP tools for AI coding assistants.
