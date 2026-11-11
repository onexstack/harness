# syntax=docker/dockerfile:1.7

# =============================================================================
# 0) Global Arguments (Must precede the first FROM instruction)
# =============================================================================
# NOTE: BUILDER_IMAGE must satisfy the `go` directive in go.mod (currently
# `go 1.27.0`). Building with an older toolchain would make Go try to download
# a newer one, which fails in air-gapped/offline builders.
ARG ENV=prod
ARG BUILDER_IMAGE=golang:1.27.0
# Module proxy. The Makefile passes `$(go env GOPROXY)` through, so a local
# override (e.g. https://goproxy.cn,direct) reaches the build.
ARG GOPROXY=https://goproxy.cn,direct

# =============================================================================
# 1) Base Images Preparation (Pre-defined base environments)
# =============================================================================
# Define arguments for use in subsequent stages
ARG UID=65532
ARG GID=65532
ARG USER=noroot

# --- A. Debian Base Prep (Includes tool installation and user creation) ---
FROM debian:bookworm AS base-debian-prep
ARG UID
ARG GID
ARG USER
# Install runtime dependencies
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata wget curl telnet \
 && rm -rf /var/lib/apt/lists/*
# Create non-root user
RUN groupadd -g ${GID} ${USER} 2>/dev/null || true \
 && useradd -u ${UID} -g ${USER} ${USER} 2>/dev/null || true

# --- B. Distroless Base Prep (Direct reference) ---
FROM gcr.io/distroless/base-debian12:nonroot AS base-distroless-prep

# =============================================================================
# 2) Selection Logic (Dynamic selection based on DistrolessMode and ENV)
# =============================================================================
# Current configuration mode: auto
# [Mode: auto] Dynamic selection based on build argument ENV (Default is prod)
# Define Routing Table
FROM base-distroless-prep AS mode-auto-prod
FROM base-debian-prep     AS mode-auto-test
FROM base-debian-prep     AS mode-auto-dev

# Dynamic selection: If ENV=prod point to distroless, otherwise point to debian
FROM mode-auto-${ENV} AS final-base

# =============================================================================
# 3) Builder Stage (Build stage)
# =============================================================================
FROM ${BUILDER_IMAGE} AS builder

ARG OS
ARG ARCH
ARG UID
ARG GID
# Re-declared so the global ARG is visible inside this stage.
ARG GOPROXY

WORKDIR /workspace

# GOPROXY must be exported BEFORE `go mod download` — otherwise the download
# falls back to the image default (proxy.golang.org), which is unreachable in
# restricted networks.
ENV GO111MODULE=on \
    GOPROXY=${GOPROXY} \
    GOCACHE=/root/.cache/go-build \
    GOMODCACHE=/go/pkg/mod

# Go Modules Caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
 --mount=type=cache,target=/root/.cache/go-build \
 go mod download

COPY . .

ENV CGO_ENABLED=1 GOOS=${OS} GOARCH=${ARCH}

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    make build BINS=harness

# =============================================================================
# 4) Runtime Stage (Final runtime)
# =============================================================================
# Here FROM uses the final-base calculated in step 2
FROM final-base AS runtime

ARG UID
ARG GID

WORKDIR /app

# Copy artifacts
COPY --from=builder --chown=${UID}:${GID} /workspace/_output/platforms/linux/amd64/harness /app/harness

# Security: run as non-root (UID is 65532 for both distroless and debian)
USER ${UID}:${GID}

# `harness` resolves its config from $HOME/.harness and $HOME must be set — with
# HOME unset the CLI exits immediately ("$HOME is not defined") before it can
# serve. The Deployment sets HOME=/data (a writable emptyDir); this default only
# covers a bare `docker run`.
ENV HOME=/data

# The MCP transport, listen address and working directory are supplied by the
# Deployment's command/args rather than baked in here.
ENTRYPOINT ["/app/harness"]
