// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	genericiooptions "k8s.io/cli-runtime/pkg/genericiooptions"
)

// runFixture is a checkout whose services are command lines, so that something
// can actually be run without a compiled binary: `compose exec` and `compose run` are
// about the environment and the invocation, not about what the binary does.
const runCatalog = `version: 2
environment:
  FROM_CATALOG: yes
processes:
  sayer:
    port: none
    command: "echo hello"
    env:
      FROM_PROCESS: yes
`

// runVerb runs one of the two child verbs and returns what it wrote.
func runVerb(t *testing.T, verb string, o *Options) (string, error) {
	t.Helper()
	out := &strings.Builder{}
	o.streams = genericiooptions.IOStreams{Out: out, ErrOut: &strings.Builder{}}
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	cmd.SetOut(out)
	cmd.SetErr(o.streams.ErrOut)

	var err error
	switch verb {
	case "exec":
		err = runExec(cmd, o)
	case "run":
		err = runRun(cmd, o)
	default:
		t.Fatalf("no such verb %q", verb)
	}
	return out.String(), err
}

// TestExecRunsTheCommandItWasGiven: the child's words are the child's, flags and
// all, and the exit status comes back.
func TestExecRunsTheCommandItWasGiven(t *testing.T) {
	configFixture(t, runCatalog)

	out, err := runVerb(t, "exec", &Options{
		Services:    []string{"sayer"},
		Passthrough: []string{"/bin/sh", "-c", "echo one; echo two"},
	})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if !strings.Contains(out, "one") || !strings.Contains(out, "two") {
		t.Errorf("the command's output did not come through: %q", out)
	}
}

// TestExecGivesTheChildTheServicesEnvironment: the whole point of the verb. It
// is what answers "which variables does this service actually see".
func TestExecGivesTheChildTheServicesEnvironment(t *testing.T) {
	configFixture(t, runCatalog)

	out, err := runVerb(t, "exec", &Options{
		Services: []string{"sayer"},
		Passthrough: []string{"/bin/sh", "-c",
			"echo p=$ONEX_PROC_NAME c=$FROM_CATALOG o=$FROM_PROCESS"},
	})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if !strings.Contains(out, "p=sayer") {
		t.Errorf("the child does not know which process it is: %q", out)
	}
	if !strings.Contains(out, "c=yes") {
		t.Errorf("the catalog's environment did not reach the child: %q", out)
	}
	if !strings.Contains(out, "o=yes") {
		t.Errorf("the process's own environment did not reach the child: %q", out)
	}
}

// TestRunRunsTheServicesOwnCommand: `run` does not take a command, it takes the
// service's — the same invocation the supervisor would make.
func TestRunRunsTheServicesOwnCommand(t *testing.T) {
	configFixture(t, runCatalog)

	out, err := runVerb(t, "run", &Options{Services: []string{"sayer"}})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out, "hello") {
		t.Errorf("the service's own command did not run: %q", out)
	}
}

// TestRunAppendsExtraArgumentsToTheCommandLine: a `command` is a line handed to a
// shell, so extra words are appended to it as text — the rule the supervisor
// applies, which is what keeps `run` and `up` agreeing about what an argument
// means.
func TestRunAppendsExtraArgumentsToTheCommandLine(t *testing.T) {
	configFixture(t, runCatalog)

	out, err := runVerb(t, "run", &Options{
		Services:    []string{"sayer"},
		Passthrough: []string{"world", "--loud"},
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out, "hello world --loud") {
		t.Errorf("the extra arguments were not appended to the line: %q", out)
	}
}

// TestBothVerbsRefuseToSpanCheckouts: "a service's environment" is only a
// question about one of them, and running the child once per checkout would be a
// surprise rather than a feature.
func TestBothVerbsRefuseToSpanCheckouts(t *testing.T) {
	configFixture(t, runCatalog)

	for _, verb := range []string{"exec", "run"} {
		if _, err := runVerb(t, verb, &Options{All: true, Services: []string{"sayer"}}); err == nil {
			t.Errorf("%s accepted -a", verb)
		}
		// And naming two services is refused too: there is no such thing as
		// their environment.
		if _, err := runVerb(t, verb, &Options{Services: []string{"sayer", "agent"}}); err == nil {
			t.Errorf("%s accepted two services", verb)
		}
	}
}

// TestCommandAfterHandlesBothSpellings: `-- command` and `command` have to reach
// the same place. Which one a person writes depends on whether they are thinking
// about this command's flags or the child's.
func TestCommandAfterHandlesBothSpellings(t *testing.T) {
	cases := []struct {
		name string
		args []string
		dash int
		want []string
	}{
		{"plain", []string{"sayer", "ls", "-l"}, -1, []string{"ls", "-l"}},
		{"with a dash", []string{"sayer", "--", "ls", "-l"}, -1, []string{"ls", "-l"}},
		{"dash consumed", []string{"sayer", "ls", "-l"}, 1, []string{"ls", "-l"}},
		{"nothing at all", []string{"sayer"}, -1, nil},
		{"only a dash", []string{"sayer", "--"}, -1, nil},
		{"a dash is not the command", []string{"sayer", "--", "--"}, -1, []string{"--"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commandAfter(tc.args, tc.dash)
			if strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("commandAfter(%v, %d) = %v, want %v", tc.args, tc.dash, got, tc.want)
			}
		})
	}
}
