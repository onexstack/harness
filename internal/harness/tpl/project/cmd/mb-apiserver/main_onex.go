{{- $D := or .Web .Job .MQ .MCP -}}
package main

import (
	"{{.M.ModuleName}}/cmd/{{$D.BinaryName}}/app"
)

// The default entry point of a Go program. Serves as the starting point
// for reading the project code.
func main() {
	// Build and launch the {{$D.BinaryName}} application.
	app.NewApp().Run()
}
