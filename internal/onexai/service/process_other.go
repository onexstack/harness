// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !unix

package service

import (
	"context"
	"errors"
	"syscall"
)

// The local OneX services are darwin/arm64 binaries and the process model leans
// on POSIX sessions. Rather than pretend otherwise on a platform that cannot
// run them, every primitive reports why instead of silently doing nothing.

func Launch(LaunchSpec) (Handle, error) { return Handle{}, ErrUnsupported }

func Verify(Handle) bool { return false }

func SignalGroup(int, syscall.Signal) error { return ErrUnsupported }

func GroupAlive(int) bool { return false }

func ProcessStartMS(int) int64 { return 0 }

func ExeOf(int) (string, error) { return "", ErrUnsupported }

func PortInUse(int) bool { return false }

func ListenersOn(int) ([]int, error) { return nil, errors.New("lsof is not available") }

func ListeningPorts(int) ([]int, error) { return nil, errors.New("lsof is not available") }

func Ancestors(int) []int { return nil }

// signalPID has no portable equivalent to syscall.Kill. Reporting ErrUnsupported
// keeps the same shape as the rest of this file: a caller that cannot signal
// learns why, and a liveness probe reads the error as "gone", which is the
// honest answer on a platform that never launched it.
func signalPID(int, syscall.Signal) error { return ErrUnsupported }

func sigTerm() syscall.Signal { return 0 }

func sigKill() syscall.Signal { return 0 }

func probeExec(context.Context, *ExecProbe, ProbeTarget) error { return ErrUnsupported }
