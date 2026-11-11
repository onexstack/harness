// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

// Package mcp exposes harness's Cobra commands as MCP (Model Context Protocol)
// tools, so AI assistants such as Claude can invoke harness directly.
package mcp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/feizaonet/cobrax"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/mcpauth"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

const (
	transportStdio          = "stdio"
	transportSSE            = "sse"
	transportStreamableHTTP = "streamable-http"

	defaultAddr = ":8090"
	// mcpTokenEnv carries the token for the network transports. The flag
	// overrides it; setting neither and not asking for --mcp-insecure is a
	// refusal to start.
	mcpTokenEnv = "HARNESS_MCP_TOKEN"
	serverName  = "harness-mcp-server"
	serverVer   = "1.0.0"
)

var mcpLong = templates.LongDesc(`
	Start an MCP (Model Context Protocol) server that exposes harness's
	subcommands as tools, so AI assistants such as Claude can drive
	project scaffolding directly.

	Three transports are supported via --mcp-transport/-t:
	  stdio            Talk MCP over stdin/stdout (default). This is the
	                    transport used by Claude Code/Desktop for local servers.
	  sse               Serve MCP over Server-Sent Events (HTTP).
	  streamable-http   Serve MCP over the Streamable HTTP transport.
`)

var mcpExample = templates.Examples(`
	# Start the MCP server over stdio (for Claude Code/Desktop)
	harness mcp

	# Start the MCP server over SSE on :8090
	harness mcp --mcp-transport sse --addr :8090

	# Start the MCP server over Streamable HTTP on :8090
	harness mcp -t streamable-http --addr :8090
`)

// Options holds the flags for the mcp command.
type Options struct {
	Transport string
	Addr      string
	BaseURL   string
	WorkDir   string

	// Token authenticates callers of the sse and streamable-http transports.
	// It is required unless Insecure is set; see mcpauth.
	Token string

	// Insecure runs a network transport with no authentication.
	//
	// It exists because there are deployments where it is right — a listener
	// bound to loopback, behind an authenticating proxy, or on a machine where
	// the socket is already the trust boundary. It is a flag rather than a
	// default so that reaching that state is a decision somebody wrote down.
	Insecure bool

	// credentials reads the credential configuration to hand to each tool
	// subprocess, as NAME=value pairs.
	//
	// # Why this is needed at all
	//
	// cobrax runs each tool as a subprocess of this binary, which inherits this
	// process's environment. That is enough when the credential came from an
	// environment variable — and not when it came from a flag, which the child
	// never sees. A user who typed `--user.access-key` on the server command
	// would then find that the tools it runs on their behalf are unauthenticated,
	// with nothing anywhere saying so.
	//
	// # Why it is a function and not a slice
	//
	// It has to be read *after* the flags are parsed. The command tree is built
	// before cobra parses anything, so a slice computed here would be taken from
	// an options struct whose fields are all still empty — and the failure is
	// silent: every tool call runs unauthenticated while the server believes it
	// passed a credential along. A closure defers the read to the moment it is
	// meaningful.
	credentials func() []string

	genericiooptions.IOStreams
}

