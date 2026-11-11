// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package cmd_test

import (
	"os"
	"strings"
	"testing"
)

// The config loader must be handed the variable `--config` writes to — not a
// value read before the flags were parsed.
//
// # The failure this exists for
//
// `harness --config prod.yaml` did nothing. The loader was built with
// `ptr.To(viper.GetString(clioptions.FlagConfig))`; that call runs while the
// command tree is being *constructed*, before cobra has parsed argv, so it
// always saw the zero value and froze it into a pointer. At init time the loader
// dereferenced "" and took its documented fallback — search the default config
// directories — and used whatever it found there. Every run looked normal. The
// file the user named was simply never the one loaded, and the only way to
// notice was to point `--config` at a path that does not exist and see that
// nothing complained.
//
// # Why the question is asked of the source
//
// The wrong version and the right one compile identically, and both pass a unit
// test that hands the loader a path — the difference is entirely *when* an
// expression is evaluated relative to cobra's own sequence. Driving that
// in-process means running the whole cobra bootstrap, and the failure this bug
// produces is `os.Exit(1)`, which a test binary cannot survive. So the check is
// on the two facts that have to line up, one in each file:
//
//   - cmd.go hands the loader the address of the field the flag is bound to;
//   - options.go binds the flag to that same field.
//
// Either one alone can look correct while the pair is wrong.
func TestTheConfigLoaderIsHandedTheFlagsVariable(t *testing.T) {
	call := firstLineContaining(t, "cmd.go", "core.OnInitialize(")
	if call == "" {
		t.Fatal("cmd.go no longer calls core.OnInitialize — this test is no longer checking what it claims to")
	}

	// A value read at construction time cannot reflect a flag parsed later.
	if strings.Contains(call, "viper.GetString") || strings.Contains(call, "ptr.To(") {
		t.Errorf("the config loader is handed an expression evaluated before the flags are parsed, "+
			"so --config never reaches it:\n  %s", call)
	}
	if !strings.Contains(call, "&opts.Config") {
		t.Errorf("the config loader is not handed the variable --config is bound to:\n  %s", call)
	}

	// The other half of the pair: the flag has to write into the very field the
	// loader reads. `&o.Config` here and `&opts.Config` above are the same field
	// because AddFlags' receiver is the *Options value cmd.go holds.
	bind := firstLineContaining(t, optionsFile, "StringVar(&o.Config")
	if bind == "" {
		t.Errorf("%s no longer binds the config flag to o.Config — update this test with the field it uses now", optionsFile)
	}
}

// optionsFile is the unit that owns the flag definition, relative to this
// package's directory.
const optionsFile = "../util/options/options.go"

func firstLineContaining(t *testing.T, path, needle string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}

	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, needle) {
			return strings.TrimSpace(line)
		}
	}
	return ""
}
