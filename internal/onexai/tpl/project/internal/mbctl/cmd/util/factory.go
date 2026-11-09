package util

import (

	{{- if .CLI.Clients }}
	"{{.M.ModuleName}}/internal/{{.CLI.Name}}/pkg/clientset"
    {{- end}}
	clioptions "{{.M.ModuleName}}/internal/{{.CLI.Name}}/util/options"
)

// Factory defines the contract for accessing global CLI options and the unified clientset.
// It serves as the central access point for infrastructure components.
type Factory interface {
	Options() *clioptions.CLIToolOptions
	{{- if .CLI.Clients }}
	Clientset() clientset.Interface
    {{- end}}
}

type factoryImpl struct {
	opts *clioptions.CLIToolOptions
	{{- if .CLI.Clients }}
	cs   clientset.Interface
    {{- end}}
}

// Ensure factoryImpl implements the Factory interface at compile time.
var _ Factory = (*factoryImpl)(nil)

func (f *factoryImpl) Options() *clioptions.CLIToolOptions {
	return f.opts
}

{{- if .CLI.Clients }}
func (f *factoryImpl) Clientset() clientset.Interface {
	return f.cs
}
{{- end}}
