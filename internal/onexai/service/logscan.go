// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// LogOptions is what one read of a service's log was asked for.
type LogOptions struct {
	// Max caps the output. Above zero, that many lines. Zero prints nothing,
	// which is what --tail 0 has always meant. Below zero is no cap at all,
	// which is what --since without an explicit --tail asks for: "what happened
	// in the last hour" is not answered by the last fifty lines of that hour.
	//
	// The two zeros mean different things on purpose, which is why this is not
	// spelled Tail: TailFile(path, 0, w) showing nothing is a behaviour with
	// callers, and it keeps it.
	Max int
	// Errors keeps only lines that are errors, and the block a dying process
	// leaves behind.
	Errors bool
	// Since drops lines written before it. Zero means no lower bound.
	Since time.Time
}

// pastGrace is how many lines in a row must be older than the window before a
// backwards scan stops.
//
// One would do for a single writer. These files are written by several
// goroutines, and their timestamps invert — measured: a handful of inversions
// per file, every one of them inside the same millisecond — so a line of slack
// costs nothing and two is enough to keep a window from being cut short by a
// clock that ticked backwards between two writers.
const pastGrace = 2

// errorLevels are the levels --error keeps.
var errorLevels = map[string]bool{"ERROR": true, "FATAL": true, "PANIC": true}

// isErrorLine reports whether a line is one --error was asked for.
//
// Two things count. A line whose level says so, which is the whole of it for a
// structured log. And the block Go's runtime prints when a process dies:
// `panic:`, the goroutine header, the frames it indents with a tab. Those carry
// no level at all, because no logger wrote them, and a filter that read only
// levels would print the error line before a crash and throw away the reason
// for it — the answer losing the one thing it was asked for.
//
// The runtime's shapes are matched on the line itself, with nothing carried
// between lines. A rule that depended on the line above would have to hold an
// unbounded stack while scanning backwards, and, worse, a cap on the number of
// lines would then cut the `panic:` line off and keep the frames that explain
// nothing without it.
func isErrorLine(line string) bool {
	if level, ok := lineLevel(line); ok {
		return errorLevels[level]
	}
	for _, prefix := range []string{"panic: ", "fatal error: ", "runtime error: ", "\t"} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return strings.HasPrefix(line, "goroutine ") && strings.Contains(line, " [")
}

// keep reports whether a line passes the filter, and whether it is older than
// the window — which is how a scan reading backwards knows it has reached the
// far side of it, every earlier line being older still.
func (o LogOptions) keep(line string) (show, past bool) {
	if !o.Since.IsZero() {
		stamp, ok := lineTime(line, o.Since)
		if !ok {
			// A line with no readable timestamp cannot be placed in the window,
			// so it is not shown — and it is not evidence that the window has
			// been left either: a log a second process appends to has a banner
			// in the middle of it, and treating that as the far edge would cut
			// the answer in half.
			return false, false
		}
		if stamp.Before(o.Since) {
			// Older than the window, so not shown. The flag is what lets a scan
			// reading backwards stop: everything before this line is older
			// still.
			return false, true
		}
	}
	if o.Errors && !isErrorLine(line) {
		return false, false
	}
	return true, false
}

// TailFiltered writes the last lines of path that pass the filter, oldest first.
func TailFiltered(path string, opts LogOptions, w io.Writer) error {
	if opts.Max == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() == 0 {
		return nil
	}

	r := &revLines{f: f, off: st.Size()}
	kept := make([]string, 0, 64) // newest first, because that is how they are found
	pastRun := 0

	for {
		line, ok, err := r.next()
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		show, old := opts.keep(line)
		if old {
			if pastRun++; pastRun >= pastGrace {
				break
			}
		} else {
			pastRun = 0
		}
		if !show {
			continue
		}
		kept = append(kept, line)
		if opts.Max > 0 && len(kept) == opts.Max {
			break
		}
	}

	for i := len(kept) - 1; i >= 0; i-- {
		if _, err := fmt.Fprintln(w, kept[i]); err != nil {
			return err
		}
	}
	return nil
}

// revLines hands out a file's lines from the last one backwards, a chunk at a
// time.
//
// # The invariant that makes it correct
//
// buf always holds the part of the file that has not been handed out, and its
// right end is always a line boundary: the end of the file is one by definition,
// and every line handed out ended at one. So the only partial line the buffer
// can hold is at its left, waiting for the chunk before it — which is the line
// the chunking has to carry rather than discard.
//
// It is why the trailing newline is stripped once per line and not once per
// buffer: a buffer's own trailing newline belongs to the line being handed out.
// The older tail-reading code could get away with reading a whole window and
// slicing off the end, because "the last n lines" is satisfied by
// over-reading; a filter is not, and the partial line it would discard can be
// the only error in the file.
type revLines struct {
	f   *os.File
	off int64 // next byte to read, going backwards; 0 is the start of the file
	buf []byte

	done bool // the file's first line has been handed out
	cut  bool // the file shrank under us
}

// next returns the next line back, and reports when there is none.
func (r *revLines) next() (string, bool, error) {
	for {
		if n := len(r.buf); n > 0 && r.buf[n-1] == '\n' {
			r.buf = r.buf[:n-1]
		}
		if i := bytes.LastIndexByte(r.buf, '\n'); i >= 0 {
			line := string(r.buf[i+1:])
			r.buf = r.buf[:i]
			return line, true, nil
		}

		// No newline left. Either the file starts here, or what is in hand is
		// the tail of a line whose beginning is in the chunk before this one.
		if r.off == 0 {
			if r.done || r.cut || len(r.buf) == 0 {
				return "", false, nil
			}
			r.done = true
			line := string(r.buf)
			r.buf = nil
			return line, true, nil
		}
		if err := r.fill(); err != nil {
			return "", false, err
		}
	}
}

func (r *revLines) fill() error {
	n := int64(tailChunk)
	if r.off < n {
		n = r.off
	}
	r.off -= n

	chunk := make([]byte, n)
	got, err := r.f.ReadAt(chunk, r.off)
	if err != nil && err != io.EOF {
		return err
	}
	if int64(got) < n {
		// The file is shorter than it was when it was opened: a restart
		// truncated it, and what is in hand came from a file that is gone. Stop
		// rather than splice two runs' lines into one answer.
		r.off, r.cut = 0, true
		return nil
	}
	r.buf = append(chunk, r.buf...) // older bytes go on the left
	return nil
}
