#!/usr/bin/env bash
# Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
# Use of this source code is governed by a MIT style
# license that can be found in the LICENSE file.

# Build the harness CLI for every arch, package each binary the way
# _output/platforms/deal.sh does (one directory per platform, tarred with its
# directory as prefix), then publish the tarballs to Tencent COS:
#
#   https://<bucket>.cos.<region>.myqcloud.com/<prefix>/harness-<version>-<os>-<arch>.tar.gz
#
# The bucket is private, so each object is uploaded with public-read ACL to make
# that URL fetchable without a signature.
#
# Credentials come from the environment first (COS_SECRET_ID / COS_SECRET_KEY,
# then TENCENT_SECRET_ID / TENCENT_SECRET_KEY) and otherwise from the media
# block of the live agent config, which is where the deployment keeps them.
# Nothing is ever echoed.
#
# Usage:
#   scripts/harness-cos.sh                    # build, package, upload all
#   scripts/harness-cos.sh --skip-build       # package what is already built
#   scripts/harness-cos.sh -p linux_amd64     # one platform only
#   scripts/harness-cos.sh --dry-run          # print what would run
#
# Overridable by env: VERSION, PLATFORMS, COS_BUCKET, COS_REGION, COS_PREFIX,
# COS_CREDS_FILE.

set -euo pipefail

readonly PROJ_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
readonly PLATFORMS_DIR="$PROJ_ROOT/_output/platforms"

VERSION="${VERSION:-v0.0.1}"
PLATFORMS="${PLATFORMS:-darwin_amd64 darwin_arm64 linux_amd64 linux_arm64}"
COS_BUCKET="${COS_BUCKET:-onex-prod-gz-oss-1254073058}"
COS_REGION="${COS_REGION:-ap-guangzhou}"
COS_PREFIX="${COS_PREFIX:-downloads}"
COS_CREDS_FILE="${COS_CREDS_FILE:-$HOME/.onexai/oai-agent-apiserver.yaml}"

SKIP_BUILD=0
SKIP_UPLOAD=0
DRY_RUN=0

log()  { printf '===> %s\n' "$*" >&2; }
die()  { printf 'error: %s\n' "$*" >&2; exit 1; }
run()  { if (( DRY_RUN )); then printf '[dry-run] %s\n' "$*" >&2; else "$@"; fi; }

usage() {
  sed -n '2,30p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
  exit "${1:-0}"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -v|--version)  VERSION="${2:?--version needs a value}"; shift 2 ;;
    -p|--platforms) PLATFORMS="${2:?--platforms needs a value}"; shift 2 ;;
    --skip-build)  SKIP_BUILD=1; shift ;;
    --skip-upload) SKIP_UPLOAD=1; shift ;;
    --dry-run)     DRY_RUN=1; shift ;;
    -h|--help)     usage 0 ;;
    *) die "unknown argument: $1 (try --help)" ;;
  esac
done

# --- credentials -------------------------------------------------------------

