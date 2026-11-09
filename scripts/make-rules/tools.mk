# ==============================================================================
# Makefile for tools
#

TOOLS ?= golangci-lint goimports addlicense statik

tools.verify: $(addprefix tools.verify., $(TOOLS))

tools.install: $(addprefix tools.install., $(TOOLS))

tools.install.%:
	@echo "===========> Installing $*"
	@$(MAKE) install.$*

tools.verify.%:
	@if ! which $* &>/dev/null; then $(MAKE) tools.install.$*; fi

install.golangci-lint:
	@curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b $(go env GOPATH)/bin v2.4.0
	@golangci-lint completion bash > $(HOME)/.golangci-lint.bash
	@if ! grep -q .golangci-lint.bash $(HOME)/.bashrc; then echo "source \$$HOME/.golangci-lint.bash" >> $(HOME)/.bashrc; fi

install.goimports:
	@$(GO) install golang.org/x/tools/cmd/goimports@latest

install.addlicense:
	@$(GO) install github.com/onexstack/addlicense@v0.0.3

# Pinned to the version in go.mod: newer statik output changes the embedded
# asset layout that internal/onexai/tplgen/statik.go ships.
install.statik:
	@$(GO) install github.com/rakyll/statik@v0.1.8

# Phony targets (prevent conflicts between files and target names)
.PHONY: tools.verify tools.install tools.install.% tools.verify.% \
	install.golangci-lint install.goimports install.addlicense install.statik
