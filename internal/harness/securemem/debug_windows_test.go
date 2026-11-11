// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build windows

package securemem

import "testing"

func TestDebuggedHelpers(t *testing.T) {
	if debuggedFromPort(0) {
		t.Fatal("port 0 must mean not debugged")
	}
	if !debuggedFromPort(1) {
		t.Fatal("non-zero port must mean debugged")
	}
	if debuggedFromHandle(0) {
		t.Fatal("handle 0 must mean not debugged")
	}
	if !debuggedFromHandle(1) {
		t.Fatal("non-zero handle must mean debugged")
	}
	// ProcessDebugFlags is inverted: zero means a debugger is present.
	if !debuggedFromFlags(0) {
		t.Fatal("flags 0 must mean debugged")
	}
	if debuggedFromFlags(1) {
		t.Fatal("flags 1 must mean not debugged")
	}
}
