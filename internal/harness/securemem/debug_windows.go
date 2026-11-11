// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build windows

package securemem

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// statusPortNotSet is STATUS_PORT_NOT_SET, returned by
	// NtQueryInformationProcess for ProcessDebugPort/ProcessDebugObjectHandle
	// when no debugger is present. It is a normal "not debugged" answer, not
	// a tamper signal.
	statusPortNotSet = windows.NTStatus(0xC0000353)
)

var (
	modkernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procIsDebuggerPresent          = modkernel32.NewProc("IsDebuggerPresent")
	procCheckRemoteDebuggerPresent = modkernel32.NewProc("CheckRemoteDebuggerPresent")
)

// inspectDebugger combines the user-mode debugger checks with the native
// process information queries. Any positive answer is reported as debugged.
func inspectDebugger() (string, bool, error) {
	if r, _, _ := procIsDebuggerPresent.Call(); r != 0 {
		return "IsDebuggerPresent", true, nil
	}

	process := windows.CurrentProcess()
	var remote int32
	r, _, callErr := procCheckRemoteDebuggerPresent.Call(
		uintptr(process),
		uintptr(unsafe.Pointer(&remote)),
	)
	if r == 0 {
		return "", false, fmt.Errorf("CheckRemoteDebuggerPresent: %v", callErr)
	}
	if remote != 0 {
		return "CheckRemoteDebuggerPresent", true, nil
	}

	port, err := queryDebugValue(windows.ProcessDebugPort)
	if err != nil && !errors.Is(err, errPortNotSet) {
		return "", false, err
	}
	if debuggedFromPort(port) {
		return "ProcessDebugPort", true, nil
	}

	handle, err := queryDebugValue(windows.ProcessDebugObjectHandle)
	if err != nil && !errors.Is(err, errPortNotSet) {
		return "", false, err
	}
	if debuggedFromHandle(handle) {
		return "ProcessDebugObjectHandle", true, nil
	}

	var flags uint32
	err = ntQuery(windows.ProcessDebugFlags, unsafe.Pointer(&flags), unsafe.Sizeof(flags))
	if err != nil && !errors.Is(err, errPortNotSet) {
		return "", false, err
	}
	if err == nil && debuggedFromFlags(flags) {
		return "ProcessDebugFlags", true, nil
	}
	return "", false, nil
}

var errPortNotSet = errors.New("status port not set")

func queryDebugValue(class int32) (uintptr, error) {
	var value uintptr
	if err := ntQuery(class, unsafe.Pointer(&value), unsafe.Sizeof(value)); err != nil {
		return 0, err
	}
	return value, nil
}

func ntQuery(class int32, buf unsafe.Pointer, size uintptr) error {
	process := windows.CurrentProcess()
	var returned uint32
	if err := windows.NtQueryInformationProcess(process, class, buf, uint32(size), &returned); err != nil {
		var status windows.NTStatus
		if errors.As(err, &status) && status == statusPortNotSet {
			return errPortNotSet
		}
		return fmt.Errorf("NtQueryInformationProcess(%d): %w", class, err)
	}
	return nil
}

// The three helpers below carry the (non-obvious) semantics of each field so
// they can be unit tested without a debugger.
func debuggedFromPort(port uintptr) bool     { return port != 0 }
func debuggedFromHandle(handle uintptr) bool { return handle != 0 }
func debuggedFromFlags(flags uint32) bool    { return flags == 0 }