// NewCmdMCP returns a cobra command that starts an MCP server exposing
// harness's other subcommands as MCP tools.
//
// cmdFactory must return a fresh *cobra.Command tree rooted at the harness
// root command every time it is called; NewCmdMCP passes it straight through
// to cobrax's in-process execution model, which calls it once per tool
// invocation so that no state leaks between calls.
func NewCmdMCP(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, cmdFactory func() *cobra.Command) *cobra.Command {
	o := &Options{
		Transport: transportStdio,
		Addr:      defaultAddr,
		IOStreams: ioStreams,
		credentials: func() []string {
			return credentialEnv(f.GetOptions())
		},
		// The environment is the default so that a supervisor can start the
		// server without the token appearing in the process arguments, where
		// `ps` would show it to every user on the machine.
		Token: os.Getenv(mcpTokenEnv),
	}

	cmd := &cobra.Command{
		Use:     "mcp",
		Short:   "Start an MCP server exposing harness commands as tools",
		Long:    mcpLong,
		Example: mcpExample,
		RunE: func(cmd *cobra.Command, args []string) error {
			return o.Run(cmd.Context(), cmdFactory)
		},
	}

	cmd.Flags().StringVarP(&o.Transport, "mcp-transport", "t", o.Transport,
		fmt.Sprintf("MCP transport to use, one of: %s, %s, %s", transportStdio, transportSSE, transportStreamableHTTP))
	cmd.Flags().StringVar(&o.Addr, "addr", o.Addr, "Listen address for the sse/streamable-http transports")
	cmd.Flags().StringVar(&o.BaseURL, "base-url", o.BaseURL, "Publicly reachable base URL to advertise (sse/streamable-http only, defaults to derived from --addr)")
	cmd.Flags().StringVarP(&o.WorkDir, "workdir", "d", o.WorkDir, "Working directory for the MCP server. Tools that fall back to os.Getwd() (e.g. 'create webserver' without an explicit dir) use this directory. Defaults to the user's home directory.")
	// The default is o.Token, not "": pflag assigns the default to the target
	// when the flag is registered, so a literal here would overwrite the value
	// just read from the environment. The neighbouring flags pass o.X for the
	// same reason.
	cmd.Flags().StringVar(&o.Token, "mcp-token", o.Token, "Bearer token required from sse/streamable-http callers (or HARNESS_MCP_TOKEN)")
	cmd.Flags().BoolVar(&o.Insecure, "mcp-insecure", false, "Serve sse/streamable-http with no authentication. Only safe when the listen address is already private")

	// Membership gate: starting the server bills the platform once. Each tool
	// invocation is a separate child process and is billed again on its own.
	cmd.PersistentPreRunE = cmdutil.GatePreRunE(cmd, f)

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "mcp-transport", []string{transportStdio, transportSSE, transportStreamableHTTP})

	return cmd
}

// mcpCmdSelector decides which of harness's commands become MCP tools.
//
// It excludes "mcp" itself (starting a server from inside a tool call makes no
// sense) and "upgrade" (interactive stdin prompt, and it self-modifies the
// installed binary, which is unsafe to run as an unattended tool call). Other
// commands opt out individually via the cobrax.AnnotationMCPTool: "false"
// annotation (e.g. "prd run", which spawns its own Claude Code agents and runs
// to completion).
//
// `harness auth` is excluded with the same intent as the other two, but for a
// different reason: this group is not a tool that cannot work over MCP, it is
// one that must not be callable by a model. It changes which identity the CLI
// presents and reports the account and quota behind that identity, and a tool
// that can sign the user out has no place in a tool list an assistant chooses
// from.
func mcpCmdSelector() cobrax.CmdSelector {
	// chat login/logout are excluded with auth: a tool that can obtain a
	// credential — or delete every stored one — is an identity operation, not
	// something a model should choose from a tool list. The chat session
	// itself (`chat`) stays available; only its credential commands go.
	excluded := cobrax.ExcludeCmdsContaining(
		"harness mcp", "harness upgrade", "harness auth",
		"harness chat login", "harness chat logout", "harness asset-keyd",
	)

	return func(cmd *cobra.Command) bool {
		// The root command is a namespace, not a tool. cobrax names a tool
		// after the sub-command path, and the root has none — registering it
		// would publish a tool named "" that every client sees at the top of
		// its tool list. Its sub-commands are the tools; it is not one.
		if !cmd.HasParent() {
			return false
		}

		return excluded(cmd)
	}
}

