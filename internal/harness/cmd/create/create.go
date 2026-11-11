package create

import (
	"github.com/feizaonet/cobrax"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// Long description for the 'create' command.
// Provides a quick-reference guide for AI assistants and human users
// to choose the correct subcommand.
var createLongDesc = templates.LongDesc(`
		Create and scaffold projects using the onexstack layout.

		This is the parent command for all project scaffolding operations.
		Choose a subcommand based on what you need to build:

		SINGLE-SERVICE PROJECTS (one command, no config file needed):
		  create webserver  → REST API / web application backend
		  create mcpserver  → MCP (Model Context Protocol) tool server
		  create jobserver  → Async job / cron job consumer
		  create mqserver   → Message queue consumer (Kafka-based)
		  create clitool    → Command-line tool
		  create console    → Modern Web frontend project (micro-frontend monorepo)

		MULTI-SERVICE PROJECT (requires YAML config file):
		  create project -c onexstack.yaml

		DEMO / LEARNING:
		  create quickstart → Example project for learning only (NOT for real apps)

		ADD TO EXISTING PROJECT:
		  create api    → Add REST API resources
		  create cmd    → Add CLI commands
		  create job    → Add async job handlers
		  create mq     → Add message queue consumers
		  create mcp    → Add MCP tool namespaces
		  create micro  → Add micro-frontend sub-applications to a console
		  create crd    → Add a REST resource (CRD) to a declserver

		DECLARATIVE PLATFORM (kube-apiserver + kube-controller-manager style):
		  create declserver         → Declarative (aggregated) API server skeleton
		  create crd                → Add a watched REST resource to a declserver
		  create controller-manager → Controller aggregation binary (--controllers)
		  create controller         → Add a controller watching a CRD resource

		OPERATOR (controller-runtime style):
		  create operator     → Standalone operator skeleton (owns CRDs + controllers)
		  create operator-api → Add a CRD + its controller to an operator
	`)

// NewCmdCreate returns the root 'create' command with its subcommands.
func NewCmdCreate(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	cmd := &cobra.Command{
		Use:                   "create [command]",
		DisableFlagsInUseLine: true,
		Short:                 "Create a new project",
		Long:                  createLongDesc,
		SilenceUsage:          true, // Do not print usage on user errors
		// Show help when no subcommand is provided.
		Annotations: map[string]string{
			cobrax.AnnotationArgPrefix + "0": "Subcommand to execute: api, mq, job, cmd, mcp, project, or quickstart.",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	// Allow visiting child flags without requiring explicit subcommand.
	cmd.TraverseChildren = true

	// Persistent flags inherited by all subcommands.
	cmd.PersistentFlags().BoolP("force", "f", false, "Force overwriting of existing files")

	// Membership gate: every leaf-command execution is billed to the platform
	// first, and a failure rejects it. Parent commands and --help are not counted.
	cmd.PersistentPreRunE = cmdutil.GatePreRunE(cmd, f)

	// Add subcommands.
	cmd.AddCommand(NewCmdQuickstart(f, ioStreams))
	cmd.AddCommand(NewCmdProject(f, ioStreams))

	cmd.AddCommand(NewCmdWebServer(f, ioStreams))
	cmd.AddCommand(NewCmdAPI(f, ioStreams))

	cmd.AddCommand(NewCmdJobServer(f, ioStreams))
	cmd.AddCommand(NewCmdJob(f, ioStreams))

	cmd.AddCommand(NewCmdMQServer(f, ioStreams))
	cmd.AddCommand(NewCmdMQ(f, ioStreams))

	cmd.AddCommand(NewCmdMCPServer(f, ioStreams))
	cmd.AddCommand(NewCmdMCP(f, ioStreams))

	cmd.AddCommand(NewCmdCLITool(f, ioStreams))
	cmd.AddCommand(NewCmdCmd(f, ioStreams))

	cmd.AddCommand(NewCmdConsole(f, ioStreams))
	cmd.AddCommand(NewCmdMicro(f, ioStreams))

	cmd.AddCommand(NewCmdDeclServer(f, ioStreams))
	cmd.AddCommand(NewCmdCRD(f, ioStreams))

	cmd.AddCommand(NewCmdControllerManager(f, ioStreams))
	cmd.AddCommand(NewCmdController(f, ioStreams))

	cmd.AddCommand(NewCmdOperator(f, ioStreams))
	cmd.AddCommand(NewCmdOperatorAPI(f, ioStreams))

	return cmd
}
