{{- /* Unified wire.go template for Job/MQ/MCP server types */ -}}
{{- $D := or .Job .MQ .MCP -}}
//go:build wireinject
// +build wireinject

package {{$D.Name}}

import (
	"context"

	"github.com/google/wire"

	{{- if $D.Clients }}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/clientset"
	{{- end}}
	{{- if .MQ }}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/biz"
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/handler"
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/validation"
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/store"
	{{- end}}
)

// infrastructureSet groups all infrastructure-related providers.
// This keeps the main wire.Build call clean.
var infrastructureSet = wire.NewSet(
	ProvideDB,
	{{- if $D.Clients }}
	{{- range $D.Clients }}
	Provide{{. | kind}}Client,
	{{- end}}
	clientset.New,
	wire.Bind(new(clientset.Interface), new(*clientset.Clientset)),
	{{- end}}
	{{- if $D.WithPreloader }}
	ProvideAStore,
	{{- end}}
)

// NewServer initializes and creates the web server with all necessary dependencies using Wire.
func NewServer(context.Context, *Config) (*Server, error) {
	wire.Build(
		// Server infrastructure
		{{- if .Job }}
		NewJobServer,
		{{- else if .MQ }}
		NewMQServer,
		{{- else if .MCP }}
		NewTransportServer,
		{{- end }}
		NewDependencies,
		wire.Struct(new(ServerConfig), "*"), // Inject all fields
		wire.Struct(new(Server), "*"),

		{{- if .MQ }}
		// Domain layers
		store.ProviderSet,
		biz.ProviderSet,
		validation.ProviderSet,
		handler.NewHandler,

		{{- end}}
		// Infrastructure dependencies
		infrastructureSet,
	)
	return nil, nil
}
