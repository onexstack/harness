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

	"code.feizaonet.com/ai/harness/internal/harness/service/api"
)

// runControlVerb runs pause or unpause the way the command line would.
func runControlVerb(t *testing.T, verb string, o *Options) (string, error) {
	t.Helper()
	out := &strings.Builder{}
	o.streams = genericiooptions.IOStreams{Out: out, ErrOut: &strings.Builder{}}
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	spec := controlVerbSpec{
		o: o, verb: verb, did: verb + "d",
		call: func(_ *api.Client, _ string) error { return nil },
	}
	err := runControl(cmd, o, spec)
	return out.String(), err
}

// TestPauseNeedsASupervisorAndSaysSo: these verbs act on a running supervisor,
// and "there is none" is a different answer from "done" — a caller that was told
// nothing would have no way to know the service is still running.
func TestPauseNeedsASupervisorAndSaysSo(t *testing.T) {
	configFixture(t, runCatalog)

	for _, verb := range []string{"pause", "unpause"} {
		_, err := runControlVerb(t, verb, &Options{Services: []string{"sayer"}})
		if err == nil {
			t.Fatalf("%s without a supervisor succeeded", verb)
		}
		for _, want := range []string{"supervisor", "harness compose up"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error = %v, want it to mention %q", verb, err, want)
			}
		}
	}
}

// TestPauseRefusesToSpanCheckouts: a pause is a message to one supervisor, and
// there is one per checkout.
func TestPauseRefusesToSpanCheckouts(t *testing.T) {
	configFixture(t, runCatalog)

	if _, err := runControlVerb(t, "pause", &Options{All: true, Services: []string{"sayer"}}); err == nil {
		t.Error("pause accepted -a")
	}
	// And a dry run, which for these verbs would have to mean "do not send the
	// signal" — which is not a preview of anything the state does not say.
	if _, err := runControlVerb(t, "pause", &Options{DryRun: true, Services: []string{"sayer"}}); err == nil {
		t.Error("pause accepted --dry-run")
	}
}
