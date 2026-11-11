// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package securemem

import (
	"errors"
	"testing"
)

func TestRegionLifecycle(t *testing.T) {
	r, err := Alloc(4096)
	if err != nil {
		t.Fatalf("Alloc: %v", err)
	}
	if r.Len() != 4096 {
		t.Fatalf("Len = %d, want 4096", r.Len())
	}

	b := r.Bytes()
	copy(b, "secret-material")
	r.Wipe()
	for i, v := range r.Bytes() {
		if v != 0 {
			t.Fatalf("byte %d = %d after Wipe", i, v)
		}
	}

	if err := r.Free(); err != nil {
		t.Fatalf("Free: %v", err)
	}
	if r.Bytes() != nil {
		t.Fatal("Bytes after Free should be nil")
	}
	if r.Len() != 0 {
		t.Fatal("Len after Free should be 0")
	}
	if err := r.Free(); err != nil {
		t.Fatalf("second Free: %v", err)
	}
}

func TestRegionZeroSize(t *testing.T) {
	r, err := Alloc(0)
	if err != nil {
		t.Fatalf("Alloc(0): %v", err)
	}
	if r.Bytes() != nil && len(r.Bytes()) != 0 {
		t.Fatal("zero-size region should have no bytes")
	}
	if err := r.Free(); err != nil {
		t.Fatalf("Free: %v", err)
	}
}

func TestRegionNegativeSize(t *testing.T) {
	if _, err := Alloc(-1); err == nil {
		t.Fatal("Alloc(-1) should fail")
	}
}

func TestRegionLockDegrades(t *testing.T) {
	r, err := Alloc(4096)
	if err != nil {
		t.Fatalf("Alloc: %v", err)
	}
	defer func() { _ = r.Free() }()

	// The test environment may not allow locked memory. Either outcome is
	// acceptable; a non-lock error is not.
	if err := r.Lock(); err != nil && !errors.Is(err, ErrLockFailed) {
		t.Fatalf("Lock: %v", err)
	}
	if err := r.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
}

func TestZero(t *testing.T) {
	b := []byte("sensitive")
	Zero(b)
	for i, v := range b {
		if v != 0 {
			t.Fatalf("byte %d = %d after Zero", i, v)
		}
	}
}
