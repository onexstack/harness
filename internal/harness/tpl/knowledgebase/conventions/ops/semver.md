---
use: semver
title: Semver Pre-release Rules
short: Get the pre-release version auto-generation rules used by harness semver tag
group: Operations
---



The specification documents have been processed into AI-friendly content

# Pre-release Version Generation Rules (Pre-release 版本生成规则)

## Command

```shell
harness semver tag --silent --next --patch-types refactor --prerelease-mode always
```

## Behavior

1. If a pre-release segment already exists on the current version, increment the pre-release number by 1
2. If no pre-release segment exists:
   - Increment PATCH by 1
   - Append `alpha.1` as the initial pre-release

## Examples

| Current Version | Next Version |
|---|---|
| `v1.2.3-alpha.1` | `v1.2.3-alpha.2` |
| `v1.2.3` | `v1.2.4-alpha.1` |

## Stage Progression

| Stage | Meaning | Example |
|---|---|---|
| `alpha` | Internal testing, unstable | `v1.2.3-alpha.1` |
| `beta` | Feature-complete, external testing | `v1.2.3-beta.1` |
| `rc` | Release candidate, final validation | `v1.2.3-rc.1` |
| (none) | Stable release | `v1.2.3` |
