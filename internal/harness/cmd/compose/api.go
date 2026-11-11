// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/api"
)

const apiLong = `Ask a running supervisor something, and print what it says.

A supervisor that is up serves a small control surface: the state of every
process it watches, their recent output, and the two things you can ask it to do
to one of them. This command is that surface, without the command that would
normally carry the request — useful for a script, for checking what a supervisor
is really reporting, and for the requests no verb covers.

The endpoint is this checkout's unix socket, mode 0600, which is where compose up
listens unless it was asked for TCP. --addr reaches one that is listening on a
port, and --socket one at a path of your own.

The surface is documented: 'harness compose api /openapi.yaml' prints it.`

const apiExample = `  # Everything the supervisor is watching, as data
  harness compose api

  # One process
  harness compose api /v1/processes/agent

  # Its last twenty lines
  harness compose api /v1/processes/agent/log?tail=20

  # Restart it
  harness compose api -X POST /v1/processes/agent/restart

  # The document that describes all of this
  harness compose api /openapi.yaml

  # A supervisor on a port
  harness compose api --addr 127.0.0.1:8091 --token "$HARNESS_COMPOSE_TOKEN" /v1/state`

type upAPI struct {
	Method string
	Path   string
	Data   string
	Socket string
	Addr   string
	Token  string
}

func newCmdAPI(o *Options) *cobra.Command {
	a := &upAPI{Method: "GET", Path: "/v1/state"}
	cmd := &cobra.Command{
		Use:          "api [path]",
		Short:        "Ask the running supervisor directly, over its control socket",
		Long:         apiLong,
		Example:      apiExample,
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		Annotations:  verbAnnotations("Ask the running supervisor directly"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				a.Path = args[0]
			}
			return runAPI(cmd, o, a)
		},
	}
	cmd.Flags().StringVarP(&a.Method, "method", "X", "GET", "HTTP method")
	cmd.Flags().StringVarP(&a.Data, "data", "d", "", "Request body to send")
	cmd.Flags().StringVar(&a.Socket, "socket", "", "A supervisor's socket path, instead of this checkout's")
	cmd.Flags().StringVar(&a.Addr, "addr", "", "A supervisor's host:port, instead of this checkout's socket")
	cmd.Flags().StringVar(&a.Token, "token", "", "Bearer token, for a supervisor listening on a port")
	return cmd
}

func runAPI(cmd *cobra.Command, o *Options, a *upAPI) error {
	client, err := apiClient(cmd, o, a)
	if err != nil {
		return err
	}

	body, err := client.Raw(a.Method, a.Path, a.Data)
	// Printed before the error is returned: a failure from this surface carries
	// a body that says why, and dropping it would leave the reader with an HTTP
	// status and nothing else.
	if len(body) > 0 {
		_, _ = o.streams.Out.Write(body)
		if body[len(body)-1] != '\n' {
			fmt.Fprintln(o.streams.Out)
		}
	}
	if err != nil {
		return err
	}
	return nil
}

// apiClient decides which supervisor the request is for.
func apiClient(cmd *cobra.Command, o *Options, a *upAPI) (*api.Client, error) {
	switch {
	case a.Addr != "":
		return api.DialTCP(a.Addr, a.Token), nil
	case a.Socket != "":
		return api.Dial(a.Socket), nil
	}

	scope, err := svc.ResolveTargets(svc.TargetOptions{
		Namespace: o.Namespace, Explicit: o.ServiceConfig, Stderr: o.streams.ErrOut,
	})
	if err != nil {
		return nil, cmdutil.UsageErrorf(cmd, "%v", err)
	}
	if len(scope) != 1 || scope[0].Config == nil {
		return nil, fmt.Errorf("api asks one checkout's supervisor; narrow it with --namespace")
	}
	c, err := api.Reachable(scope[0].Config)
	if err != nil {
		return nil, fmt.Errorf("no supervisor is running for %s; `harness compose up` starts one",
			scope[0].Namespace.Name)
	}
	return c, nil
}
