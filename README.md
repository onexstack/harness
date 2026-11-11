# harness

`harness` is the private developer CLI for [onexai](https://github.com/onexstack/onexai).
It is intentionally **not** part of the open-source server repository.

## What it does

- scaffolds projects and resources (`create project|api|cmd|crd|controller|...`);
- runs a local service catalog (`compose build|start|stop|list|logs`);
- exposes the command tree as an MCP server (`harness mcp`);
- drives PRD workflows and convention reviews;
- runs a terminal chat/room client and local diagnostics.

## Build

```bash
make build                        # _output/platforms/<os>/<arch>/harness
make build PLATFORM=linux_amd64   # cross-compile one platform
make build.multiarch              # every platform in $(PLATFORMS)
make test                         # -race -cover -shuffle -short
make install                      # go install ./cmd/harness
make help                         # all targets and options
```

The module depends on the public harness module:

```go
require github.com/onexstack/onexai vX.Y.Z
```

During development a local `replace` points at a harness checkout. `replace`
directives are not transitive, so this module carries its own copies of
`third_party/cobrax` and `third_party/grpc-go-polaris`.

## Structure

```text
cmd/harness/          entry point
internal/harness/      CLI implementation
third_party/          patched dependencies required for reproducible builds
```

## Naming

The tool is `harness`; there is no legacy alias. Environment variables use the
`HARNESS_*` prefix, and all machine-local state lives under `.harness/`
(`.harness.yaml`, `~/.harness/harness.yaml`, `~/.harness/harness.db`).
References to `github.com/onexstack/onexai` name the upstream product and are
intentionally left unchanged.
