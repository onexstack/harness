#!/usr/bin/env bash
# 交叉编译 harness 的 Windows 产物，并把双击启动器一起打包。
# 用法：./scripts/build-windows.sh
set -euo pipefail

cd "$(dirname "$0")/.."

OUT=dist/harness-windows-amd64
mkdir -p "$OUT"

# Template data is embedded as a plain zip, so the artifact works on a clean
# machine with no environment or key setup.
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
	-ldflags "-s -w -buildid=" -trimpath -buildvcs=false \
	-o "$OUT/harness.exe" ./cmd/harness

cp deploy/windows/harness-chat.cmd "$OUT/"
cp deploy/windows/README.md "$OUT/"

echo "built: $OUT/harness.exe"

if command -v zip >/dev/null 2>&1; then
	(cd dist && rm -f harness-windows-amd64.zip && zip -qr harness-windows-amd64.zip harness-windows-amd64)
	echo "packed: dist/harness-windows-amd64.zip"
fi
