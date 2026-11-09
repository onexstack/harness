# ==============================================================================
# 用来进行代码生成的 Makefile
#

gen.add-copyright: tools.verify.addlicense ## 添加版权头信息.
	@addlicense -v -f $(PROJ_ROOT_DIR)/scripts/boilerplate.txt $(PROJ_ROOT_DIR) --skip-dirs=third_party,vendor,$(OUTPUT_DIR)

# 按服务类型（sdkType）自动选择生成 gRPC SDK（--go-grpc_out）还是 REST SDK（--onexmesh-client_out）。
# REST SDK 落在 pkg/generated/<name>client/，gRPC SDK 与 zz_generated.* 适配器落在 pkg/api/<name>/<version>/。
gen.protoc: tools.verify.protoc-gen-go ## 编译 protobuf 文件并生成 SDK.
{{- range .WebServers }}
	@$(MAKE) gen.protoc.{{ .Name }}
{{- end }}
{{- range .MQServers }}
	@$(MAKE) gen.protoc.{{ .Name }}
{{- end }}
{{- range .JobServers }}
	@$(MAKE) gen.protoc.{{ .Name }}
{{- end }}
{{- range .MCPServers }}
	@$(MAKE) gen.protoc.{{ .Name }}
{{- end }}

{{- range .WebServers }}
.PHONY: gen.protoc.{{ .Name }}
gen.protoc.{{ .Name }}:
	@echo "===========> Generate protobuf + SDK for {{ .Name }} (sdkType={{ .SDKType }})"
{{- if .HasGRPCSDK }}
{{- if eq .WebFramework "grpc-gateway" }}
	@mkdir -p $(PROJ_ROOT_DIR)/api/openapi
{{- end }}
	@protoc \
		--proto_path=$(APIROOT) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(APIROOT) \
		--go-grpc_out=paths=source_relative:$(APIROOT) \
{{- if eq .WebFramework "grpc-gateway" }}
		--grpc-gateway_out=paths=source_relative:$(APIROOT) \
		--openapiv2_out=$(PROJ_ROOT_DIR)/api/openapi \
		--openapiv2_opt=allow_delete_body=true,logtostderr=true \
{{- end }}
		--defaults_out=paths=source_relative:$(APIROOT) \
		$(shell find $(APIROOT)/{{ .Name }} -name *.proto)
{{- end }}
{{- if .HasRESTSDK }}
	@mkdir -p $(PROJ_ROOT_DIR)/pkg/generated/{{ .SDKClientsetName }}
	@protoc \
		--proto_path=$(PROJ_ROOT_DIR) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(PROJ_ROOT_DIR) \
		--defaults_out=paths=source_relative:$(PROJ_ROOT_DIR) \
		--onexmesh-client_out=$(PROJ_ROOT_DIR) \
		--onexmesh-client_opt=paths=source_relative \
{{- if not .HasGRPCSDK }}
		$(shell find $(APIROOT)/{{ .Name }} -name *.proto) \
{{- end }}
		$(PROJ_ROOT_DIR)/pkg/generated/{{ .SDKClientsetName }}/clientset.proto
{{- end }}
	@find $(APIROOT)/{{ .Name }} -name "*.pb.go" -exec protoc-go-inject-tag -input={} \;
{{- if eq .WebFramework "onexmesh" }}
	@harness sync-proto --binary-name {{ .BinaryName }}
{{- end }}
{{- end }}

{{- range .MQServers }}
.PHONY: gen.protoc.{{ .Name }}
gen.protoc.{{ .Name }}:
	@echo "===========> Generate protobuf for {{ .Name }}"
	@protoc \
		--proto_path=$(APIROOT) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(APIROOT) \
		--defaults_out=paths=source_relative:$(APIROOT) \
		$(shell find $(APIROOT)/{{ .Name }} -name *.proto)
	@find $(APIROOT)/{{ .Name }} -name "*.pb.go" -exec protoc-go-inject-tag -input={} \;
{{- end }}

{{- range .JobServers }}
.PHONY: gen.protoc.{{ .Name }}
gen.protoc.{{ .Name }}:
	@echo "===========> Generate protobuf for {{ .Name }}"
	@protoc \
		--proto_path=$(APIROOT) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(APIROOT) \
		--defaults_out=paths=source_relative:$(APIROOT) \
		$(shell find $(APIROOT)/{{ .Name }} -name *.proto)
	@find $(APIROOT)/{{ .Name }} -name "*.pb.go" -exec protoc-go-inject-tag -input={} \;
{{- end }}

{{- range .MCPServers }}
.PHONY: gen.protoc.{{ .Name }}
gen.protoc.{{ .Name }}:
	@echo "===========> Generate protobuf for {{ .Name }}"
	@protos=$$(find $(APIROOT)/{{ .Name }} -name '*.proto' 2>/dev/null); \
	if [ -z "$$protos" ]; then \
		echo "===========> No protobuf files found for {{ .Name }}, skipping"; \
		exit 0; \
	fi; \
	protoc \
		--proto_path=$(APIROOT) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(APIROOT) \
		--defaults_out=paths=source_relative:$(APIROOT) \
		$$protos; \
	find $(APIROOT)/{{ .Name }} -name "*.pb.go" -exec protoc-go-inject-tag -input={} \;
{{- end }}

gen.protoc.%: tools.verify.protoc-gen-go ## 编译单个目录 protobuf 文件（仅 message 类型）.
	@echo "===========> Generate protobuf files for $*"
	@protoc \
		--proto_path=$(APIROOT) \
		--proto_path=$(PROJ_ROOT_DIR)/third_party/protobuf \
		--go_out=paths=source_relative:$(APIROOT) \
		--defaults_out=paths=source_relative:$(APIROOT) \
		$(shell find $(APIROOT)/$* -name *.proto)
	@find $(APIROOT)/$* -name "*.pb.go" -exec protoc-go-inject-tag -input={} \;

gen.generate:
	@GOWORK=off go generate ./...

# 伪目标（防止文件与目标名称冲突）
.PHONY: gen.add-copyright gen.protoc gen.protoc.% gen.generate