# read_yaml_media prints the value of one key inside the top-level media block.
read_yaml_media() {
  awk -v want="$1" '
    /^media:[[:space:]]*$/ { inblk = 1; next }
    inblk && /^[^[:space:]#]/ { inblk = 0 }
    inblk {
      line = $0
      sub(/#.*/, "", line)
      if (line ~ "^[[:space:]]*" want ":") {
        sub("^[[:space:]]*" want ":[[:space:]]*", "", line)
        gsub(/["\047]/, "", line)
        sub(/[[:space:]]+$/, "", line)
        print line
        exit
      }
    }' "$2"
}

load_credentials() {
  COS_SECRET_ID="${COS_SECRET_ID:-${TENCENT_SECRET_ID:-}}"
  COS_SECRET_KEY="${COS_SECRET_KEY:-${TENCENT_SECRET_KEY:-}}"
  if [[ -z "$COS_SECRET_ID" || -z "$COS_SECRET_KEY" ]]; then
    [[ -r "$COS_CREDS_FILE" ]] || die "no COS credentials: set COS_SECRET_ID/COS_SECRET_KEY or provide $COS_CREDS_FILE"
    COS_SECRET_ID="${COS_SECRET_ID:-$(read_yaml_media secret-id "$COS_CREDS_FILE")}"
    COS_SECRET_KEY="${COS_SECRET_KEY:-$(read_yaml_media secret-key "$COS_CREDS_FILE")}"
  fi
  [[ -n "$COS_SECRET_ID" && -n "$COS_SECRET_KEY" ]] || die "COS credentials are incomplete"
}

# --- COS signing (signature v5, sha1) ---------------------------------------
#
# https://cloud.tencent.com/document/product/436/7778 . The key names here are
# ASCII, so percent-encoding only has to handle ASCII; the loop would mangle
# multi-byte input, which a download prefix never carries.

_urlencode() {
  local s=$1 out='' c i h
  for (( i = 0; i < ${#s}; i++ )); do
    c=${s:i:1}
    case "$c" in
      [a-zA-Z0-9._~/-]) out+=$c ;;
      *) printf -v h '%%%02X' "'$c"; out+=$h ;;
    esac
  done
  printf '%s' "$out"
}

_sha1_hex()      { openssl dgst -sha1 -binary | od -An -tx1 | tr -d ' \n'; }
_hmac_sha1_hex() { openssl dgst -sha1 -hmac "$1" -binary | od -An -tx1 | tr -d ' \n'; }

_cos_auth() { # $1 = lowercase method, $2 = canonical path, $3 = host, $4.. = extra headers
  local method=$1 path=$2 host=$3
  shift 3
  local now key_time sign_key signature format_headers signed_keys h
  format_headers="host=$host"
  signed_keys="host"
  for h in "$@"; do
    format_headers="$format_headers&$h"
    signed_keys="$signed_keys;${h%%=*}"
  done
  now=$(date +%s)
  key_time="$((now - 60));$((now + 3600))"
  sign_key=$(printf '%s' "$key_time" | _hmac_sha1_hex "$COS_SECRET_KEY")
  # StringToSign ends in a newline. Never park it in a variable: $(...) strips
  # trailing newlines, and the signature is taken over the bytes as signed.
  signature=$(printf 'sha1\n%s\n%s\n' "$key_time" \
    "$(printf '%s\n%s\n\n%s\n' "$method" "$path" "$format_headers" | _sha1_hex)" \
    | _hmac_sha1_hex "$sign_key")
  printf 'q-sign-algorithm=sha1&q-ak=%s&q-sign-time=%s&q-key-time=%s&q-header-list=%s&q-url-param-list=&q-signature=%s' \
    "$COS_SECRET_ID" "$key_time" "$key_time" "$signed_keys" "$signature"
}

_cos_url() { printf 'https://%s.cos.%s.myqcloud.com/%s' "$COS_BUCKET" "$COS_REGION" "$(_urlencode "$1")"; }

upload() { # $1 = local file, $2 = object key
  local file=$1 key=$2 path="/$(_urlencode "$2")" url auth host
  host="$COS_BUCKET.cos.$COS_REGION.myqcloud.com"
  url=$(_cos_url "$key")
  # The bucket is private; the download URL is meant to be fetched by anyone,
  # so the object itself is marked public-read. The header is signed with the
  # rest of the request.
  auth=$(_cos_auth put "$path" "$host" "x-cos-acl=public-read")

  if (( DRY_RUN )); then
    printf '[dry-run] PUT %s (%s bytes) -> %s\n' "$file" "$(wc -c < "$file" | tr -d ' ')" "$url" >&2
    return
  fi

  log "uploading $url"
  curl -fsS --retry 3 --retry-delay 2 -T "$file" \
    -H "x-cos-acl: public-read" -H "Authorization: $auth" "$url"

  # A 200 only says the request was accepted; compare the stored length so a
  # truncated upload cannot pass as success.
  local remote
  remote=$(curl -fsS -I \
    -H "Authorization: $(_cos_auth head "$path" "$host")" \
    "$url" | awk -F': ' 'tolower($1)=="content-length" { gsub(/\r/, "", $2); print $2 }')
  [[ "$remote" == "$(wc -c < "$file" | tr -d ' ')" ]] \
    || die "size mismatch for $key: remote ${remote:-unknown}, local $(wc -c < "$file" | tr -d ' ')"
}

# --- build -------------------------------------------------------------------

if (( ! SKIP_BUILD )); then
  log "building harness for all platforms"
  run make -C "$PROJ_ROOT" build.multiarch BINS=harness
fi

# --- package + upload --------------------------------------------------------

if (( ! SKIP_UPLOAD )); then
  load_credentials
fi

published=0
for platform in $PLATFORMS; do
  os="${platform%%_*}"
  arch="${platform#*_}"
  bin="$PLATFORMS_DIR/$os/$arch/harness"
  name="harness-$VERSION-$os-$arch"
  stage="$PLATFORMS_DIR/$name"
  tarball="$PLATFORMS_DIR/$name.tar.gz"

  [[ -f "$bin" ]] || die "missing $bin (run without --skip-build?)"

  log "packaging $name"
  run rm -rf "$stage"
  run mkdir -p "$stage"
  run cp "$bin" "$stage/harness"
  # -C keeps the archive layout identical to deal.sh: harness-vX-linux-amd64/harness
  run tar -czf "$tarball" -C "$PLATFORMS_DIR" "$name"

  if (( ! SKIP_UPLOAD )); then
    upload "$tarball" "$COS_PREFIX/$name.tar.gz"
    published=$((published + 1))
  else
    printf '[skip-upload] %s\n' "$tarball" >&2
  fi
done

(( SKIP_UPLOAD )) || log "done: $published artifact(s) published to $COS_PREFIX/"
