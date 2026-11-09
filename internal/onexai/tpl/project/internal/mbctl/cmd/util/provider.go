package util

{{- if .CLI.Clients }}
import (
	{{- range .CLI.Clients }}
	"{{$.M.ModuleName}}/internal/{{$.CLI.Name}}/pkg/clientset/typed/{{. | lowerkind}}"
	{{- end }}
	clioptions "{{.M.ModuleName}}/internal/{{.CLI.Name}}/util/options"
)

{{- range .CLI.Clients }}
// Provide{{. | kind}}Client creates and returns a {{. | lowerkind}} client instance using the provided configuration.
func Provide{{. | kind}}Client(opts *clioptions.CLIToolOptions) {{. | lowerkind}}.Interface {
	return {{. | lowerkind}}.NewForConfig(opts.{{. | kind}}Options)
}
{{- end }}
{{- end }}