// Run starts the MCP server using the configured transport.
func (o *Options) Run(ctx context.Context, cmdFactory func() *cobra.Command) error {
	// A network transport means the tools run on the server side, against the
	// server's filesystem. The subprocess that runs each tool call inherits this
	// process's environment and nothing else, which is why the credential is
	// pushed into it below. The free-allowance gate needs no such help: it is
	// part of every child's command tree, and the counter lives in the same
	// $HOME that the child inherits.

	// Configuration the CLI no longer accepts is refused here rather than in
	// every child: a tool subprocess that silently ran anonymous would look like
	// a broken credential instead of a removed one.
	if err := cmdutil.RemovedCredentialError(); err != nil {
		return err
	}

	// The credential, so that tool calls which reach OneX do so as this user.
	// A credential supplied by flag reaches the child only because of this —
	// and read here rather than at construction, because the flags are parsed
	// between the two.
	if err := o.applyCredentialEnv(); err != nil {
		return err
	}

	// Ensure the working directory is predictable so that tools which
	// fall back to os.Getwd() (e.g. "create webserver" without an
	// explicit dir argument) never write into unexpected locations.
	//
	// Priority:
	//   1. --workdir flag (if set by the user)
	//   2. Original working directory (preserved from process start)
	//   3. User's home directory (safe fallback)
	//
	// We intentionally do NOT default to $HOME. Defaulting to $HOME
	// causes tools that resolve module paths from os.Getwd() to return
	// garbage values (e.g., "colin.kong" from filepath.Base($HOME)).
	// Instead, we preserve the working directory the process was started
	// with, which is typically the user's project directory.
	workDir := o.WorkDir
	if workDir == "" {
		if cwd, err := os.Getwd(); err == nil {
			workDir = cwd
		}
	}
	if workDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			workDir = home
		}
	}
	if workDir != "" {
		if err := os.Chdir(workDir); err != nil {
			fmt.Fprintf(o.ErrOut, "Warning: could not change working directory to %s: %v\n", workDir, err)
		}
	} else {
		fmt.Fprintf(o.ErrOut, "Warning: could not determine a working directory; tools may write into unexpected locations.\n")
	}

	selector := cobrax.Selector{CmdSelector: mcpCmdSelector()}

	srv, err := cobrax.NewMCPServer(cobrax.MCPOptions{
		Enabled:    true,
		Addr:       o.Addr,
		Name:       serverName,
		Version:    serverVer,
		BaseURL:    o.BaseURL,
		Subprocess: true, // run each tool as a subprocess so long-running commands survive client timeout
	}, cmdFactory, cobrax.WithSelectors(selector))
	if err != nil {
		return fmt.Errorf("failed to build MCP server: %w", err)
	}

	raw := srv.RawMCPServer()

	switch o.Transport {
	case transportStdio:
		// No listener, so no token: the boundary is the process boundary, and
		// the only caller is whoever started this process. See internal/harness/mcpauth.
		fmt.Fprintln(o.ErrOut, "Starting MCP server over stdio")
		return mcpserver.ServeStdio(raw)

	case transportSSE:
		// mcp-go builds its own http.Server in Start; handing it one we built
		// lets the token check sit in the handler chain without replacing the
		// lifecycle methods (which is what keeps SSE session teardown working).
		httpSrv := &http.Server{}
		network := mcpserver.NewSSEServer(raw,
			mcpserver.WithBaseURL(o.effectiveBaseURL()),
			mcpserver.WithHTTPServer(httpSrv))

		guard, err := o.guard(network, "SSE")
		if err != nil {
			return err
		}
		httpSrv.Handler = guard
		return o.serveHTTP(ctx, network, "SSE")

	case transportStreamableHTTP:
		httpSrv := &http.Server{}
		network := mcpserver.NewStreamableHTTPServer(raw,
			mcpserver.WithStreamableHTTPServer(httpSrv))

		guard, err := o.guard(network, "Streamable HTTP")
		if err != nil {
			return err
		}

		// A mux, not the handler directly. mcp-go's Start installs one routing
		// `streamableHTTPPath` to the server; its ServeHTTP dispatches on the
		// method alone and never looks at the path. Serving the handler bare
		// would therefore answer POSTs to every path on this listener, which is
		// a wider surface than the one this transport had before.
		mux := http.NewServeMux()
		mux.Handle(streamableHTTPPath, guard)
		httpSrv.Handler = mux
		return o.serveHTTP(ctx, network, "Streamable HTTP")

	default:
		return fmt.Errorf("unsupported --mcp-transport %q: must be one of %s, %s, %s",
			o.Transport, transportStdio, transportSSE, transportStreamableHTTP)
	}
}

