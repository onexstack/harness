---
use: dev-system
title: Development System Design
short: 'Get the standardised development system design: the three-step methodology, convention catalog, and implementation strategy'
group: Platform & Development
---



The specification documents have been processed into AI-friendly content

# Standardized Development System (BKE)

This document describes the standardized development system adopted by the BKE platform.

## Why Code Quality Matters

Code quality directly impacts developer efficiency, not just functionality:

- **Maintenance efficiency**: High-quality code reduces maintenance cost and frees developers for new feature work.
  - Easier to read and understand (reading others' code is a constant, high-percentage activity in Go projects).
  - More stable with fewer bugs, reducing time spent on bug fixes.
- **Development efficiency**: High-quality code is more extensible, enabling faster integration of new features and shorter development cycles.

Code quality's efficiency gains are harder to measure than DevOps, but its erosion is visible in bug backlogs, feature delays, and multi-month refactors. It affects development continuously and must be taken seriously.

## How to Build a Standardized Development System

A 3-step methodology:

1. **Normalize (规范化)**: Unify team coding style, patterns, and quality baselines. Improves both efficiency and quality.
2. **Standardize (标准化)**: Codify norms into explicit, enforceable development standards and rules.
3. **Automate (工具化)**: Once standardized, development tasks become automatable — project scaffolding, documentation generation, error code generation, etc. Automation maximizes efficiency.

A complete Go project development methodology underpins the entire system, spanning methodology, standards, and tooling. The hardest part is adoption — it requires code review enforcement, technical presentations, and cultural shift over time.

## BKE Standardized Development System

### Normalize (规范化) — Development Conventions

- Software Architecture (`harness convention architecture`)
- Logging (`harness convention logging`)
- REST API (`harness convention rest-api`)
- Go Coding Standards (`harness convention coding`)
- Commit Standards (`harness convention commit`)
- Error Handling (`harness convention error-return`)
- Versioning (`harness convention version`)
- Directory Structure (`harness convention directory`)
- Web Server Architecture for `harness create webserver` projects or services with a Handler → Biz → Store layout (`harness convention webserver`: boundaries, layering, handler, biz, store, model, API, asyncstore, SOP)
- Code Review Standards & Template

### Standardize (标准化) — Base Libraries & Frameworks

- `errorsx` error package (`harness convention errorsx`)
- `log` logging package (standard library `log/slog` — see `harness convention slog`)
- Declarative API scaffolding based on OneX
- Watch async task execution engine

### Automate (工具化) — Scaffolding

- Go project scaffolding CLI that generates project templates compliant with all conventions (`harness convention scaffold`)

## Reference Implementation

A production-grade example project satisfying all conventions and generated via scaffolding: [miniblog](https://github.com/onexstack/miniblog).

## References

- BKE platform end-to-end troubleshooting guide (not included in conventions; consult via other channels)
