// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package mcp

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
)

// These tests pin the shape of the tool list an assistant sees.
//
// The selector is the only thing standing between the command tree and that
// list, and the two ways it can go wrong are opposite: too permissive and it
// publishes something a model must not call, too strict and a command silently
// disappears from every client. Neither is visible in the server's output, so
// each is asserted here by name.

func TestMCPCmdSelector(t *testing.T) {
	root := &cobra.Command{Use: "harness"}

	// newChild attaches a sub-command so that CommandPath() resolves to the
	// path a real invocation would have, e.g. "harness create api".
	newChild := func(parent *cobra.Command, name string) *cobra.Command {
		child := &cobra.Command{Use: name}
		parent.AddCommand(child)

		return child
	}

	version := newChild(root, "version")
	mcpCmd := newChild(root, "mcp")
	upgrade := newChild(root, "upgrade")
	auth := newChild(root, "auth")
	authLogin := newChild(auth, "login")
	create := newChild(root, "create")
	createAPI := newChild(create, "api")

	selector := mcpCmdSelector()

	tests := []struct {
		name string
		cmd  *cobra.Command
		want bool
	}{
		// The root command has no sub-command path, so cobrax would derive the
		// empty tool name "" for it. It is a namespace, not a tool.
		{"root command is not a tool", root, false},

		{"sub-command is a tool", version, true},
		{"nested sub-command is a tool", createAPI, true},

		{"starting a server from within a tool call is not a tool", mcpCmd, false},
		{"self-modifying the installed binary is not a tool", upgrade, false},

		// `auth` changes which identity the CLI presents, and a tool that can
		// sign the user out must not be selectable by a model. The whole group
		// goes, not just the top-level command.
		{"the identity group is not a tool", auth, false},
		{"nor is anything under it", authLogin, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, selector(tt.cmd))
		})
	}
}
