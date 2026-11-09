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

The module depends on the public onexai module:

```go
require github.com/onexstack/onexai vX.Y.Z
```

During development a local `replace` points at a onexai checkout. `replace`
directives are not transitive, so this module carries its own copies of
`third_party/cobrax` and `third_party/grpc-go-polaris`.

## Structure

```text
cmd/harness/          entry point
internal/onexai/      CLI implementation (kept identical to the pre-split layout)
third_party/          patched dependencies required for reproducible builds
```

## Naming

The tool was renamed from `onexai` to `harness`. New `HARNESS_*` environment
variables take precedence; the legacy `ONEXAI_*` names keep working for one
release. Product paths (`.onexai/`, `.onexai.yaml`, scaffold kinds, generated
project names) are unchanged because they describe the onexai product, not the
tool.
