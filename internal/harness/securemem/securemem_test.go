// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package securemem

import (
	"errors"
	"testing"
)

func TestVerify(t *testing.T) {
	tests := []struct {
		name string
		in   inspection
		want error
	}{
		{
			name: "clean",
			in:   func() (string, bool, error) { return "", false, nil },
			want: nil,
		},
		{
			name: "debugger",
			in:   func() (string, bool, error) { return "TracerPid=42", true, nil },
			want: ErrDebuggerDetected,
		},
		{
			name: "probe failure is tamper",
			in:   func() (string, bool, error) { return "", false, errors.New("permission denied") },
			want: ErrTamperDetected,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := verify(tt.in)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("verify: %v", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("verify = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSecurityModeMatchesEnabled(t *testing.T) {
	want := "dev"
	if Enabled {
		want = "release"
	}
	if got := SecurityMode(); got != want {
		t.Fatalf("SecurityMode = %q, want %q", got, want)
	}
}