// streamableHTTPPath is the path mcp-go's streamable transport serves on by
// default. It is not configurable here, so it is a constant rather than a lookup:
// a name for the one value both this package and the library have to agree on.
const streamableHTTPPath = "/mcp"

// guard puts the token check in front of a network transport's handler.
//
// It refuses to build the chain when no token was configured, rather than
// returning the handler unwrapped: an unauthenticated listener is the state this
// package exists to make impossible, and the way to reach it is the explicit
// --mcp-insecure, which says on stderr what it is doing.
func (o *Options) guard(next http.Handler, label string) (http.Handler, error) {
	if o.Insecure {
		fmt.Fprintf(o.ErrOut,
			"WARNING: the MCP %s transport is serving with NO authentication. "+
				"Anything that can reach %s can run harness tools, which write files. "+
				"Use --mcp-token unless the address is already private.\n",
			label, o.Addr)
		return next, nil
	}

	middleware, err := mcpauth.RequireToken(o.Token)
	if err != nil {
		return nil, err
	}
	return mcpauth.Chain(next, middleware), nil
}

// applyCredentialEnv hands this process's credential configuration to the
// subprocess each tool call runs in.
//
// It is a no-op when nothing is configured, and it never overwrites a variable
// that is already set: an operator who exported HARNESS_USER_ACCESS_KEY meant it,
// and a flag on this command should not silently take precedence for the child.
func (o *Options) applyCredentialEnv() error {
	var env []string
	if o.credentials != nil {
		env = o.credentials()
	}

	for _, pair := range env {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" || value == "" {
			continue
		}
		if os.Getenv(name) != "" {
			continue
		}
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("could not pass %s to tool subprocesses: %w", name, err)
		}
	}
	return nil
}

// credentialEnv renders a credential configuration as environment assignments.
//
// Only the OneX credentials are carried: the address and the four ways of naming
// an identity. Nothing else from the CLI's options is meaningful to a tool call,
// and copying the whole configuration would put values into a child's
// environment that nothing there reads.
func credentialEnv(opts *clioptions.Options) []string {
	if opts == nil {
		return nil
	}

	var env []string
	add := func(name, value string) {
		if value != "" {
			env = append(env, name+"="+value)
		}
	}

	if gw := opts.GatewayOptions; gw != nil {
		add("HARNESS_GATEWAY_ADDRESS", gw.Addr)
	}
	if user := opts.UserOptions; user != nil {
		add("HARNESS_USER_ACCESS_KEY", user.AccessKey)
		add("HARNESS_USER_SECRET_KEY", user.SecretKey)
		add("HARNESS_USER_LABEL", user.Label)
	}
	return env
}

// httpServer is the common surface shared by mcpserver.SSEServer and
// mcpserver.StreamableHTTPServer that Run needs to start/stop them.
type httpServer interface {
	Start(addr string) error
	Shutdown(ctx context.Context) error
}

func (o *Options) serveHTTP(ctx context.Context, srv httpServer, label string) error {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(ch)

	go func() {
		select {
		case <-ch:
		case <-ctx.Done():
		}
		if err := srv.Shutdown(context.Background()); err != nil {
			fmt.Fprintf(o.ErrOut, "error shutting down MCP %s server: %v\n", label, err)
		}
	}()

	fmt.Fprintf(o.ErrOut, "Starting MCP %s server on %s\n", label, o.Addr)
	if err := srv.Start(o.Addr); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("MCP %s server error: %w", label, err)
	}
	return nil
}

func (o *Options) effectiveBaseURL() string {
	if o.BaseURL != "" {
		return o.BaseURL
	}
	addr := o.Addr
	if len(addr) > 0 && addr[0] == ':' {
		return fmt.Sprintf("http://localhost%s", addr)
	}
	return fmt.Sprintf("http://%s", addr)
}
