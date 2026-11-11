// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

func rows() []svc.Result {
	return []svc.Result{
		{Service: "iam", Summary: svc.StateRunning},
		{Service: "agent", Summary: svc.StateStopped},
		{Service: "media", Summary: svc.StateForeign},
		{Service: "notify", Summary: svc.StateNoBin},
	}
}

func namesOf(rs []svc.Result) string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Service)
	}
	return strings.Join(out, " ")
}

// TestStatusKeepsOnlyWhatWasAskedFor: the filter is for scripts, which is why it
// says nothing else — no header, no note about what it left out.
func TestStatusKeepsOnlyWhatWasAskedFor(t *testing.T) {
	cmd := &cobra.Command{}

	got, err := filterStatus(cmd, rows(), []string{"running", "foreign"})
	if err != nil {
		t.Fatalf("filterStatus: %v", err)
	}
	if names := namesOf(got); names != "iam media" {
		t.Errorf("kept %q, want iam media", names)
	}

	// Whitespace and case are the shell's business, not the user's problem.
	got, err = filterStatus(cmd, rows(), []string{" RUNNING "})
	if err != nil {
		t.Fatalf("filterStatus: %v", err)
	}
	if names := namesOf(got); names != "iam" {
		t.Errorf("kept %q, want iam", names)
	}

	// Nothing matching is an answer rather than a failure: "is anything
	// crashed?" has to be askable.
	got, err = filterStatus(cmd, rows(), []string{"crashed"})
	if err != nil {
		t.Fatalf("filterStatus: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("kept %d rows, want none", len(got))
	}
	// And no filter is no filter.
	got, err = filterStatus(cmd, rows(), nil)
	if err != nil || len(got) != 4 {
		t.Errorf("an empty filter changed the list: %v %d", err, len(got))
	}
}

// TestStatusRefusesAWordThatIsNotAState: a misspelled filter that quietly matched
// nothing would look exactly like a machine on which nothing is running.
func TestStatusRefusesAWordThatIsNotAState(t *testing.T) {
	cmd := &cobra.Command{}
	_, err := filterStatus(cmd, rows(), []string{"runnig"})
	if err == nil {
		t.Fatal("a misspelled state was accepted")
	}
	for _, want := range []string{"runnig", "running"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to mention %q", err, want)
		}
	}
}

// TestScaleFlagsAreRead: the syntax is docker compose's, because it is the one a
// person already knows, and the numbers are the run's rather than the catalog's.
func TestScaleFlagsAreRead(t *testing.T) {
	got, err := parseScale([]string{"worker=3", "api=1"})
	if err != nil {
		t.Fatalf("parseScale: %v", err)
	}
	if got["worker"] != 3 || got["api"] != 1 {
		t.Errorf("parseScale = %v", got)
	}
	// The last word wins, as it does for any flag given twice: somebody who typed
	// it twice is correcting themselves.
	got, err = parseScale([]string{"worker=3", "worker=5"})
	if err != nil || got["worker"] != 5 {
		t.Errorf("parseScale(twice) = %v, %v", got, err)
	}
	if got, err := parseScale(nil); err != nil || got != nil {
		t.Errorf("no --scale = %v, %v", got, err)
	}

	for _, bad := range []string{"worker", "=3", "worker=x", "worker=0", "worker=-1", ""} {
		if _, err := parseScale([]string{bad}); err == nil {
			t.Errorf("%q was accepted as a scale", bad)
		}
	}
}

// TestQuietPrintsTheNamesAndNothingElse: -q is what a script reads, so a row of
// columns or a header would be a parsing problem handed to the caller.
func TestQuietPrintsTheNamesAndNothingElse(t *testing.T) {
	var buf strings.Builder
	if err := printNames(&buf, rows()); err != nil {
		t.Fatalf("printNames: %v", err)
	}
	if got, want := buf.String(), "iam\nagent\nmedia\nnotify\n"; got != want {
		t.Errorf("printNames = %q, want %q", got, want)
	}
}
