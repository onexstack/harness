// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package code

import (
	"strings"
	"testing"

	"github.com/feizaonet/cobrax"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	"github.com/onexstack/onexai/pkg/agentcli"
)

func TestCodeCommandWiresTheSupervisedTier(t *testing.T) {
	cmd := NewCmdCode(nil, genericiooptions.IOStreams{})

	// The three tiers are flags on one verb, and the supervised one is what the
	// chat's CLI backend is built on.
	for _, name := range []string{"native", "stream", "resume", "model", "workdir", "timeout", "log", "permission-mode"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("the --%s flag is not registered", name)
		}
	}

	// The default is the one that asks. A default that skips approvals is the
	// wrong default for a command a chat message can drive.
	flag := cmd.Flags().Lookup("permission-mode")
	if flag.DefValue != agentcli.PermissionStdio {
		t.Errorf("--permission-mode defaults to %q, want %q", flag.DefValue, agentcli.PermissionStdio)
	}
}

func TestCodeCommandIsNotAnMCPTool(t *testing.T) {
	cmd := NewCmdCode(nil, genericiooptions.IOStreams{})

	// Every tier owns the terminal and runs to completion; the supervised one
	// even waits on a human to approve tool calls. Exposed as an MCP tool it
	// would block the client with nobody able to answer.
	if got := cmd.Annotations[cobrax.AnnotationMCPTool]; got != "false" {
		t.Errorf("%s = %q, want \"false\"", cobrax.AnnotationMCPTool, got)
	}
}

func TestPromptFromArgs(t *testing.T) {
	// The prompt is the command's arguments, joined: a session needs something
	// to work on, and an empty one would start an agent with no task.
	if got, err := promptFromArgs([]string{"explain", "this", "repo"}); err != nil || got != "explain this repo" {
		t.Errorf("promptFromArgs() = %q, %v; want the arguments joined", got, err)
	}
	for _, args := range [][]string{nil, {}, {""}, {"", "  "}} {
		_, err := promptFromArgs(args)
		if err == nil {
			t.Errorf("promptFromArgs(%q) must report the missing prompt", args)
			continue
		}
		if !strings.Contains(err.Error(), "--stream") {
			t.Errorf("promptFromArgs(%q) error = %v, want it to name --stream", args, err)
		}
	}
}
