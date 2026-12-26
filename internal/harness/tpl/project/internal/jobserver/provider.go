{{- /* Unified provider.go template for Job/MQ/MCP server types */ -}}
{{- $D := or .Job .MQ .MCP -}}
package {{$D.Name}}

import (
	"context"
	{{- if or .MCP $D.WithPreloader }}
	"log/slog"
	{{- end }}
	{{- if $D.WithPreloader }}
	"time"
	{{- end }}
	{{- if .MCP }}
	"fmt"
	"os"
	{{- end }}

	"github.com/onexstack/onexstack/pkg/server"
	"gorm.io/gorm"

	{{- if .MCP }}
	mcpregistry "{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/registry"
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/handler"
	{{- end }}
	{{- if $D.WithPreloader }}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/asyncstore"
	{{- end }}
	{{- range $D.Clients }}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/clientset/typed/{{. | lowerkind}}"
	{{- end }}
)

// ProvideDB provides a database instance based on the configuration.
func ProvideDB(cfg *Config) (*gorm.DB, error) {
	return cfg.NewDB()
}

{{- range $D.Clients }}
// Provide{{. | kind}}Client creates and returns a {{. | lowerkind}} client instance using the provided configuration.
func Provide{{. | kind}}Client(cfg *Config) {{. | lowerkind}}.Interface {
	return {{. | lowerkind}}.NewForConfig(cfg.{{. | kind}}Options)
}
{{- end }}

{{- if $D.WithPreloader }}
// ProvideAStore creates and returns an asynchronous store factory.
func ProvideAStore(ctx context.Context) (asyncstore.Factory, error) {
	return asyncstore.NewStore(ctx, 30*time.Minute)
}
{{- end }}

// NewDependencies initializes all components that need to be started but are not directly stored.
// This is typically used for side-effects or warming up caches.
func NewDependencies(ctx context.Context{{- if $D.WithPreloader }}, factory asyncstore.Factory{{- end -}}) *Dependencies {
	{{- if $D.WithPreloader }}
	// Simulate cache warmup or check through the injected factory.
	fakeItem, ok := factory.Fake().Get("fixed-item-001")
	if !ok {
		slog.WarnContext(ctx, "fake cache warmup item is missing", "item", "fixed-item-001")
		return &Dependencies{}
	}
	slog.DebugContext(ctx, "successfully retrieved fake cache data", "data", fakeItem.String())
	{{- end }}

	return &Dependencies{}
}

{{- if .Job }}
// NewJobServer creates and returns a new web server instance using the provided server configuration.
func NewJobServer(serverConfig *ServerConfig) (server.Server, error) {
	return serverConfig.NewJobServer()
}
{{- else if .MQ }}
// NewMQServer creates and returns a new web server instance using the provided server configuration.
func NewMQServer(serverConfig *ServerConfig) (server.Server, error) {
	return serverConfig.NewMQServer()
}
{{- else if .MCP }}
// Transport identifies which MCP wire transport the server listens on.
const (
	// TransportStdio speaks newline-delimited JSON-RPC over stdin/stdout.
	TransportStdio = "stdio"
	// TransportSSE speaks the 2024-11-05 HTTP+SSE MCP transport.
	TransportSSE = "sse"
	// TransportStreamableHTTP speaks JSON-RPC over a single HTTP POST
	// endpoint, per the 2025-03-26 MCP streamable-HTTP transport.
	TransportStreamableHTTP = "streamable-http"
)

// NewTransportServer constructs the server.Server implementation for
// cfg.Transport. Each case wraps the same *handler.Handler; only the wire
// framing differs between transports. cfg.Transport is guaranteed to be one
// of the three valid values by ServerOptions.Validate before it ever reaches
// here, so no fallback-to-stdio case is needed.
func NewTransportServer(serverConfig *ServerConfig) (server.Server, error) {
	reg := mcpregistry.Default()
	for _, tool := range reg.List("") {
		slog.Info("registered tool", "namespace", tool.Namespace, "name", tool.Name)
	}

	hdl := handler.NewHandler(reg)

	switch serverConfig.Transport {
	case TransportStdio:
		return NewStdioServer(hdl, os.Stdin, os.Stdout), nil
	case TransportSSE:
		return NewSSEServer(hdl, serverConfig.Addr)
	case TransportStreamableHTTP:
		return NewStreamableHTTPServer(hdl, serverConfig.Addr)
	default:
		return nil, fmt.Errorf("unknown mcp transport %q", serverConfig.Transport)
	}
}
{{- end }}
