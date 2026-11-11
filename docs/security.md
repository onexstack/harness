# Security: build modes, runtime protection and limits

This document describes the protections compiled into `harness`, how to build a
protected artifact, and what those protections can and cannot guarantee.

## Build modes

| Command | Build tag | Runtime protection | Template keys |
|---|---|---|---|
| `make build` | none | none (development build) | deterministic dev keys |
| `make build.release` | `release` | hardening + debugger detection | external only (fail-closed) |
| `make build.multiarch.release` | `release` | same, all supported platforms | external only (fail-closed) |
| `make build.public` | `release,public` | hardening + debugger detection | deterministic dev keys built in |
| `make build.multiarch.public` | `release,public` | same, all supported platforms | same |
| `go build -tags release ./cmd/harness` | `release` | same | external only |

Release builds are required for anything shipped. `harness version` prints a
`Security: release` or `Security: dev` line so a release artifact built without
the tag is visible instead of silently unprotected.

`scripts/harness-cos.sh` and `scripts/build-windows.sh` publish the freely
distributed CLI and therefore build with `public` as well as `release`.
`scripts/build-windows.sh` does so when `RELEASE=1`.

The `public` tag is only for artifacts handed out to anyone. It compiles the
deterministic template keys because those artifacts embed the container that is
committed to this repository, which `make generate` encrypts with the
development keys; without the fallback a freshly downloaded binary would fail on
its first `ide init`/`convention` call. The container still hides the templates
from `strings` and casual extraction, but a public artifact makes them
recoverable by design. Private distributions must be built **without**
`public`, so they keep the fail-closed policy below.

Release builds on **arm64** run through
`garble -tiny -seed=<derived from version/commit>`: symbol names and pclntab are
removed (a release binary drops from roughly 94,000 symbols to about 150).

Release builds on **amd64** use `-ldflags "-s -w -buildid="` only. Garble
refuses `github.com/bytedance/sonic/loader`, which is pulled in by
`github.com/cloudwego/eino` and carries a `//go:linkname` to
`runtime.lastmoduledatap`. On amd64 the symbol table and DWARF are stripped, but
Go's pclntab remains. This is a garble/dependency limitation, not a
configuration error; the encrypted container and runtime protections are
unaffected.

`-literals` is deliberately not used on any architecture: the encrypted
container is embedded as a multi-megabyte literal, and obfuscating it inflates
the binary from about 66 MB to about 229 MB. The asset bodies are already
ciphertext; a small number of template path literals in the scaffold code
remain visible until a future external-asset loader makes `-literals`
affordable.

The protected code lives in `internal/harness/securemem`. All memory primitives
and probe helpers compile in every build and are unit-testable; only the
automatic policy is gated on the `release` tag.

## Encrypted template container

`internal/harness/tplgen/assets.bin` replaces the old statik blob. It contains:

- a fixed header with a build nonce and manifest metadata;
- an AES-256-GCM encrypted JSON manifest (paths, bundle names, offsets, nonces,
  plaintext SHA-256, modes);
- one deflated, AES-256-GCM encrypted payload per file, with AAD binding the
  path, bundle, plaintext hash and build nonce.

Keys are per bundle (`scaffold:project`, `knowledge:conventions`, ...) plus a
separate manifest key. The manifest is decrypted lazily on the first filesystem
operation; importing the package does nothing.

Regenerate with:

```sh
make generate
# or
cd internal/harness/tplgen && go run gen.go
```

`make verify.assets` regenerates into a temporary directory and fails if the
committed container is stale; it is part of the `make verify` gate. Generation
is deterministic for identical input and development keys, so a diff means a
template changed without regenerating.

### Development vs release keys

- Development builds (`make build`) use deterministic keys derived by
  `internal/harness/assetdev`. That package is not linked into a private release
  build.
- Private release builds have no development keys.
  `asset.DefaultKeyProvider()` reads the remote key service
  (`HARNESS_ASSET_KEY_ENDPOINT`) or `HARNESS_ASSET_KEYS` (a JSON key file), and
  otherwise fails closed with `asset: key service not configured`. Template and
  convention commands then exit 1 instead of silently producing an empty
  catalog.
- Public release builds (`public` tag) apply the same environment resolution
  first and then fall back to the deterministic development keys, so the
  downloaded artifact decrypts the container it ships without configuration.
