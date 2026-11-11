---
description: Review code against onex conventions using the shared review engine
argument-hint: "[--full] [--fix]"
allowed-tools: Bash
---

# onex review

Review code against the OneX development conventions using the single shared review engine.

## Steps

1. Choose the scope: with `--full`, run `harness review --diff-only=false` (entire repository);
   otherwise run `harness review` (default: the files changed by the current diff, reading each in
   full).
2. Choose whether to auto-fix: with `--fix`, run `harness review --fix` to have a fix agent correct
   every finding and re-review, up to 3 rounds.
3. The command prints a structured verdict (`pass` + `findings`, each finding tagged with its
   level 强制/建议/参考). This is the *same* engine used by `harness prd review` and the
   `prd run` review gate.
4. Relay the verdict to the user: pass/fail (fail = any 强制 finding), then each finding
   (level, convention, rule, file:line, message).

## Notes

- Do not re-implement the review rules yourself — delegate to `harness review` so the rules
  always match the engine.
- `--fix` delegates to the same fix loop as the `prd run` gate; it does not commit.
- `harness prd review ./prd.md --story US-XXX` is the PRD variant (persists to review.md).
