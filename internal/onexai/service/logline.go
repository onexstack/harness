// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"strings"
	"time"
)

// fieldScan is how far into a line a field is looked for.
//
// The structured writers put their fields first, so a window is enough: the
// furthest one measured in a real log is 141 bytes in, on a line where a JSON
// entry had been appended to a line written without a newline. The bound also
// keeps the search off the body of the longest line these logs contain, which
// was 115 KB — the one thing in them that is expensive to walk.
const fieldScan = 512

// logField returns the value of a named field, and whether the line carries one.
//
// # Which logs this reads
//
// The structured ones: log/slog's text and JSON handlers, and the logrus output
// shaped exactly like them. Text spells a field `key=value`, quoting a value
// that holds a space, as a timestamp does; JSON spells it `"key":"value"`.
// Nothing else is read, on purpose. A line that keeps neither — the banner the
// Go runtime and third-party packages print before any logger exists — declares
// nothing, and that is an answer rather than a failure.
//
// # Why a scanner and not a decoder
//
// The line was written by a program this one does not control, into a file this
// one is reading while it is still being written to, so it may be half a line.
// A decoder would make that a parse error, and there is nothing useful to do
// with one: the honest reading of `"level":"ERR` is that it declares no level
// yet, which is exactly what a scanner that finds no terminator concludes.
func logField(line, key string) (string, bool) {
	if len(line) > fieldScan {
		line = line[:fieldScan]
	}
	if v, ok := jsonField(line, key); ok {
		return v, true
	}
	return textField(line, key)
}

// jsonField reads `"key":"value"`.
func jsonField(line, key string) (string, bool) {
	needle := `"` + key + `"`
	for from := 0; from+len(needle) <= len(line); {
		i := strings.Index(line[from:], needle)
		if i < 0 {
			return "", false
		}
		i += from
		if fieldBoundary(line, i) {
			rest := strings.TrimPrefix(strings.TrimLeft(line[i+len(needle):], " "), ":")
			rest = strings.TrimLeft(rest, " ")
			if !strings.HasPrefix(rest, `"`) {
				return "", false
			}
			if j := strings.IndexByte(rest[1:], '"'); j >= 0 {
				return rest[1 : 1+j], true
			}
			return rest[1:], true // the value had not been finished when it was read
		}
		from = i + 1
	}
	return "", false
}

// textField reads `key=value`, quoted or bare.
func textField(line, key string) (string, bool) {
	for from := 0; from+len(key) <= len(line); {
		i := strings.Index(line[from:], key)
		if i < 0 {
			return "", false
		}
		i += from
		from = i + 1
		if !fieldBoundary(line, i) || !strings.HasPrefix(line[i+len(key):], "=") {
			continue
		}
		rest := line[i+len(key)+1:]
		if strings.HasPrefix(rest, `"`) {
			if j := strings.IndexByte(rest[1:], '"'); j >= 0 {
				return rest[1 : 1+j], true
			}
			return rest[1:], true
		}
		if j := strings.IndexByte(rest, ' '); j >= 0 {
			return rest[:j], true
		}
		return rest, true
	}
	return "", false
}

// fieldBoundary reports whether a field name could begin here: at the start of
// the line, or after the separator a writer puts between fields.
//
// A quote is deliberately not one of them. `message="level=ERROR"` is a message
// about a level, and reading it as a level would make --error show every line
// that talks about errors — which is the failure mode a filter most needs not to
// have. The first match wins, which is what both writers make true: each puts
// its own fields before the message, so the real one is reached first.
func fieldBoundary(line string, i int) bool {
	if i == 0 {
		return true
	}
	switch line[i-1] {
	case ' ', '{', ',':
		return true
	}
	return false
}

// lineLevel reports the level a line declares, upper-cased, and whether it
// declares one at all.
//
// Three spellings, because three loggers write into these files:
//
//   - a structured field, `level=error` or `"level":"error"` — log/slog's text
//     and JSON handlers, and the logrus output shaped exactly like them. This is
//     the whole of it for most of the lines.
//   - klog's severity letter, glued to the date it leads with:
//     `E1015 09:22:05.123456 1234 main.go:42] …` is an error, `F` a fatal.
//   - a bare word after the timestamp the standard library prints, which is the
//     shape onex's own services take as they start up:
//     `2026/10/15 00:09:36 WARN registry: …`.
//
// A line that keeps none of the three declares nothing, and that is the honest
// answer rather than a failure — the startup banner is such a line.
func lineLevel(line string) (string, bool) {
	if v, ok := logField(line, "level"); ok && v != "" {
		return strings.ToUpper(v), true
	}
	if level, ok := klogLevel(line); ok {
		return level, true
	}
	return bareLevel(line)
}

// klogLevel reads the severity letter klog leads a line with, and reports
// whether the line leads with one.
//
// The letter counts only when the date follows it, which is what tells
// `E1015 09:22:05.123456 1234 main.go:42]` apart from a line that merely starts
// with an E. All four severities are read, not only the two that are errors:
// this answers what a line declares, and a caller that wants errors is the one
// that decides I and W are not.
func klogLevel(line string) (string, bool) {
	if len(line) < 2 {
		return "", false
	}
	level := ""
	switch line[0] {
	case 'I':
		level = "INFO"
	case 'W':
		level = "WARN"
	case 'E':
		level = "ERROR"
	case 'F':
		level = "FATAL"
	default:
		return "", false
	}
	// The date has to follow, at either of the lengths klog prints it in: MMDD,
	// or YYYYMMDD once the year has changed under it.
	digits := 0
	for digits < 8 && 1+digits < len(line) && isASCIIDigit(line[1+digits]) {
		digits++
	}
	if (digits != 4 && digits != 8) || 1+digits >= len(line) || line[1+digits] != ' ' {
		return "", false
	}
	return level, true
}

