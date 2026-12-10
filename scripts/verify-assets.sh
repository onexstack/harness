#!/usr/bin/env bash
# Verify that internal/harness/tplgen/assets.zip is current.
#
# The generator is deterministic for identical input and toolchain, so a stale
# archive means template files changed without running `make generate`.
# Regenerate and verify with the Go version recorded in go.mod: compress/flate
# output is not guaranteed to be byte-identical across Go releases.
set -euo pipefail

cd "$(dirname "$0")/.."
cd internal/harness/tplgen

tmp="$(mktemp -d)"
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

GOWORK=off CGO_ENABLED=0 go run gen.go -tpl ../tpl -out "$tmp/assets.zip" >/dev/null

if ! cmp -s assets.zip "$tmp/assets.zip"; then
	echo "assets.zip is stale: run 'make generate'" >&2
	exit 1
fi

echo "template archive is up to date"
