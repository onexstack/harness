// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package render

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// ansiRe matches the escape sequences fatih/color writes, so a test can read
// what a reader sees rather than what the terminal is told.
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

func TestTableIsFlushLeftAndItsColumnsLineUp(t *testing.T) {
	// Two properties a table has to keep, and one circumstance that used to
	// break the second: when the headings are coloured. tablewriter's
	// SetHeaderColor pads a heading with a space the data rows do not carry, so
	// every column of a coloured table walked one character right of the column
	// its own cells were printed in. Both cases are asserted for every change
	// to the layout, because only one of them is looked at by eye.
	headers := []string{"SERVICE", "PORT", "STATE"}
	rows := [][]string{
		{"iam", "8180", "running"},
		{"a-much-longer-service", "6669", "foreign"},
	}

	for _, colour := range []bool{false, true} {
		var buf bytes.Buffer
		if err := RenderColor(&buf, "table", rows, headers, rows, colour); err != nil {
			t.Fatalf("RenderColor(colour=%v): %v", colour, err)
		}
		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		if len(lines) != len(rows)+1 {
			t.Fatalf("colour=%v produced %d lines, want %d:\n%s", colour, len(lines), len(rows)+1, buf.String())
		}
		for i, line := range lines {
			if strings.HasPrefix(line, " ") {
				t.Errorf("colour=%v line %d is indented: %q", colour, i, line)
			}
		}
		head, body := stripANSI(lines[0]), stripANSI(lines[1])
		headCol, rowCol := strings.Index(head, "PORT"), strings.Index(body, "8180")
		if headCol < 0 || rowCol < 0 {
			t.Fatalf("colour=%v: PORT=%d, 8180=%d in\n%s", colour, headCol, rowCol, buf.String())
		}
		if headCol != rowCol {
			t.Errorf("colour=%v: PORT starts at %d, its column's data at %d:\n%s", colour, headCol, rowCol, buf.String())
		}
	}
}

func TestParseFormatKnowsWide(t *testing.T) {
	// wide is a pseudo-format — it renders through the table path — but it must
	// survive parsing, or a caller asking for it would silently get the narrow
	// table back and wonder why nothing changed.
	if got := ParseFormat("wide"); got != FormatWide {
		t.Errorf("ParseFormat(\"wide\") = %q, want %q", got, FormatWide)
	}
	if got := ParseFormat(" WIDE "); got != FormatWide {
		t.Errorf("ParseFormat(\" WIDE \") = %q, want %q", got, FormatWide)
	}
}

func TestIsTableCoversBothTableFormats(t *testing.T) {
	for _, tc := range []struct {
		format string
		want   bool
	}{
		{"table", true},
		{"wide", true},
		{"", true}, // an unset -o defaults to the table
		{"json", false},
		{"yaml", false},
		{"yml", false},
	} {
		if got := IsTable(tc.format); got != tc.want {
			t.Errorf("IsTable(%q) = %v, want %v", tc.format, got, tc.want)
		}
	}
}

func TestFormatsDoNotPromiseWideToCommandsThatLackIt(t *testing.T) {
	// The shared list is what a command that has no extra column registers for
	// completion; advertising wide there would be a format that quietly equals
	// table.
	for _, f := range Formats {
		if f == string(FormatWide) {
			t.Fatalf("Formats contains %q; only FormatsWide may", string(FormatWide))
		}
	}
	want := []string{"table", "wide", "json", "yaml"}
	if len(FormatsWide) != len(want) {
		t.Fatalf("FormatsWide = %v, want %v", FormatsWide, want)
	}
	for i, f := range want {
		if FormatsWide[i] != f {
			t.Errorf("FormatsWide[%d] = %q, want %q", i, FormatsWide[i], f)
		}
	}
}

func TestWideRendersAsATable(t *testing.T) {
	var buf bytes.Buffer
	headers := []string{"A", "B"}
	rows := [][]string{{"1", "2"}}
	if err := Render(&buf, "wide", rows, headers, rows); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "A") || !strings.Contains(out, "1") {
		t.Errorf("wide did not render a table:\n%s", out)
	}
}

func TestUnknownFormatFallsBackToTable(t *testing.T) {
	var buf bytes.Buffer
	headers := []string{"A"}
	if err := Render(&buf, "wid", nil, headers, [][]string{{"1"}}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	// A typo must not crash and must not emit a machine payload by accident.
	if !strings.Contains(buf.String(), "1") {
		t.Errorf("a typo'd format did not fall back to the table:\n%s", buf.String())
	}
}
