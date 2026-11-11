#!/usr/bin/env bash
# 交叉编译 harness 的 Windows 产物，并把双击启动器一起打包。
# 用法：./scripts/build-windows.sh
set -euo pipefail

cd "$(dirname "$0")/.."

OUT=dist/harness-windows-amd64
mkdir -p "$OUT"

RELEASE="${RELEASE:-0}"
if [[ "$RELEASE" == "1" ]]; then
	# garble cannot process github.com/bytedance/sonic/loader on Windows
	# (//go:linkname to runtime.lastmoduledatap). Linker stripping still runs.
	# The zip is handed out, so this is a public build: `public` compiles the
	# deterministic template keys the embedded container was encrypted with, and
	# the artifact works without any key configuration.
	echo "note: windows/amd64 release uses -s -w only; garble is unavailable for bytedance/sonic/loader" >&2
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags release,public \
		-ldflags "-s -w -buildid=" -trimpath -buildvcs=false \
		-o "$OUT/harness.exe" ./cmd/harness
else
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false \
		-o "$OUT/harness.exe" ./cmd/harness
fi
cp deploy/windows/harness-chat.cmd "$OUT/"
cp deploy/windows/README.md "$OUT/"

echo "built: $OUT/harness.exe"

if command -v zip >/dev/null 2>&1; then
	(cd dist && rm -f harness-windows-amd64.zip && zip -qr harness-windows-amd64.zip harness-windows-amd64)
	echo "packed: dist/harness-windows-amd64.zip"
fi
