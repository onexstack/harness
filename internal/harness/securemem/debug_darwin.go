// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build darwin

package securemem

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// pTracedFlag is P_TRACED from <sys/proc.h>. x/sys does not export the
// symbolic name.
const pTracedFlag = 0x00000800

// inspectDebugger asks the kernel for this process's kinfo and checks the
// traced/debugger flags.
func inspectDebugger() (string, bool, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", os.Getpid())
	if err != nil {
		return "", false, fmt.Errorf("sysctl kern.proc.pid: %w", err)
	}
	if tracedFromKinfo(kp) {
		return "P_TRACED", true, nil
	}
	return "", false, nil
}

// tracedFromKinfo is separated so the flag interpretation can be tested.
func tracedFromKinfo(kp *unix.KinfoProc) bool {
	if kp == nil {
		return false
	}
	return kp.Proc.P_flag&pTracedFlag != 0 || kp.Proc.P_debugger != 0
}
