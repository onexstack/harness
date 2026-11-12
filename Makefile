# harness is the private developer CLI for onexai.
#
# Define the default target as `all`
.DEFAULT_GOAL := all

# Define the `all` pseudo-target for Makefile. When `make` is executed, it will default to executing the `all` target.
#
# `generate` is deliberately not part of `all`: it rebuilds the embedded
# encrypted assets, so a failure there would leave the tree without them.
all: tidy format build

# ==============================================================================
# Includes

# Ensure `include common.mk` is at the top, as common.mk defines variables required by the subsequent sub-makefiles.
include scripts/make-rules/common.mk
include scripts/make-rules/all.mk

# ==============================================================================
# Usage

define USAGE_OPTIONS

Options:
  BINS             The binaries to be built. Default is all files in the `cmd` directory.
                   This option can be used with the following commands: make build
                   Example: make build BINS=<BinaryName>
  PLATFORM         The target platform to build for (e.g. linux_amd64). Default is the host platform.
                   This option can be used with the following commands: make build
                   Example: make build PLATFORM=windows_amd64
  IMAGES           Backend images to make. Defaults to all files in the `cmd` directory.
                   This option is available when using command: make image
                   Example: make image IMAGES=<BinaryName>
  RUNTIME_ONLY     Set to 1 to use the Dockerfile.runtime-only when building images. Default is 0.
  VERSION          Version information to embed into the binary.
  V                Set to 1 to enable verbose build output. Default is 0.
endef
export USAGE_OPTIONS

## --------------------------------------
## Binaries
## --------------------------------------

##@ build:

.PHONY: build.multiarch
build.multiarch: ## Build all applications with all supported arch.
	@$(MAKE) go.build.multiarch

.PHONY: build
build: ## Build all binaries for the selected platform.
	@$(MAKE) go.build

.PHONY: build.release
build.release: tools.verify.garble ## Build release binaries with runtime hardening (-tags release).
	@$(MAKE) go.build RELEASE=1

.PHONY: build.multiarch.release
build.multiarch.release: tools.verify.garble ## Build release binaries for every supported platform.
	@$(MAKE) go.build.multiarch RELEASE=1

.PHONY: build.public
build.public: tools.verify.garble ## Build the freely distributed CLI (release + built-in template keys).
	@$(MAKE) go.build RELEASE=1 PUBLIC=1

.PHONY: build.multiarch.public
build.multiarch.public: tools.verify.garble ## Build the freely distributed CLI for every supported platform.
	@$(MAKE) go.build.multiarch RELEASE=1 PUBLIC=1

.PHONY: image
image: ## Build docker images for host arch.
	$(MAKE) image.build

.PHONY: push
push: ## Build docker images for host arch and push images to registry.
	$(MAKE) image.push

## --------------------------------------
## Testing
## --------------------------------------

##@ test:

test: ## Run unit tests (-race -cover -shuffle -short).
	@$(MAKE) go.test

cover: ## Run unit tests and check the coverage threshold.
	@$(MAKE) go.cover

## --------------------------------------
## Cleanup
## --------------------------------------

##@ clean:

clean: ## Remove build artifacts and temp files (_output/).
	@echo "===========> Cleaning all build output"
	@-rm -vrf $(OUTPUT_DIR)

## --------------------------------------
## Lint / Verification
## --------------------------------------

##@ lint and verify:

lint: ## Static analysis with golangci-lint (uses .golangci.yaml).
	@$(MAKE) go.lint

lint.defensive: ## Gate on dead nil/empty guards (uses .golangci-defensive.yaml).
	@$(MAKE) go.lint.defensive

# `lint` is intentionally not a gate: .golangci.yaml enables every linter with no
# exclusions and reports pre-existing issues. The green gate is lint.defensive.
verify: lint.defensive cover verify.assets ## Run the CI gates that do not need a cluster.
	@echo "===========> All verification gates passed"

verify.assets: ## Verify the encrypted template container is up to date.
	@./scripts/verify-assets.sh

.PHONY: redteam
redteam: build.release ## Build a release binary and run the security regression checks.
	@./scripts/redteam.sh

.PHONY: test.garble
test.garble: tools.verify.garble ## Render project templates under garble (offline, no quota).
	@CGO_ENABLED=0 $(shell go env GOPATH)/bin/garble -seed random build \
		-o $(OUTPUT_DIR)/garble-smoke ./hack/garble-smoke
	@HARNESS_ASSET_KEYS= $(OUTPUT_DIR)/garble-smoke

.PHONY: asset-keyd
asset-keyd: build ## Run the local asset key service (KEYS=<file> TOKEN=<token>).
	@$(OUTPUT_DIR)/platforms/$(GOOS)/$(GOARCH)/harness asset-keyd --keys "$(KEYS)" --token "$(TOKEN)"

.PHONY: publish.cos
publish.cos: ## Regenerate assets, build public release tarballs, and publish them to Tencent COS.
	@./scripts/harness-cos.sh

tidy: ## Sync dependencies and update go.mod/go.sum (go mod tidy).
	@$(MAKE) go.tidy

format: ## Format Go source files.
	@$(MAKE) go.format

## --------------------------------------
## Generate
## --------------------------------------

##@ generate

generate: ## Regenerate the embedded assets (encrypted templates + RAG corpus).
	@$(MAKE) gen.generate

## --------------------------------------
## Install / Tools
## --------------------------------------

##@ install/tools:

install: ## Install the harness binary into $GOBIN.
	@echo "===========> Installing harness to $(GOBIN)"
	@CGO_ENABLED=$(CGO_ENABLED) $(GO) build $(GO_BUILD_FLAGS) -o $(GOBIN)/harness ./cmd/harness

add-copyright: ## Add copyright headers (skip third_party, vendor, _output).
	@$(MAKE) gen.add-copyright

deps: ## Install build and codegen tools.
	@$(MAKE) tools.verify

help: Makefile ## Show available targets and usage.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<TARGETS> <OPTIONS>\033[0m\n\n\033[35mTargets:\033[0m\n"} /^[0-9A-Za-z._-]+:.*?##/ { printf "  \033[36m%-45s\033[0m %s\n", $$1, $$2 } /^\$$\([0-9A-Za-z_-]+\):.*?##/ { gsub("_","-", $$1); printf "  \033[36m%-45s\033[0m %s\n", tolower(substr($$1, 3, length($$1)-7)), $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' Makefile #$(MAKEFILE_LIST)
	@echo -e "$$USAGE_OPTIONS"

# Pseudo targets (to avoid conflicts with files that may have the same name as the targets)
.PHONY: all build build.multiarch image push test cover clean lint lint.defensive verify \
	tidy format generate install add-copyright deps help
