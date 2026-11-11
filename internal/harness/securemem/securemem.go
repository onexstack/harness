// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package securemem

import (
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrDebuggerDetected means a debugger is attached to this process.
	ErrDebuggerDetected = errors.New("securemem: debugger detected")
	// ErrTamperDetected means the process environment could not be trusted:
	// a probe failed or a hardening setting was reset.
	ErrTamperDetected = errors.New("securemem: tamper detected")
	// ErrHardeningFailed means a mandatory startup mitigation failed.
	ErrHardeningFailed = errors.New("securemem: process hardening failed")
	// ErrLockFailed means mlock/VirtualLock refused the region.
	ErrLockFailed = errors.New("securemem: memory lock failed")
	// ErrRegionClosed is returned when a freed Region is used.
	ErrRegionClosed = errors.New("securemem: region is closed")
	// ErrUnsupported means the current platform has no implementation.
	ErrUnsupported = errors.New("securemem: unsupported platform")
)

// inspection reports whether the process is being debugged. detail is included
// in the error message so support logs identify which probe fired.
type inspection func() (detail string, debugged bool, err error)

var (
	initOnce sync.Once
	initErr  error
)

// Init applies process hardening. It is idempotent and does nothing in a
// development build. The error is cached: hardening failures are not transient.
func Init() error {
	if !Enabled {
		return nil
	}
	initOnce.Do(func() { initErr = harden() })
	return initErr
}

// Boot applies hardening and then checks for a debugger. It is intended to run
// from main before the command tree is constructed, so --help and --version are
// covered as well. It never calls os.Exit.
func Boot() error {
	if err := Init(); err != nil {
		return err
	}
	return AssertNotDebugged()
}

// AssertNotDebugged fails closed if a debugger is attached or the process
// environment no longer matches what Init established. It is deliberately not
// cached: a TTL would create a window in which an attach goes unnoticed.
//
// In a development build it always returns nil.
func AssertNotDebugged() error {
	if !Enabled {
		return nil
	}
	return verify(inspectDebugger)
}

// verify applies the policy to one inspection. It is separated from the
// platform probe so tests can drive it without faking OS state.
func verify(in inspection) error {
	detail, debugged, err := in()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTamperDetected, err)
	}
	if debugged {
		if detail != "" {
			return fmt.Errorf("%w (%s)", ErrDebuggerDetected, detail)
		}
		return ErrDebuggerDetected
	}
	return nil
}

// SecurityMode returns "release" or "dev" for display in `harness version`.
// It exists so a release artifact that was built without -tags release is
// visible instead of silently unprotected.
func SecurityMode() string {
	if Enabled {
		return "release"
	}
	return "dev"
}
