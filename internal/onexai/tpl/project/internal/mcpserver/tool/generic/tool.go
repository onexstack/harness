{{- /* Generic tool implementation template for create mcp command. */ -}}
// Package {{.MCP.R.SingularLower}} registers the "{{.MCP.R.SingularLower}}" namespace
// of MCP tools.
package {{.MCP.R.SingularLower}}

import (
	"context"
	"encoding/json"
	"fmt"
)

// Namespace is the tool namespace this package registers under.
const Namespace = "{{.MCP.R.SingularLower}}"

// {{.MCP.R.SingularName}}Request represents the input parameters for the
// "{{.MCP.R.SingularLower}}" MCP tool.
type {{.MCP.R.SingularName}}Request struct {
    // Param is a required input string that drives the tool's behavior.
    // Replace or extend this field as the tool evolves.
    In string `json:"in"`
}

// {{.MCP.R.SingularName}}Response represents the output of the
// "{{.MCP.R.SingularLower}}" MCP tool.
type {{.MCP.R.SingularName}}Response struct {
    // Out is the processed result.
    // This example always returns "ok"; substitute with real logic.
    Out string `json:"out"`
}

// Handle{{.MCP.R.SingularLower}} is the default tool handler for this namespace.
// Replace the body with real logic once the tool evolves past the scaffold.
func Handle{{.MCP.R.SingularLower}}(_ context.Context, args json.RawMessage) (any, error) {
    var in {{.MCP.R.SingularName}}Request
    if err := json.Unmarshal(args, &in); err != nil {
		 return nil, fmt.Errorf("{{.MCP.R.SingularLower}}.handle: invalid arguments: %w", err)
    }

	// TODO(developer): implement actual tool logic here.
    // Use the parsed input `in` to compute the response.

	return &{{.MCP.R.SingularName}}Response{Out: "ok"}, nil
}
