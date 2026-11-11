{{- $D := or .Job .MQ .MCP -}}
//go:generate go run -mod=mod github.com/google/wire/cmd/wire

package {{$D.Name}}
