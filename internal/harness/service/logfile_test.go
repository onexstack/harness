// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTailFileReturnsTheLastLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	var b strings.Builder
	for i := 1; i <= 5000; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	var got bytes.Buffer
	if err := TailFile(path, 3, &got); err != nil {
		t.Fatalf("TailFile: %v", err)
	}
	want := "line 4998\nline 4999\nline 5000\n"
	if got.String() != want {
		t.Errorf("tail = %q, want %q", got.String(), want)
	}
}

func TestTailFileHandlesShortAndEmptyFiles(t *testing.T) {
	dir := t.TempDir()

	empty := filepath.Join(dir, "empty.log")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := TailFile(empty, 10, &got); err != nil {
		t.Fatalf("TailFile on an empty file: %v", err)
	}
	if got.Len() != 0 {
		t.Errorf("tail of an empty file = %q, want nothing", got.String())
	}

	short := filepath.Join(dir, "short.log")
	if err := os.WriteFile(short, []byte("only one line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	if err := TailFile(short, 10, &got); err != nil {
		t.Fatalf("TailFile with n > lines: %v", err)
	}
	if got.String() != "only one line\n" {
		t.Errorf("tail = %q, want the whole file", got.String())
	}
}

func TestTailFileWithoutATrailingNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(path, []byte("a\nb\nc"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := TailFile(path, 2, &got); err != nil {
		t.Fatal(err)
	}
	if got.String() != "b\nc\n" {
		t.Errorf("tail = %q, want %q", got.String(), "b\nc\n")
	}
}

func TestTailFileWithZeroLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := TailFile(path, 0, &got); err != nil {
		t.Fatal(err)
	}
	if got.Len() != 0 {
		t.Errorf("tail with n=0 = %q, want nothing", got.String())
	}
}

func TestFollowFileStreamsWhatIsAppended(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.log")
	if err := os.WriteFile(path, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- FollowFile(ctx, path, &out) }()

	deadline := time.Now().Add(3 * time.Second)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for !strings.Contains(out.String(), "after") {
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("follow never delivered the appended line; got %q", out.String())
		}
		if _, err := f.WriteString("after\n"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("FollowFile returned %v", err)
	}
	// Everything before the follow started is not replayed.
	if strings.Contains(out.String(), "before") {
		t.Errorf("follow replayed existing content: %q", out.String())
	}
}