func isASCIIDigit(c byte) bool { return c >= '0' && c <= '9' }

// bareLevel reads the severity word a line puts after its timestamp, which is
// what the standard library's logger is used for here.
func bareLevel(line string) (string, bool) {
	n := stdlibStampLen(line)
	if n == 0 {
		return "", false
	}
	rest := strings.TrimLeft(line[n:], " ")
	for _, level := range []string{"PANIC", "FATAL", "ERROR", "WARN", "INFO", "DEBUG"} {
		after, ok := strings.CutPrefix(rest, level)
		// The word has to be the whole token: `INFOx` is a word that begins with
		// INFO, and reading it as a level would be reading a coincidence.
		if ok && (after == "" || after[0] == ' ') {
			return level, true
		}
	}
	return "", false
}

// stdlibStampLen is the length of the timestamp the standard library's logger
// prints at the front of a line, `2026/10/15 00:09:36`, or 0 when the line does
// not lead with one. Fractional seconds, when printed, follow the part measured
// here and do not change its length.
func stdlibStampLen(line string) int {
	const stamp = "2006/01/02 15:04:05"
	if len(line) < len(stamp) {
		return 0
	}
	if _, err := time.ParseInLocation(stamp, line[:len(stamp)], time.Local); err != nil {
		return 0
	}
	return len(stamp)
}

// logTimeLayouts are the shapes the timestamp takes in the logs these services
// write. RFC3339 covers the JSON handler's, with its offset; the space-separated
// one covers the text handler's and the JSON one this repo's logger writes,
// which drops the zone.
var logTimeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999",
	"2006/01/02 15:04:05.999999999", // the standard library's, which klog and onex's own startup lines print
}

// lineTime reads a line's timestamp, and reports whether it carries one.
//
// # Why ParseInLocation and not Parse
//
// The forms without a zone say nothing about one, and time.Parse answers that by
// returning UTC. These writers print the local clock, so on a +08:00 machine
// parsing one as UTC moves it eight hours into the future — and a line in the
// future is inside every window, so `--since 1h` would print the whole file.
// ParseInLocation still honours an offset the value does carry, so the JSON form
// is unaffected.
func lineTime(line string, ref time.Time) (time.Time, bool) {
	if v, ok := logField(line, "time"); ok && v != "" {
		for _, layout := range logTimeLayouts {
			if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
				return t, true
			}
		}
		return time.Time{}, false
	}

	// Lines that lead with their timestamp rather than carrying one as a field.
	// Without this, a service logging through klog or the standard library would
	// have every line dropped from every window, and `--since` on it would print
	// nothing at all — which reads as "there was nothing" rather than as "this
	// file keeps time somewhere this reader does not look".
	if t, ok := klogStamp(line, ref); ok {
		return t, true
	}
	if n := stdlibStampLen(line); n > 0 {
		if t, err := time.ParseInLocation("2006/01/02 15:04:05", line[:n], time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// klogStamp reads the timestamp a klog line carries behind its severity letter,
// and reports whether it found one.
//
// The widths are exact because klog's are: `MMDD hh:mm:ss.uuuuuu`, and the same
// behind a year it prints on the first line that needs one. A layout with a
// variable-length fraction would read past the stamp into the thread id that
// follows it, and time.Parse refuses a value with text left over — so the shape
// is measured rather than hoped for.
//
// # The year it leaves out
//
// klog prints the year only on the line that first needs it: every line in the
// same year as the one before it is stamped MMDD alone. So the missing year is
// not missing information — klog has already stated it — and ref, the near end
// of the window being read, is what that year is. A line landing more than a day
// after ref belongs to the year that just ended, which is what a window
// spanning New Year runs into.
func klogStamp(line string, ref time.Time) (time.Time, bool) {
	if len(line) < 2 {
		return time.Time{}, false
	}
	switch line[0] {
	case 'I', 'W', 'E', 'F':
	default:
		return time.Time{}, false
	}
	rest := line[1:]

	for _, form := range []struct {
		layout string
		width  int
		year   bool
	}{
		{"20060102 15:04:05.000000", 24, true},
		{"20060102 15:04:05", 19, true},
		{"0102 15:04:05.000000", 20, false},
		{"0102 15:04:05", 15, false},
	} {
		if len(rest) < form.width {
			continue
		}
		// The stamp ends at a space: without this, a longer number would be
		// read as a shorter one and its remainder as the time.
		if len(rest) > form.width && rest[form.width] != ' ' {
			continue
		}
		t, err := time.ParseInLocation(form.layout, rest[:form.width], time.Local)
		if err != nil {
			continue
		}
		if form.year {
			return t, true
		}
		t = t.AddDate(ref.Year()-t.Year(), 0, 0)
		if t.After(ref.Add(24 * time.Hour)) {
			t = t.AddDate(-1, 0, 0)
		}
		return t, true
	}
	return time.Time{}, false
}
