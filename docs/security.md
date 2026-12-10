# Runtime plaintext handling

harness no longer ships an encrypted template container, remote key service, or
runtime anti-debug hardening. Templates under `internal/harness/tpl/` are
embedded as a plain, deterministic zip (`internal/harness/tplgen/assets.zip`,
built by `make generate`), and `make build` is a normal Go build.

This document covers the remaining places where prompts, convention text, and
agent output touch the host.

## Runtime plaintext handling

- The embedded Node helper (`internal/harness/chat/agent`) is written to a
  0600 temp file, reopened read-only and **unlinked** on Unix; the child opens
  `/dev/fd/3`. On Windows the file is opened with `FILE_FLAG_DELETE_ON_CLOSE`.
  It is never left as a readable path.
- Review and PRD agents run with `PermissionSkip`, so the prompt is written to
  the child's **stdin**, not argv (`agentcli.Runner`). This keeps convention
  text out of `ps`/`/proc/<pid>/cmdline`. The interactive `PermissionStdio`
  mode still passes the prompt in argv because the permission channel owns
  stdin; it is not used by the unattended review/PRD paths.
- PRD transcripts (`claude.log`) are created with mode 0600, and existing logs
  are tightened on open.
- `compose init --prompt-only` prints the assembled prompt only when the user
  explicitly asks for it; normal runs do not print it.

## Template archive

- `internal/harness/tplgen/assets.zip` is unencrypted and committed; it is a
  packaging format, not a secret store. Do not put credentials in template
  files.
- The archive is deterministic for a given Go toolchain. Regenerate and verify
  with the Go version recorded in `go.mod`:
  `make generate && make verify.assets`.
