// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux

package securemem

import "testing"

func TestParseTracerPid(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		want    int
		wantErr bool
	}{
		{name: "not traced", data: "Name:\tharness\nTracerPid:\t0\n", want: 0},
		{name: "traced", data: "Name:\tharness\nTracerPid:\t4242\n", want: 4242},
		{name: "missing", data: "Name:\tharness\n", wantErr: true},
		{name: "malformed", data: "TracerPid:\tnope\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseTracerPid([]byte(tt.data))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTracerPid: %v", err)
			}
			if got != tt.want {
				t.Fatalf("parseTracerPid = %d, want %d", got, tt.want)
			}
		})
	}
}
