// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"
	"strconv"
	"time"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// windowForm is the shape --since takes, quoted back at whoever got it wrong.
const windowForm = "a window like 30m, 2h, 1d, 1w, or a sum like 1h30m or 2d12h"

// parseWindow turns the window --since takes into a duration.
//
// time.ParseDuration is the right tool for every unit except the two it does not
// have. A day is 24 hours here and not a calendar day: what is being bounded is
// a log file whose lines carry wall-clock stamps and have no notion of a working
// day, so `1d` has to mean the 24 hours the timestamps in it are measured in.
//
// Stricter than time.ParseDuration in one place: every number must carry a unit,
// so `1h30` is refused rather than silently read as 1h30s. A window is typed by
// hand at a prompt, and a unit nobody wrote is a typo, not a shorthand.
func parseWindow(s string) (time.Duration, error) {
	if s == "" {
		return 0, fmt.Errorf("--since needs %s", windowForm)
	}

	var total time.Duration
	for rest := s; rest != ""; {
		digits := 0
		for digits < len(rest) && (isDigit(rest[digits]) || rest[digits] == '.') {
			// No sign is accepted, so a negative window is refused here rather
			// than negated into one that reaches backwards.
			digits++
		}
		letters := digits
		for letters < len(rest) && !isDigit(rest[letters]) && rest[letters] != '.' {
			letters++
		}
		if digits == 0 || letters == digits {
			return 0, fmt.Errorf("%q is not %s", s, windowForm)
		}

		number, unit, next := rest[:digits], rest[digits:letters], rest[letters:]
		switch unit {
		case "d", "w":
			n, err := strconv.ParseFloat(number, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not %s", s, windowForm)
			}
			hours := n * 24
			if unit == "w" {
				hours *= 7
			}
			// A century, so the nanosecond arithmetic below stays inside int64
			// for anything a person could type.
			if hours > 100*365*24 {
				return 0, fmt.Errorf("%q is longer than a window can be", s)
			}
			total += time.Duration(hours * float64(time.Hour))
		default:
			d, err := time.ParseDuration(number + unit)
			if err != nil {
				return 0, fmt.Errorf("%q is not %s", s, windowForm)
			}
			total += d
		}
		rest = next
	}

	if total <= 0 {
		return 0, fmt.Errorf("a window of %s would show nothing", s)
	}
	return total, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// logOptions turns the logs flags into what the service layer reads by.
//
// It is a function of its own so that the two rules a person cannot read off the
// flag names are pinned by a test rather than by a comment: a window is its own
// bound, and a window cannot be followed.
//
// tailGiven is whether --tail was spelled out rather than defaulted, which is
// what tells "show me the window" from "show me the last fifty lines of it".
func logOptions(o *Options, tailGiven bool, now time.Time) (svc.LogOptions, error) {
	out := svc.LogOptions{Errors: o.Errors}

	if o.Since == "" {
		out.Max = o.Tail
		return out, nil
	}

	// A window bounds the past and following appends the future to it, so the
	// two are not a filter and a stream but two different questions. It is
	// refused rather than ignored: a run that quietly followed unfiltered would
	// look like it was working.
	if o.Follow {
		return out, fmt.Errorf("--since bounds the past and --follow appends the future to it; "+
			"read the window without --follow (%s), or follow the stream without --since", windowForm)
	}

	window, err := parseWindow(o.Since)
	if err != nil {
		return out, err
	}
	out.Since = now.Add(-window)

	// The window is the bound: "what happened in the last hour" is not answered
	// by the last fifty lines of that hour. An explicit --tail still narrows it.
	out.Max = -1
	if tailGiven {
		out.Max = o.Tail
	}
	return out, nil
}
