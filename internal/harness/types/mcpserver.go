package types

import (
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/known"
)

// MCPServer describes an MCP server component to generate.
type MCPServer struct {
	// BinaryName is the CLI binary name (e.g., "mb-mcpserver").
	BinaryName string `yaml:"binaryName"`
	// StorageType selects backing storage (e.g., memory, mariadb).
	StorageType string `yaml:"storageType"`
	// Feature flags
	WithOTel      bool     `yaml:"withOTel,omitempty"`
	WithPreloader bool     `yaml:"withPreloader,omitempty"`
	Clients       []string `yaml:"clients,omitempty"`
	// AppFramework selects the command entry-point style: "onex" (pkg/app) or "cobra".
	AppFramework string `yaml:"appFramework,omitempty"`
	// Namespaces lists the tool namespaces to generate (e.g., blog, echo, system).
	// These become subdirectories under tool/ with a tool .go and a register.go file.
	Namespaces []string `yaml:"namespaces,omitempty"`

	// Computed/derived fields (not serialized).
	ServerGen `yaml:"-"`
}

// Complete populates derived fields and sensible defaults.
func (mcp *MCPServer) Complete(proj *Project) *MCPServer {
	mcp.ServerGen = NewServerGen(proj, mcp.BinaryName)

	// Default app entry-point framework to the onexstack pkg/app framework.
	if mcp.AppFramework == "" {
		mcp.AppFramework = known.AppFrameworkOneX
	}

	return mcp
}

// ToolDir returns the tool directory for the component.
func (mcp *MCPServer) ToolDir() string {
	return filepath.Join(mcp.BaseDir(), "tool")
}

// AllToolFile returns the path to the tool/all/all.go aggregator file.
func (mcp *MCPServer) AllToolFile() string {
	return filepath.Join(mcp.ToolDir(), "all", "all.go")
}

// GetClients returns the client kinds configured for this component.
func (mcp *MCPServer) GetClients() []string {
	return mcp.Clients
}

// Pairs returns a map of destination relative paths to template paths.
// It drives file generation for this component.
func (mcp *MCPServer) Pairs() map[string]string {
	internalPkg := mcp.Proj.InternalPkg()
	baseDir := mcp.BaseDir()
	pkgDir := mcp.PkgDir()
	toolDir := mcp.ToolDir()

	pairs := map[string]string{}
	add := func(dst, tpl string) {
		pairs[dst] = tpl
	}

	// Common command scaffolding (symlinked templates shared across server types).
	serverTpl, mainTpl := AppCommandTemplates(mcp.AppFramework)
	add(filepath.Join("cmd", mcp.BinaryName, "main.go"), mainTpl)
	add(filepath.Join("cmd", mcp.BinaryName, "app/server.go"), serverTpl)
	add(filepath.Join("cmd", mcp.BinaryName, "app/options/options.go"), "project/cmd/mb-mcpserver/app/options/options.go")

	// Server lifecycle (symlinked templates shared with jobserver/mqserver).
	add(filepath.Join(baseDir, "server.go"), "project/internal/mcpserver/server.go")
	add(filepath.Join(baseDir, "provider.go"), "project/internal/mcpserver/provider.go")
	add(filepath.Join(baseDir, "wire.go"), "project/internal/mcpserver/wire.go")
	add(filepath.Join(baseDir, "wire_gen.go"), "project/internal/mcpserver/wire_gen.go")

	// MCP-unique: transport implementations.
	add(filepath.Join(baseDir, "stdioserver.go"), "project/internal/mcpserver/stdioserver.go")
	add(filepath.Join(baseDir, "httpserver.go"), "project/internal/mcpserver/httpserver.go")
	add(filepath.Join(baseDir, "sse_session.go"), "project/internal/mcpserver/sse_session.go")

	// MCP-unique: request handler.
	add(filepath.Join(mcp.HandlerDir(), "handler.go"), "project/internal/mcpserver/handler/handler.go")

	// MCP-unique: protocol layer.
	add(filepath.Join(pkgDir, "protocol/jsonrpc.go"), "project/internal/mcpserver/pkg/protocol/jsonrpc.go")
	add(filepath.Join(pkgDir, "protocol/types.go"), "project/internal/mcpserver/pkg/protocol/types.go")

	// MCP-unique: tool registry.
	add(filepath.Join(pkgDir, "registry/registry.go"), "project/internal/mcpserver/pkg/registry/registry.go")

	// Tool aggregator: imports all namespace packages for their init() side effects.
	add(mcp.AllToolFile(), "project/internal/mcpserver/tool/all/all.go")

	// Built-in tool namespaces (static templates).
	builtinTemplates := map[string]string{
		"blog":   "project/internal/mcpserver/tool/blog",
		"echo":   "project/internal/mcpserver/tool/echo",
		"system": "project/internal/mcpserver/tool/system",
	}
	for ns, tplBase := range builtinTemplates {
		nsDir := filepath.Join(toolDir, ns)
		add(filepath.Join(nsDir, ns+".go"), tplBase+"/"+ns+".go")
		add(filepath.Join(nsDir, "register.go"), tplBase+"/register.go")
	}

	// User-configured tool namespaces (dynamic generic templates) are
	// handled by renderMCPServers in create/project_generator.go so that
	// PrepareRESTMetadata can be called per-namespace before rendering.
	// Each namespace requires its own .MCP.R metadata, which can only be
	// set one namespace at a time.

	// Config.
	add(filepath.Join(mcp.Proj.Configs(), mcp.BinaryName+".yaml"), "project/configs/mb-mcpserver.yaml")

	// Shared generic packages.
	AddGenericPackages(pairs, internalPkg)
	GenerateKubernetesManifests(pairs, mcp.Proj.Metadata, mcp.BinaryName)

	// OTel metrics (conditional).
	if mcp.WithOTel {
		add(filepath.Join(pkgDir, "metrics/metrics.go"), "project/internal/mcpserver/pkg/metrics/metrics.go")
	}

	// Async store (conditional).
	if mcp.WithPreloader {
		add(filepath.Join(pkgDir, "asyncstore/asyncstore.go"), "project/internal/mcpserver/pkg/asyncstore/asyncstore.go")
		add(filepath.Join(pkgDir, "asyncstore/fake_store.go"), "project/internal/mcpserver/pkg/asyncstore/fake_store.go")
		add(filepath.Join(mcp.APIDir(), "fake.proto"), "project/pkg/api/mcpserver/v1/fake.proto")
	}

	// Typed REST clients (conditional).
	if len(mcp.Clients) > 0 {
		add(filepath.Join(pkgDir, "clientset/clientset.go"), "project/internal/mcpserver/pkg/clientset/clientset.go")
	}

	// Other files
	add(filepath.Join(mcp.Proj.Examples(), "mcpserver/test-mcpserver.sh"), "project/examples/mcpserver/test-mcpserver.sh")
	add(filepath.Join(mcp.Proj.Examples(), "mcpserver/mcp-client.go"), "project/examples/mcpserver/mcp-client.go")
	add(filepath.Join(internalPkg, "errno/mcpserver.go"), "project/internal/pkg/errno/mcpserver.go")

	return pairs
}
