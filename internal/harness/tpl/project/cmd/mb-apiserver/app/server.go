{{- $D := or .Web .Job .MQ .MCP -}}
package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/onexstack/onexstack/pkg/cli/cli"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/version"
	"github.com/spf13/cobra"

	"{{.M.ModuleName}}/cmd/{{$D.BinaryName}}/app/options"
)

const (
	// defaultHomeDir defines the default directory to store configuration files
	// for the {{$D.BinaryName}} service, typically within the user's home directory.
	defaultHomeDir = ".{{.M.ProjectName}}"

	// defaultConfigName specifies the default configuration file name
	// for the {{$D.BinaryName}} service.
	defaultConfigName = "{{$D.BinaryName}}.yaml"
)

// configFile stores the path to the configuration file, set via command-line flag.
var configFile string

{{- if .Web }}
// NewAPIServerCommand creates a new *cobra.Command object that represents
// the root command for the {{$D.BinaryName}} application. It sets up command-line
// flags, configuration loading, and the main execution logic.
func NewAPIServerCommand() *cobra.Command {
{{- else if .Job }}
// NewJobServerCommand creates a new *cobra.Command object that represents
// the root command for the {{$D.BinaryName}} application. It sets up command-line
// flags, configuration loading, and the main execution logic.
func NewJobServerCommand() *cobra.Command {
{{- else if .MQ }}
// NewMQServerCommand creates a new *cobra.Command object that represents
// the root command for the {{$D.BinaryName}} application. It sets up command-line
// flags, configuration loading, and the main execution logic.
func NewMQServerCommand() *cobra.Command {
{{- else if .MCP }}
// NewMCPServerCommand creates a new *cobra.Command object that represents
// the root command for the {{$D.BinaryName}} application. It sets up command-line
// flags, configuration loading, and the main execution logic.
func NewMCPServerCommand() *cobra.Command {
{{- end }}
	opts := options.NewServerOptions() // Create default application command-line options

	cmd := &cobra.Command{
		// Specify the name of the command, which will appear in the help information
		Use: "{{$D.BinaryName}}",
		// A short description of the command.
		Short: `{{.Metadata.ShortDescription}}`,
		// A detailed description of the command.
		Long: `{{.Metadata.LongMessage}}`,
		// SilenceUsage ensures that the help message is not printed when an error occurs.
		SilenceUsage: true,
		// RunE defines the function to execute when cmd.Execute() is called.
		RunE: func(cmd *cobra.Command, args []string) error {
			// Setup a context that listens for OS signals (e.g., Ctrl+C) for graceful shutdown.
			// signal.NotifyContext keeps the dependency set small: pulling in
			// k8s.io/apiserver only for SetupSignalContext drags etcd 3.7 into the
			// module graph, which is incompatible with the grpc pin that
			// grpc-go-polaris v1.5.0 requires.
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			// Check if the --version flag was requested. If so, print version info and exit.
			version.PrintAndExitIfRequested()

            // Bind CLI flags and unmarshal all options into the struct.
            if err := cli.UnmarshalFlags(cmd.Flags(), opts); err != nil {
                return fmt.Errorf("failed to unmarshal flags: %w", err)
            }

			// Complete the options by setting default values and deriving configurations.
			if err := opts.Complete(); err != nil {
				return fmt.Errorf("failed to complete options: %w", err)
			}

			// Validate the command-line options to ensure they are valid.
			if err := opts.Validate(); err != nil {
				return fmt.Errorf("invalid options: %w", err)
			}

			{{if $D.WithOTel}}
			{{if and .Web (eq .Web.WebFramework "onexmesh")}}
			// Initialize and configure OpenTelemetry providers based on enabled signals.
			if err := opts.OTel.Apply(); err != nil {
				return err
			}
			// Ensure OpenTelemetry resources are properly cleaned up on application shutdown.
			defer func() { _ = opts.OTel.Shutdown(ctx) }()
			{{else}}
			// Initialize and configure OpenTelemetry providers based on enabled signals.
			if err := opts.OTelOptions.Apply(); err != nil {
				return err
			}
			// Ensure OpenTelemetry resources are properly cleaned up on application shutdown.
			defer func() { _ = opts.OTelOptions.Shutdown(ctx) }()
			{{end}}
			{{else}}
			{{if and .Web (eq .Web.WebFramework "onexmesh")}}
			if err := opts.Slog.Apply(); err != nil {
				return err
			}
			{{else}}
			if err := opts.SlogOptions.Apply(); err != nil {
				return err
			}
			{{end}}
			{{end}}

			return run(ctx, opts)
		},

		// Args ensures no command-line arguments are allowed, e.g., './{{$D.BinaryName}} param1'.
		Args: cobra.NoArgs,
	}

	// Register the configuration initialization function, which runs before command execution.
	// It sets up Viper to search for configuration files in specified directories.
	cobra.OnInitialize(core.OnInitialize(&configFile, "{{$D.EnvironmentPrefix}}", cli.SearchDirs(defaultHomeDir), defaultConfigName))

	// Define persistent flags that apply to this command and its subcommands.
	cmd.PersistentFlags().StringVarP(
		&configFile,
		"config",
		"c",
		cli.FilePath(defaultHomeDir, defaultConfigName),
		"Path to the {{$D.BinaryName}} configuration file.",
	)

	// Add server-specific options as command-line flags.
	opts.AddFlags(cmd.PersistentFlags())

	// Add the standard --version flag to the command.
	version.AddFlags(cmd.PersistentFlags())

	return cmd
}

// run contains the main logic for initializing and running the server.
func run(ctx context.Context, opts *options.ServerOptions) error {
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