- A configured-but-unusable source (missing key file, unreachable token
  settings) never falls through to another source: the error is reported
  instead of silently switching keys.
- The remote `/v1/assets/keys` service will replace the environment variable in
  a later milestone.

For local release testing only:

```sh
cd internal/harness/tplgen && go run gen.go -write-keys /tmp/dev-keys.json
HARNESS_ASSET_KEYS=/tmp/dev-keys.json ./harness convention coding
```

Production generation supplies real keys:

```sh
cd internal/harness/tplgen && go run gen.go -keys /secure/asset-keys.json
```

Do not commit key files. `assets.bin` itself is safe to commit; it is ciphertext.

### Remote key service (client contract)

The client half is implemented in `internal/harness/asset/remote.go` and
`devicekey.go`. It posts to:

```
POST /v1/assets/keys
Authorization: DPoP <token>        (Bearer <token> is accepted by the local test path)
DPoP: <proof>                      (production)
{
  "bundles": ["scaffold:project"],
  "include_manifest": false,
  "build_id": "...",
  "build_hash": "...",
  "device_jkt": "...",
  "device_key_alg": "X25519",
  "device_public_key": "<base64>"
}
```

The response carries, for each requested bundle (and optionally
`manifest_key`), a `wrapped_key` with `epk`, `nonce` and `ciphertext`
(base64), plus `ttl_seconds`.

- Device key: X25519, stored at `~/.harness/onex-asset-key.pem` mode 0600. The
  private key never leaves the file; the server sees the public key and its
  RFC 7638 thumbprint.
- Wrapping: ECDH-ES with an ephemeral X25519 key, HKDF-SHA256 with info
  `onexai asset key\x00<label>`, AES-256-GCM with the label as AAD. The label
  is `manifest` for the manifest key, otherwise the bundle name.
- The provider caches unwrapped keys in memory for the server TTL, capped at
  five minutes. There is no disk cache.
- Environment variables:
  `HARNESS_ASSET_KEY_ENDPOINT`, `HARNESS_ASSET_TOKEN`,
  `HARNESS_ASSET_DEVICE_KEY`, `HARNESS_ASSET_BUILD_ID`,
  `HARNESS_ASSET_BUILD_HASH`.
- The production wiring must pass `auth.ClientKey.Proof` as the DPoP proof and
  the auth chain's token. The bearer path exists only for local testing against
  a self-hosted key service.

The production server implementation lives in the OneX backend repository; the
harness repository contains the contract and the tested client.

### Local key service

For local release testing there is a hidden command that serves the same
contract from a key file:

```sh
harness asset-keyd --keys /tmp/dev-keys.json --token test-token
# or: make asset-keyd KEYS=/tmp/dev-keys.json TOKEN=test-token

# in another terminal:
HARNESS_ASSET_KEY_ENDPOINT=http://127.0.0.1:9190/v1/assets/keys \
HARNESS_ASSET_TOKEN=test-token \
HARNESS_ASSET_DEVICE_KEY=/tmp/device.pem \
  ./harness convention coding
```

It binds to loopback by default, requires a shared bearer token, has no TLS,
and keeps no quota or audit trail. It exists to exercise the production client
path locally; use the OneX backend service for real deployments.

### What the container does and does not hide

- Hidden at rest: template bodies, convention prose, knowledgebase files, file
  contents and the manifest (directory tree, sizes, offsets).
- Still visible: a small number of template paths that appear as Go string
  literals in the scaffold code, and the RAG package if it is linked with
  `-tags rag`. `garble -literals` is deferred because it inflates the binary
  roughly 3.5x (see above). On arm64 `garble -tiny` removes symbol names and
  pclntab; on amd64 pclntab remains (see above).
- Runtime: decrypted files still pass through Go heap memory (templates need a
  `string`), so the runtime limits above apply.
- Public builds (`public` tag) go one step further: because they carry the
  deterministic development keys, anyone can decrypt the templates they
  contain. The container protects a public artifact only against `strings` and
  casual inspection, not against a determined reader.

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

## What runs at startup (release builds)

`cmd/harness/main.go` calls `securemem.Boot()` before the command tree is
constructed. `Boot` applies hardening and then checks for a debugger. The root
`PersistentPreRunE` checks again, and every future asset decryption entry point
must check before unwrapping a key or decrypting a body.

