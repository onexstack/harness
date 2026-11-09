package prd

import (
	"testing"

	"k8s.io/cli-runtime/pkg/genericiooptions"
)

// TestPRDTUIFlag verifies the opt-in --tui flag is registered as a local flag
// on every subcommand that honours it, so it shows up in each subcommand's
// "Options:" help section (this project's kubectl-style help only lists local
// flags, not inherited persistent flags).
func TestPRDTUIFlag(t *testing.T) {
	root := NewCmdPRD(nil, genericiooptions.IOStreams{})
	if root == nil {
		t.Fatal("NewCmdPRD returned nil")
	}

	for _, name := range []string{"run", "status", "verify", "review", "translate", "report"} {
		child, _, err := root.Find([]string{name})
		if err != nil || child == nil {
			t.Fatalf("%s subcommand not reachable: %v", name, err)
		}
		f := child.Flags().Lookup(flagTUI)
		if f == nil {
			t.Errorf("%s: expected local --tui flag, got none", name)
			continue
		}
		if f.DefValue != "false" {
			t.Errorf("%s: expected --tui default false, got %q", name, f.DefValue)
		}
	}
}

// TestPRDOtherFlags verifies the secondary display/log flags are registered on
// the commands that honour them.
func TestPRDOtherFlags(t *testing.T) {
	root := NewCmdPRD(nil, genericiooptions.IOStreams{})

	for _, name := range []string{"run", "status", "report"} {
		child, _, err := root.Find([]string{name})
		if err != nil {
			t.Fatalf("%s subcommand not reachable: %v", name, err)
		}
		if child.Flags().Lookup(flagNoColor) == nil {
			t.Errorf("%s: expected local --no-color flag", name)
		}
	}

	run, _, _ := root.Find([]string{"run"})
	if run.Flags().Lookup("log-file") == nil {
		t.Error("run: expected --log-file flag")
	}
}
