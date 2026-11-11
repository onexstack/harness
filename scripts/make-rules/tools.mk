# ==============================================================================
# Makefile for tools
#

TOOLS ?= golangci-lint goimports addlicense garble

tools.verify: $(addprefix tools.verify., $(TOOLS))

tools.install: $(addprefix tools.install., $(TOOLS))

tools.install.%:
	@echo "===========> Installing $*"
	@$(MAKE) install.$*

tools.verify.%:
	@if ! which $* &>/dev/null && [ ! -x "$(GOBIN)/$*" ]; then $(MAKE) tools.install.$*; fi

install.golangci-lint:
	@curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b $(go env GOPATH)/bin v2.4.0
	@golangci-lint completion bash > $(HOME)/.golangci-lint.bash
	@if ! grep -q .golangci-lint.bash $(HOME)/.bashrc; then echo "source \$$HOME/.golangci-lint.bash" >> $(HOME)/.bashrc; fi

install.goimports:
	@$(GO) install golang.org/x/tools/cmd/goimports@latest

install.addlicense:
	@$(GO) install github.com/onexstack/addlicense@v0.0.3

# Pinned because garble tracks Go toolchain internals; bump it together with
# the Go version after verifying a release build.
install.garble:
	@$(GO) install mvdan.cc/garble@v0.18.0

# Phony targets (prevent conflicts between files and target names)
.PHONY: tools.verify tools.install tools.install.% tools.verify.% \
	install.golangci-lint install.goimports install.addlicense install.garble
