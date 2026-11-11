# ==============================================================================
# Makefile used for code generation
#

gen.add-copyright: tools.verify.addlicense ## Add copyright headers.
	@addlicense -v -f $(PROJ_ROOT_DIR)/scripts/boilerplate.txt $(PROJ_ROOT_DIR) --skip-dirs=third_party,vendor,$(OUTPUT_DIR)

# Deliberately not `go generate ./...`: the scaffold templates under internal/harness/tpl/
# carry their own `//go:generate ... wire` directives meant for generated projects. Running
# them here would rewrite the templates (and `go run -mod=mod` could touch go.mod). Only the
# two embedded-asset generators belong to this repo.
gen.generate: ## Regenerate the embedded assets (encrypted templates + RAG corpus).
	@echo "===========> Running go generate"
	@GOWORK=off $(GO) generate ./internal/harness/tplgen/...
	@GOWORK=off $(GO) generate ./internal/harness/rag/builtin/...

# Phony targets (prevent conflicts between files and target names)
.PHONY: gen.add-copyright gen.generate
