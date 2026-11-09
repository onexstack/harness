// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

// lineFilterWriter writes the lines of a stream that pass a filter.
//
// # Why a line is held back
//
// A line cannot be judged before it is finished: `"level":"ERR` is the start of
// an error and the start of anything else, and a decision taken on those bytes
// is a decision taken on half a line. So what follows the last newline stays in
// the buffer until the newline arrives. What the stream ends with — a last line
// with no newline after it — is judged when the caller says the stream is over,
// which is exactly what TailFiltered does with a file that ends the same way.
//
// The buffer is bounded by the longest line the writer emits, which in a real
// log was a single 115 KB entry; it is not bounded by the stream.
type lineFilterWriter struct {
	opts LogOptions
	w    io.Writer

	mu  sync.Mutex
	buf []byte
}

// sink is the shape follow wants: no count, because the poll has nothing to do
// with one.
func (l *lineFilterWriter) sink(b []byte) error {
	_, err := l.Write(b)
	return err
}

func (l *lineFilterWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.buf = append(l.buf, b...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			return len(b), nil
		}
		line := string(l.buf[:i])
		l.buf = l.buf[i+1:]
		if err := l.emit(line); err != nil {
			return len(b), err
		}
	}
}

// Reset drops what has not been judged, because it belonged to a file that is no
// longer there.
func (l *lineFilterWriter) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = nil
}

// Flush judges the line the stream ended without a newline after.
func (l *lineFilterWriter) Flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buf) == 0 {
		return nil
	}
	line := string(l.buf)
	l.buf = nil
	return l.emit(line)
}

// emit writes one finished line if the filter keeps it.
//
// The "past the window" half of the filter's answer is ignored: a stream is read
// forwards and never stops, and `--since` is refused alongside `--follow`
// anyway, so there is no window to have gone past.
func (l *lineFilterWriter) emit(line string) error {
	if show, _ := l.opts.keep(line); !show {
		return nil
	}
	_, err := fmt.Fprintln(l.w, line)
	return err
}
