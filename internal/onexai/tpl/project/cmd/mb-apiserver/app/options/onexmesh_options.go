package options

import (
	"github.com/onexstack/onexstack/pkg/app"
	onexmeshoptions "github.com/onexstack/onexmesh/pkg/options"
	"github.com/spf13/pflag"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}"
)

// Ensure ServerOptions implements the app.FlagSetOptions interface.
var _ app.FlagSetOptions = (*ServerOptions)(nil)

// ServerOptions contains the configuration options for the server. It embeds
// onexmesh's ServerOptions so the mesh, registry, selector and resilience flags
// are exposed directly.
type ServerOptions struct {
	*onexmeshoptions.ServerOptions
}

// NewServerOptions creates a ServerOptions instance with default values.
func NewServerOptions() *ServerOptions {
	opts := &ServerOptions{ServerOptions: onexmeshoptions.NewServerOptions()}
	opts.Mesh.ServiceName = "{{.Web.BinaryName}}"
	return opts
}

// AddFlags binds the options in ServerOptions to command-line flags.
func (o *ServerOptions) AddFlags(fs *pflag.FlagSet) {
	o.ServerOptions.AddFlags(fs)
}

// Complete completes all the required options.
func (o *ServerOptions) Complete() error {
	return nil
}

// Validate checks whether the options in ServerOptions are valid.
func (o *ServerOptions) Validate() error {
	return o.ServerOptions.Validate()
}

// Config builds an {{.Web.Name}}.Config based on ServerOptions.
func (o *ServerOptions) Config() (*{{.Web.Name}}.Config, error) {
	return &{{.Web.Name}}.Config{
		MeshOptions: o.ServerOptions,
	}, nil
}
