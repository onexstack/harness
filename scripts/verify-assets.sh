#!/usr/bin/env bash
# Verify that internal/harness/tplgen/assets.bin is current.
#
# The generator is deterministic for identical input and development keys, so a
# stale container means template files changed without running `make generate`.
set -euo pipefail

cd "$(dirname "$0")/.."
cd internal/harness/tplgen

tmp="$(mktemp -d)"
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

go run gen.go -out "$tmp/assets.bin" -go-out "$tmp/assets_gen.go" >/dev/null

if ! cmp -s assets.bin "$tmp/assets.bin"; then
	echo "assets.bin is stale: run 'make generate'" >&2
	exit 1
fi
if ! cmp -s assets_gen.go "$tmp/assets_gen.go"; then
	echo "assets_gen.go is stale: run 'make generate'" >&2
	exit 1
fi

echo "encrypted template container is up to date"
