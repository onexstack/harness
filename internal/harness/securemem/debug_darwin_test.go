// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build darwin

package securemem

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestTracedFromKinfo(t *testing.T) {
	tests := []struct {
		name  string
		flag  int32
		debug int32
		want  bool
	}{
		{name: "clean", flag: 0, debug: 0, want: false},
		{name: "P_TRACED", flag: pTracedFlag, debug: 0, want: true},
		{name: "debugger set", flag: 0, debug: 1, want: true},
		{name: "unrelated flag", flag: 0x1, debug: 0, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kp := &unix.KinfoProc{}
			kp.Proc.P_flag = tt.flag
			kp.Proc.P_debugger = tt.debug
			if got := tracedFromKinfo(kp); got != tt.want {
				t.Fatalf("tracedFromKinfo = %v, want %v", got, tt.want)
			}
		})
	}
	if tracedFromKinfo(nil) {
		t.Fatal("nil kinfo must not be reported as traced")
	}
}