### Linux

- `RLIMIT_CORE = 0`: no core files.
- `PR_SET_DUMPABLE = 0`: same-UID processes cannot `ptrace` or read
  `/proc/<pid>/mem`; the dumpable flag is re-checked on every probe.
- `TracerPid` in `/proc/self/status` must be `0`.
- Sensitive mappings use `mmap(MAP_ANON|MAP_PRIVATE)`, `mlock`, and
  `MADV_DONTDUMP` (plus best-effort `MADV_WIPEONFORK`).

### macOS

- `RLIMIT_CORE = 0`: no core files.
- `PT_DENY_ATTACH`: a debugger that attaches after startup causes the kernel to
  terminate the process with `SIGKILL`. A debugger already attached at startup
  is reported first as `securemem: debugger detected` (exit 1), so the common
  case has a readable error.
- `kern.proc.pid` is checked for the `P_TRACED` / `P_debugger` flags.
- Sensitive mappings use `mmap`, `mlock`; there is no per-mapping
  `MADV_DONTDUMP` on Darwin, so core-file suppression is process-wide.

### Windows

- Error-reporting dialogs are suppressed with `SetErrorMode`.
- `IsDebuggerPresent`, `CheckRemoteDebuggerPresent`, and
  `NtQueryInformationProcess` (`ProcessDebugPort`, `ProcessDebugObjectHandle`,
  `ProcessDebugFlags`) are checked. `STATUS_PORT_NOT_SET` is treated as
  "not debugged".
- Sensitive mappings use `VirtualAlloc` + `VirtualLock`.

Any probe that cannot complete (unreadable `/proc`, failed sysctl, failed ntdll
call) is treated as tampering and fails closed.

## Limits

These measures raise the cost of memory scraping and casual debugging. They are
not a security boundary:

- A root/administrator or kernel-level tool can still inspect the process.
- `PT_DENY_ATTACH`, `PR_SET_DUMPABLE`, and `IsDebuggerPresent` can be bypassed
  by patching the binary.
- `crypto/aes.NewCipher` expands keys into Go heap memory, `crypto/ecdh` copies
  private keys, and `text/template` needs a heap `string`. Those copies are
  outside `securemem`'s control and cannot be reliably zeroized.
- `mlock`/`VirtualLock` are quota-limited. A refusal degrades to "not locked"
  with a warning; it does not block the command. `MADV_DONTDUMP` and
  `RLIMIT_CORE=0` remain active.
- Windows Error Reporting can be configured by policy to write local dumps; the
  process cannot override that.

## Operational notes

- Development builds (`make build`) are fully exempt. Use them for debugging,
  crash triage and `go test`.
- macOS: running a release binary under `lldb` either prints
  `securemem: debugger detected` or is killed by the kernel (`SIGKILL`, shell
  exit 137). This is expected.
- Windows: some EDR/AV products use debug APIs. The checks above use only
  documented debugger APIs and do not use timing heuristics. Authenticode
  signing reduces false positives.
- Linux: `PR_SET_DUMPABLE=0` may affect crash collection; use a development
  build when collecting a core.

## Red-team checklist

Run `make redteam` to build a release binary and execute the host-platform
checks below automatically. The script verifies the release marker, absence of
plaintext template/convention content, symbol stripping on arm64, fail-closed
behavior without keys, successful decryption with a development key file, a
current container, and debugger detection under lldb on macOS.

Release build only:

1. `harness version` prints `Security: release`.
2. `harness --help` succeeds on a clean machine.
3. Run under `lldb` / `dlv` / `WinDbg`: the process exits 1 with
   `securemem: debugger detected` and does not decrypt assets.
4. Attach after startup to a long-running command: the next decryption attempt
   fails closed.
5. Linux: `cat /proc/<pid>/status | grep TracerPid` is `0`; with
   `ulimit -c unlimited`, a forced crash produces no core file.
6. Linux: after a successful lock, `/proc/<pid>/smaps` shows `VmLck > 0` for
   the region and `VmFlags` includes `dd` when `MADV_DONTDUMP` succeeded.
7. macOS: `ulimit -c unlimited` then a forced crash produces no core file.
8. Windows: no WER dialog appears on an unhandled crash.
