{{- /* Generic register template for create mcp command. */ -}}
package {{.MCP.R.SingularLower}}

import "{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/registry"

func init() {
	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "{{.MCP.R.SingularLower}}",
		Description: "A scaffolded tool in the {{.MCP.R.SingularLower}} namespace.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
		Handler: Handle{{.MCP.R.SingularLower}},
	})
}
