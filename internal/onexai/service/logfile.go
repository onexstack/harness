// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"context"
	"io"
	"os"
	"time"
)

// tailChunk is how much of the end of a file is read at a time when looking for
// the last n lines.
const tailChunk = 64 * 1024

// followTick is how often a followed file is checked for new bytes.
const followTick = 200 * time.Millisecond

// TailFile writes the last n lines of a file, whatever they say.
//
// It is TailFiltered with no filter, and keeps the guard its callers have always
// relied on: n <= 0 is nothing, not everything. A caller that wants "the window
// is the only bound" says so with a negative Max, which is a different question
// from this one and is spelled differently for that reason.
func TailFile(path string, n int, w io.Writer) error {
	if n <= 0 {
		return nil
	}
	return TailFiltered(path, LogOptions{Max: n}, w)
}

// splitLines splits on newlines, dropping the trailing empty element a final
// newline produces so the last line is not reported as blank.
func splitLines(b []byte) []string {
	b = bytes.TrimSuffix(b, []byte{'\n'})
	if len(b) == 0 {
		return nil
	}
	parts := bytes.Split(b, []byte{'\n'})
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = string(p)
	}
	return out
}

// FollowFile streams a file's new output to w until ctx is done.
func FollowFile(ctx context.Context, path string, w io.Writer) error {
	return follow(ctx, path, io.SeekEnd, func(b []byte) error {
		_, err := w.Write(b)
		return err
	}, nil)
}

// FollowFileFrom is FollowFile from a byte offset.
//
// # Why a caller would want the beginning
//
// A supervisor attaches to a file its own process has just started, and the
// lines that matter most are the ones a service writes on its way up — the
// address it bound, the migration it ran. Seeking to the end, which is right for
// `logs -f`, would drop whatever the process managed to say before the follower
// got there: a race the supervisor loses exactly when the service is fast, and
// which looks like a service that said nothing. Reading from zero is bounded
// because the file is this run's own — see the truncation the first launch does.
func FollowFileFrom(ctx context.Context, path string, offset int64, w io.Writer) error {
	return follow(ctx, path, offset, func(b []byte) error {
		_, err := w.Write(b)
		return err
	}, nil)
}

// FollowFiltered streams the new lines of a file that pass a filter.
func FollowFiltered(ctx context.Context, path string, opts LogOptions, w io.Writer) error {
	lw := &lineFilterWriter{opts: opts, w: w}

	// Flush first, and the write error second: a stream that ended with a line
	// the caller never got to see is worth reporting even if something also went
	// wrong on the way.
	err := follow(ctx, path, io.SeekEnd, lw.sink, lw.Reset)
	if ferr := lw.Flush(); err == nil {
		err = ferr
	}
	return err
}

// follow is the poll every one of the above goes through.
//
// It is a poll, not an inotify/fsnotify subscription. Two reasons: the log is
// truncated (not rotated) on restart, and a subscription that survives a
// truncation has to be re-established exactly when the interesting bytes start
// arriving; and a poll that notices the file shrank can simply seek to zero,
// which is the whole of the truncation handling. reset, when given, tells a
// filter over the stream that what it is holding belongs to the file that was
// replaced.
//
// offset is where to start: io.SeekEnd for a reader that wants only what happens
// next, io.SeekStart for one that is collecting this file's whole account.
func follow(ctx context.Context, path string, offset int64, sink func([]byte) error, reset func()) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			if werr := sink(buf[:n]); werr != nil {
				return werr
			}
		}
		if err == nil {
			continue
		}
		if err != io.EOF {
			return err
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(followTick):
		}

		// Truncated underneath us (a restart)? Start over from the top.
		st, serr := os.Stat(path)
		if serr == nil {
			pos, _ := f.Seek(0, io.SeekCurrent)
			if st.Size() < pos {
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					return err
				}
				if reset != nil {
					reset()
				}
			}
		}
	}
}
