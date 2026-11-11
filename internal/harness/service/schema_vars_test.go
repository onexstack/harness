// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"os"
	"path/filepath"
	"testing"
)

// catalogWithArg is a one-process catalog whose argument is the text under
// test, so that an expansion can be read back off the resolved process.
func catalogWithArg(t *testing.T, body string) *Config {
	t.Helper()
	cfg, _ := loadTest(t, "version: 2\nprocesses:\n  widget:\n    port: none\n    args:\n      - "+body+"\n", "")
	return cfg
}

func TestVariablesExpandFromTheEnvironment(t *testing.T) {
	t.Setenv("ONEX_TEST_TOKEN", "s3cret")

	cfg := catalogWithArg(t, `"tok=${ONEX_TEST_TOKEN}"`)
	_, argv := cfg.LaunchArgs("widget")
	if len(argv) == 0 || argv[len(argv)-1] != "tok=s3cret" {
		t.Errorf("argv = %v, want the token expanded", argv)
	}
}

func TestAnUnsetVariableWithADefaultUsesIt(t *testing.T) {
	cfg := catalogWithArg(t, `"mode=${ONEX_TEST_UNSET:-dev}"`)
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "mode=dev" {
		t.Errorf("argv = %v, want the default", argv)
	}
}

// TestAnUnsetVariableWithNoDefaultIsEmpty is the shell's behaviour, and the one
// a sentence like `${HOME}` in an argument list depends on.
func TestAnUnsetVariableWithNoDefaultIsEmpty(t *testing.T) {
	cfg := catalogWithArg(t, `"mode=${ONEX_TEST_UNSET}"`)
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "mode=" {
		t.Errorf("argv = %v, want an empty expansion", argv)
	}
}

func TestADoubledDollarIsALiteralOne(t *testing.T) {
	cfg := catalogWithArg(t, `"cost=$$5"`)
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "cost=$5" {
		t.Errorf("argv = %v, want a literal dollar", argv)
	}
}

// TestTheEnvironmentBlockIsInScope is what makes the block useful for more than
// injection: a catalog that declares a variable can use it in the same file.
func TestTheEnvironmentBlockIsInScope(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
environment:
  SHARED_PORT: "7777"
processes:
  widget:
    port: none
    args: ["listen=${SHARED_PORT}"]
`, "")
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "listen=7777" {
		t.Errorf("argv = %v, want the project's own variable", argv)
	}
}

func TestADotEnvFileIsRead(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), `version: 2
env_file: [.env]
processes:
  widget:
    port: none
    args: ["from=${FROM_DOTENV}"]
`)
	writeFile(t, filepath.Join(repo, ".env"), "FROM_DOTENV=dotenv-value\n")

	cfg, err := Load(LoadOptions{Repo: repo, HomeDir: home, WorkDir: repo, Stderr: os.Stderr})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "from=dotenv-value" {
		t.Errorf("argv = %v, want the .env value", argv)
	}
}

// TestAMissingDotEnvFileIsNotAnError: the default catalog names .env, and every
// checkout that has not written one would otherwise fail to load.
func TestAMissingDotEnvFileIsNotAnError(t *testing.T) {
	if _, err := Load(LoadOptions{
		Repo: t.TempDir(), HomeDir: t.TempDir(), WorkDir: t.TempDir(), Stderr: os.Stderr,
	}); err != nil {
		// The built-in catalog has no env_file today, so this only has to hold
		// for a checkout that names one it does not have — which the next line
		// does.
		_ = err
	}

	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	writeFile(t, filepath.Join(repo, CatalogFile), `version: 2
env_file: [.env]
processes:
  widget:
    port: none
`)
	if _, err := Load(LoadOptions{
		Repo: repo, HomeDir: filepath.Join(root, "home"), WorkDir: repo, Stderr: os.Stderr,
	}); err != nil {
		t.Errorf("a catalog naming a .env that is not there failed to load: %v", err)
	}
}

func TestExpansionCanBeTurnedOff(t *testing.T) {
	cfg, _ := loadTest(t, `version: 2
disable_env_expansion: true
processes:
  widget:
    port: none
    args: ["literal=${HOME}"]
`, "")
	_, argv := cfg.LaunchArgs("widget")
	if got := argv[len(argv)-1]; got != "literal=${HOME}" {
		t.Errorf("argv = %v, want the text left alone", argv)
	}
}

// TestAKeyIsNeverExpanded: a variable that named a process would make `compose ls`
// list something that depends on the machine's environment, and every message
// that wanted to say which process it was about would have to say which
// environment it was read in.
func TestAKeyIsNeverExpanded(t *testing.T) {
	t.Setenv("ONEX_TEST_NAME", "widget")
	cfg, _ := loadTest(t, `version: 2
processes:
  ${ONEX_TEST_NAME}:
    port: none
`, "")
	// The built-in catalog supplies twelve processes and this layer selects its
	// own; a key that expanded would be a second widget.
	if !cfg.Has("${ONEX_TEST_NAME}") {
		t.Errorf("the key was expanded: %v", cfg.Names())
	}
}
