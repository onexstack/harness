{{- $D := or .Web .Job .MQ .MCP -}}
package app

import (
	"context"
	"fmt"

	"github.com/onexstack/onexstack/pkg/app"

	"{{.M.ModuleName}}/cmd/{{$D.BinaryName}}/app/options"
)

// commandDesc is the detailed description of the command shown in help output.
const commandDesc = `{{.Metadata.LongMessage}}`

// NewApp creates and returns a new *app.App instance that represents the
// {{$D.BinaryName}} application. It wires up command-line flags, configuration
// loading, OpenTelemetry, and the server run function via the OneXStack
// application framework.
func NewApp() *app.App {
	opts := options.NewServerOptions()

	return app.NewApp(
		"{{$D.BinaryName}}",
		"{{.Metadata.ShortDescription}}",
		app.WithOptions(opts),
		app.WithRun(run(opts)),
		app.WithDirInHome(".{{.M.ProjectName}}"),
		app.WithDescription(commandDesc),
		{{- /* WebFramework only exists on WebServer; the other server types (Job/MQ/MCP)
		       share this template, so guard the field access to keep it renderable. */ -}}
		{{- if and .Web (eq .Web.WebFramework "onexmesh") }}
		// onexmesh embeds its own Slog/OTel options; apply them via lifecycle
		// hooks since onexstack app.WithSlogOptions expects onexstack's type.
		{{- if $D.WithOTel }}
		app.WithPreRunHook(func(ctx context.Context) error {
			// Initialize and configure OpenTelemetry providers.
			return opts.OTel.Apply()
		}),
		app.WithPreShutdownHook(func(ctx context.Context) error {
			// Ensure OpenTelemetry resources are cleaned up on shutdown.
			return opts.OTel.Shutdown(ctx)
		}),
		{{- else }}
		app.WithPreRunHook(func(ctx context.Context) error {
			// Configure the structured logger.
			return opts.Slog.Apply()
		}),
		{{- end }}
		{{- else if $D.WithOTel }}
		app.WithPreRunHook(func(ctx context.Context) error {
			// Initialize and configure OpenTelemetry providers.
			return opts.OTelOptions.Apply()
		}),
		app.WithPreShutdownHook(func(ctx context.Context) error {
			// Ensure OpenTelemetry resources are cleaned up on shutdown.
			return opts.OTelOptions.Shutdown(ctx)
		}),
		{{- else }}
		app.WithSlogOptions(opts.SlogOptions),
		{{- end }}
	)
}

// run returns the RunFunc that builds and runs the {{$D.BinaryName}}. The ctx
// parameter is signal-aware and is canceled on SIGINT/SIGTERM/SIGQUIT, enabling
// graceful shutdown.
func run(opts *options.ServerOptions) app.RunFunc {
	return func(ctx context.Context) error {
		// Retrieve the application configuration from the parsed options.
		cfg, err := opts.Config()
		if err != nil {
			return fmt.Errorf("failed to load configuration: %w", err)
		}

		// Create a new server instance based on the configuration.
		server, err := cfg.New(ctx)
		if err != nil {
			return fmt.Errorf("failed to create server: %w", err)
		}

		// Run the server until the context is canceled or an error occurs.
		return server.Run(ctx)
	}
}
