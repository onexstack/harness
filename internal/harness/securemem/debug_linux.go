// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build linux

package securemem

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// inspectDebugger reads TracerPid from /proc/self/status and verifies that the
// dumpable flag Init cleared has not been restored. Any probe failure is
// reported as an error, which the policy turns into ErrTamperDetected.
func inspectDebugger() (string, bool, error) {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "", false, fmt.Errorf("read /proc/self/status: %w", err)
	}
	pid, err := parseTracerPid(data)
	if err != nil {
		return "", false, err
	}
	if pid != 0 {
		return fmt.Sprintf("TracerPid=%d", pid), true, nil
	}
	dumpable, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	if err != nil {
		return "", false, fmt.Errorf("prctl(PR_GET_DUMPABLE): %w", err)
	}
	if dumpable == 1 {
		return "", false, fmt.Errorf("PR_GET_DUMPABLE was reset to 1")
	}
	return "", false, nil
}

// parseTracerPid extracts TracerPid from the contents of /proc/self/status.
// It is a separate function so the parsing can be tested with fixtures.
func parseTracerPid(data []byte) (int, error) {
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "TracerPid:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "TracerPid:"))
		pid, err := strconv.Atoi(value)
		if err != nil {
			return 0, fmt.Errorf("parse TracerPid %q: %w", value, err)
		}
		return pid, nil
	}
	return 0, fmt.Errorf("TracerPid not found in /proc/self/status")
}
