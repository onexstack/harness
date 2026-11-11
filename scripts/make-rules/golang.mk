# ==============================================================================
# Makefile used for building
#

GO := go
# -trimpath strips absolute build paths; -buildvcs=false keeps builds
# reproducible outside a git checkout. Release builds additionally enable
# runtime hardening (see docs/security.md); garble integration is a separate
# milestone because it must track the Go toolchain version.
GO_BUILD_FLAGS += -trimpath -buildvcs=false -ldflags "$(GO_LDFLAGS)"
CGO_ENABLED ?= 0

# RELEASE=1 compiles runtime hardening and debugger detection (internal/
# harness/securemem) and is required for shipped artifacts. Plain `make build`
# stays a development build so tests and local debugging remain unaffected.
#
# PUBLIC=1 marks the freely distributed CLI (COS tarballs, the Windows zip). It
# implies the release hardening and additionally compiles the deterministic
# template keys, because those artifacts embed the development-key container and
# must work when downloaded. Never use PUBLIC=1 for a private distribution: it
# deliberately gives up the fail-closed key policy (see docs/security.md).
empty :=
space := $(empty) $(empty)
comma := ,

HARDENED := $(filter 1,$(RELEASE) $(PUBLIC))
GO_BUILD_TAGS :=
ifneq ($(HARDENED),)
GO_BUILD_TAGS += release
endif
ifeq ($(PUBLIC),1)
GO_BUILD_TAGS += public
endif
ifneq ($(strip $(GO_BUILD_TAGS)),)
GO_BUILD_FLAGS += -tags=$(subst $(space),$(comma),$(strip $(GO_BUILD_TAGS)))
endif

ifneq ($(HARDENED),)
# Strip only release artifacts: a development build stays debuggable (DWARF and
# symbol table intact) so dlv/lldb and pprof work locally.
GO_LDFLAGS += -s -w -buildid=
# Garble removes symbol names and pclntab. -literals is deliberately not used:
# the encrypted container is a multi-megabyte embedded blob, and obfuscating it
# as a string literal inflates the binary by more than 3x. The seed is derived
# from the version and commit so a given release is reproducible.
GARBLE ?= $(shell go env GOPATH)/bin/garble
GARBLE_SEED ?= $(shell printf '%s' '$(VERSION)-$(GIT_COMMIT)' | openssl dgst -sha256 -binary 2>/dev/null | head -c 8 | base64 | tr -d '\n')
ifeq ($(GARBLE_SEED),)
GARBLE_SEED := random
endif
GO_BUILD_TOOL := $(GARBLE) -tiny -seed=$(GARBLE_SEED)
else
GO_BUILD_TOOL := $(GO)
endif

ifeq ($(GOOS),windows)
	GO_OUT_EXT := .exe
endif

ifeq ($(ROOT_PACKAGE),)
	$(error the variable ROOT_PACKAGE must be set prior to including golang.mk)
endif

GOPATH := $(shell go env GOPATH)
ifeq ($(origin GOBIN), undefined)
	GOBIN := $(GOPATH)/bin
endif

CMD_DIRS := $(wildcard $(PROJ_ROOT_DIR)/cmd/*)
COMMANDS := $(filter-out $(wildcard %.md), $(foreach dir, $(CMD_DIRS), $(if $(wildcard $(dir)/*.go), $(dir),)))
BINS ?= $(foreach cmd,${CMD_DIRS},$(notdir $(cmd)))

ifeq ($(CMD_DIRS),)
  $(error Could not determine CMD_DIRS, set PROJ_ROOT_DIR or run in source dir)
endif
ifeq ($(BINS),)
  $(error Could not determine BINS, set PROJ_ROOT_DIR or run in source dir)
endif

go.build.verify:
	@if ! which go &>/dev/null; then echo "Cannot found go compile tool. Please install go tool first."; exit 1; fi

.PHONY: go.build.multiarch
go.build.multiarch: $(foreach p,$(PLATFORMS),$(addprefix go.build., $(addprefix $(p)., $(BINS)))) # Build all applications for all supported architectures

go.build.%: ## Build Go source code.
	$(eval COMMAND := $(word 2,$(subst ., ,$*)))
	$(eval PLATFORM := $(word 1,$(subst ., ,$*)))
	$(eval OS := $(word 1,$(subst _, ,$(PLATFORM))))
	$(eval ARCH := $(word 2,$(subst _, ,$(PLATFORM))))
	@echo "===========> Building binary $(COMMAND) $(VERSION) for $(OS) $(ARCH)"
	@mkdir -p $(OUTPUT_DIR)/platforms/$(OS)/$(ARCH)
	@BUILD_TOOL='$(GO_BUILD_TOOL)'; \
	if [ '$(ARCH)' = 'amd64' ] && [ '$(RELEASE)' = '1' ]; then \
		BUILD_TOOL='$(GO)'; \
		echo "===========> garble is unavailable on $(OS)/amd64 (bytedance/sonic/loader); using -s -w only"; \
	fi; \
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(OS) GOARCH=$(ARCH) $$BUILD_TOOL build $(GO_BUILD_FLAGS) \
		-o $(OUTPUT_DIR)/platforms/$(OS)/$(ARCH)/$(COMMAND)$(GO_OUT_EXT) \
		$(ROOT_PACKAGE)/cmd/$(COMMAND)

go.build: go.build.verify $(addprefix go.build., $(addprefix $(PLATFORM)., $(BINS))) # Build source code for the specified platform.

go.format: tools.verify.goimports ## Format Go source code.
	@echo "===========> Running formaters to format codes"
	@$(FIND) -type f -name '*.go' | $(XARGS) gofmt -s -w
	@$(FIND) -type f -name '*.go' | $(XARGS) goimports -w -local $(ROOT_PACKAGE)
	@$(GO) mod edit -fmt

go.tidy: ## Automatically add/remove dependencies.
	@echo "===========> Running 'go mod tidy'..."
	@$(GO) mod tidy

go.test: ## Run unit tests.
	@echo "===========> Running unit tests"
	@mkdir -p $(OUTPUT_DIR)
	@$(GO) test -race -cover \
		-coverprofile=$(OUTPUT_DIR)/coverage.out \
		-timeout=10m -shuffle=on -short \
		-v `go list ./...|egrep -v 'tools|vendor|third_party'`

go.cover: go.test ## Run unit tests and verify the coverage threshold.
	@echo "===========> Running code coverage tests"
	@$(GO) tool cover -func=$(OUTPUT_DIR)/coverage.out | awk -v target=$(COVERAGE) -f $(PROJ_ROOT_DIR)/scripts/coverage.awk

go.lint: tools.verify.golangci-lint ## Run static code checks.
	@echo "===========> Running golangci to lint source codes"
	@golangci-lint run -c $(PROJ_ROOT_DIR)/.golangci.yaml $(PROJ_ROOT_DIR)/...

go.lint.defensive: tools.verify.golangci-lint ## Check only for "dead nil/empty guards"; must be green.
	@echo "===========> Running golangci to lint dead nil/empty guards"
	@golangci-lint run -c $(PROJ_ROOT_DIR)/.golangci-defensive.yaml \
		$(PROJ_ROOT_DIR)/internal/... $(PROJ_ROOT_DIR)/cmd/...

# Phony targets (prevent conflicts between files and target names)
.PHONY: go.build.verify go.build.% go.build go.format go.tidy go.test go.cover go.lint go.lint.defensive
