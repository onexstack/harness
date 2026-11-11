// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// The visible flag list is part of the CLI's contract, not an accident of which
// package registered what: `harness options` is what a new user reads, and a new
// dependency that injects a flag must not silently add to it.
func TestOnlyTheCoreFlagsAreVisible(t *testing.T) {
	root := NewHarnessCommand(HarnessOptions{
		IOStreams: genericiooptions.IOStreams{
			In:     bytes.NewReader(nil),
			Out:    &bytes.Buffer{},
			ErrOut: &bytes.Buffer{},
		},
	})

	var visible []string
	root.PersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" || strings.HasPrefix(f.Name, "test.") {
			return
		}
		visible = append(visible, f.Name)
	})
	sort.Strings(visible)

	want := []string{"config", "user.access-key", "user.secret-key"}
	if strings.Join(visible, ",") != strings.Join(want, ",") {
		t.Fatalf("visible flags = %v, want %v", visible, want)
	}
}

// Hidden does not mean removed: the environment variable and the flag still
// work, they are only out of the listing.
func TestAdvancedFlagsAreHiddenButPresent(t *testing.T) {
	root := NewHarnessCommand(HarnessOptions{
		IOStreams: genericiooptions.IOStreams{
			In:     bytes.NewReader(nil),
			Out:    &bytes.Buffer{},
			ErrOut: &bytes.Buffer{},
		},
	})

	for _, name := range []string{
		"v", "vmodule", "log-flush-frequency",
		"profile", "profile-output", "warnings-as-errors", "version",
		"gateway.address", "gateway.certificate-authority",
		"gateway.insecure-skip-tls-verify", "gateway.timeout",
		"user.label",
	} {
		flag := root.PersistentFlags().Lookup(name)
		if flag == nil {
			t.Errorf("--%s is no longer registered", name)
			continue
		}
		if !flag.Hidden {
			t.Errorf("--%s is still visible in the options list", name)
		}
	}
}

// The platform has one address for everyone; the flag exists for the exception,
// not as a required step.
func TestTheGatewayHasADefaultAddress(t *testing.T) {
	opts := clioptions.NewOptions()

	if opts.GatewayOptions.Addr != clioptions.DefaultGatewayAddress {
		t.Fatalf("gateway address = %q, want %q", opts.GatewayOptions.Addr, clioptions.DefaultGatewayAddress)
	}
}
