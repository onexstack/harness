// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package service

import "testing"

func TestABinaryProcessIsNotRunThroughAShell(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  alpha:\n    port: none\n", "")

	bin, argv := cfg.LaunchArgs("alpha")
	if bin != cfg.BinPath("alpha") {
		t.Errorf("bin = %q, want the built binary", bin)
	}
	want := []string{"--config", cfg.ConfigPath("alpha")}
	if !equalStrings(argv, want) {
		t.Errorf("argv = %v, want %v", argv, want)
	}
}

// TestACommandIsALineHandedToTheShell: a catalog writing a pipeline means the
// pipeline, and the previous reading — that `command` is a path — made
// `echo one | tr a-z A-Z` a lookup for a file with that name.
func TestACommandIsALineHandedToTheShell(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    command: "echo one | tr a-z A-Z"
`, "")

	bin, argv := cfg.LaunchArgs("alpha")
	if bin != defaultShellCommand {
		t.Errorf("bin = %q, want the default shell", bin)
	}
	want := []string{defaultShellArgument, "echo one | tr a-z A-Z"}
	if !equalStrings(argv, want) {
		t.Errorf("argv = %v, want %v", argv, want)
	}
}

// TestACommandsArgsAreAppendedToItsLine: the difference between the two forms.
// A binary receives its args as argv; a command line receives them as text.
func TestACommandsArgsAreAppendedToItsLine(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    command: "echo one"
    args: ["--flag", "two"]
`, "")

	_, argv := cfg.LaunchArgs("alpha")
	want := []string{defaultShellArgument, "echo one --flag two"}
	if !equalStrings(argv, want) {
		t.Errorf("argv = %v, want %v", argv, want)
	}
}

// TestTheShellCanBeChosen: which shell a command line runs under is a property
// of the machine, not of the catalog, so the catalog may say which.
func TestTheShellCanBeChosen(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
shell:
  shell_command: /usr/local/bin/bash
  shell_argument: -lc
processes:
  alpha:
    port: none
    command: "echo one"
`, "")

	if got := cfg.ShellArgv(); !equalStrings(got, []string{"/usr/local/bin/bash", "-lc"}) {
		t.Errorf("ShellArgv = %v", got)
	}
	bin, argv := cfg.LaunchArgs("alpha")
	if bin != "/usr/local/bin/bash" || argv[0] != "-lc" {
		t.Errorf("LaunchArgs = (%q, %v), want the configured shell", bin, argv)
	}
}

func TestAShellThatSaysNothingGetsTheDefault(t *testing.T) {
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  alpha:\n    port: none\n", "")
	if got := cfg.ShellArgv(); !equalStrings(got, []string{defaultShellCommand, defaultShellArgument}) {
		t.Errorf("ShellArgv = %v, want the /bin/sh default", got)
	}
}

// TestAProcessWithNoConfigGetsNoConfigFlag: a kube-apiserver-style service is
// configured entirely by flags. The standard form would hand it `--config <file>`
// — an argument it does not accept, against a file that does not exist — so
// `config: none` is how a catalog says "mine is a plain argv".
func TestAProcessWithNoConfigGetsNoConfigFlag(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
processes:
  alpha:
    port: none
    config: none
    args: ["--etcd-servers=http://127.0.0.1:2379", "--secure-port=6444"]
`, "")

	if got := cfg.ConfigPath("alpha"); got != "" {
		t.Errorf("ConfigPath = %q, want empty for a process with no config file", got)
	}
	bin, argv := cfg.LaunchArgs("alpha")
	if bin != cfg.BinPath("alpha") {
		t.Errorf("bin = %q, want the built binary", bin)
	}
	want := []string{"--etcd-servers=http://127.0.0.1:2379", "--secure-port=6444"}
	if !equalStrings(argv, want) {
		t.Errorf("argv = %v, want %v", argv, want)
	}
}
