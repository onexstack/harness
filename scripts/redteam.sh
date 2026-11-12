#!/usr/bin/env bash
# Security regression checks for a release build.
#
# Run after `make build.release`. It verifies the properties the protection
# design promises: release mode, no plaintext corpus, symbol stripping where
# supported, fail-closed without keys, decryption with keys, and the debugger
# check on macOS.
set -euo pipefail

cd "$(dirname "$0")/.."

goos="$(go env GOOS)"
goarch="$(go env GOARCH)"
# Absolute: the decryption checks run from scratch directories.
bin="$PWD/_output/platforms/$goos/$goarch/harness"

if [[ ! -x "$bin" ]]; then
	echo "missing $bin; run 'make build.release'" >&2
	exit 1
fi

tmp="$(mktemp -d)"
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

(cd internal/harness/tplgen && go run gen.go -write-keys "$tmp/keys.json" >/dev/null)

failures=0
pass() { printf 'PASS  %s\n' "$1"; }
fail() {
	printf 'FAIL  %s\n' "$1"
	failures=$((failures + 1))
}

if "$bin" version 2>/dev/null | grep -q 'Security: release'; then
	pass "release build reports Security: release"
else
	fail "binary is not a release build"
fi

if ! strings "$bin" | grep -qF 'Please update the short description of the binary file.'; then
	pass "template content is not plaintext"
else
	fail "template content found by strings"
fi

if ! strings "$bin" | grep -qF 'Best Practices Summary'; then
	pass "convention content is not plaintext"
else
	fail "convention content found by strings"
fi

if [[ "$goarch" == "arm64" ]]; then
	count="$(go tool nm "$bin" 2>/dev/null | wc -l | tr -d ' ')"
	if [[ "$count" -lt 1000 ]]; then
		pass "symbols stripped (count=$count)"
	else
		fail "symbol count is $count (want <1000)"
	fi
else
	echo "SKIP  symbol obfuscation is unavailable on $goarch (bytedance/sonic/loader)"
fi

if HARNESS_ASSET_KEYS= "$bin" convention coding >"$tmp/no-key.out" 2>"$tmp/no-key.err"; then
	fail "release decrypted without a key"
else
	if grep -q 'key service not configured' "$tmp/no-key.err"; then
		pass "release fails closed without a key"
	else
		fail "unexpected no-key error: $(head -n 1 "$tmp/no-key.err")"
	fi
fi

# `ide init` is used instead of `convention`: it reads the same encrypted
# container, writes only into the working directory, and needs no login.
mkdir -p "$tmp/keyd-init"
if (cd "$tmp/keyd-init" && HARNESS_ASSET_KEYS="$tmp/keys.json" \
	"$bin" ide init --ide=claude >/dev/null 2>"$tmp/with-key.err") \
	&& [[ -f "$tmp/keyd-init/.claude/commands/onex-commit.md" ]]; then
	pass "release decrypts templates with a key"
else
	fail "release failed with a key: $(head -n 1 "$tmp/with-key.err")"
fi

# garble renames struct field names unless they are anchored for reflection
# (see internal/harness/types.TemplateData). Run the real generator through a
# garble-built binary, offline and without the create quota gate.
if make test.garble >"$tmp/garble-smoke.out" 2>"$tmp/garble-smoke.err"; then
	pass "garble-built binary renders project templates"
else
	fail "garble template rendering failed: $(tail -n 1 "$tmp/garble-smoke.err")"
fi

# The published CLI is built with `public`: it ships the development-key
# container, so it must decrypt with no key configuration at all. `ide init`
# reads the /ide templates and writes only into the working directory, so run it
# in a scratch directory to keep the checkout untouched.
if CGO_ENABLED=0 go build -tags release,public -trimpath -buildvcs=false -o "$tmp/harness-public" ./cmd/harness; then
	mkdir -p "$tmp/ide-init"
	if (cd "$tmp/ide-init" && HARNESS_ASSET_KEYS= HARNESS_ASSET_KEY_ENDPOINT= \
		"$tmp/harness-public" ide init --ide=claude >/dev/null 2>"$tmp/public.err") \
		&& [[ -f "$tmp/ide-init/.claude/commands/onex-commit.md" ]]; then
		pass "public release reads templates without a key source"
	else
		fail "public release cannot read templates without a key source: $(head -n 1 "$tmp/public.err")"
	fi
else
	fail "public release build failed"
fi

if ./scripts/verify-assets.sh >/dev/null 2>&1; then
	pass "encrypted container is current"
else
	fail "assets.bin is stale; run 'make generate'"
fi

if [[ "$goos" == "darwin" ]] && command -v lldb >/dev/null 2>&1; then
	if lldb --batch -o run -o quit -- "$bin" version 2>&1 | grep -q 'debugger detected'; then
		pass "release refuses to run under lldb"
	else
		fail "release did not detect lldb"
	fi
fi

if ((failures > 0)); then
	printf '%d check(s) failed\n' "$failures" >&2
	exit 1
fi
echo "all red-team checks passed"
