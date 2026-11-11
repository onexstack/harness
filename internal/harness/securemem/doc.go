// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package securemem provides memory protection and debugger detection for
// sensitive material handled by the harness CLI.
//
// # What it protects
//
// Decrypted asset bodies and key material are written into Regions backed by
// anonymous, page-aligned mappings instead of the Go heap. A Region can be
// locked with mlock/VirtualLock, excluded from core dumps on Linux with
// MADV_DONTDUMP, wiped explicitly, and unmapped with the pages made
// inaccessible first.
//
// Process hardening (core dumps disabled, PR_SET_DUMPABLE cleared,
// PT_DENY_ATTACH on macOS, WER dialogs suppressed on Windows) and debugger
// inspection are enabled only in builds compiled with the `release` tag. A
// development build (the default) makes Init and AssertNotDebugged no-ops so
// `go test` and ordinary debugging are unaffected.
//
// # What it cannot protect
//
// A process that can read protected asset plaintext can be dumped by an
// attacker with kernel-level privileges or by someone willing to patch the
// binary. Go heap copies made by text/template, crypto/aes key schedules and
// crypto/ecdh private keys are outside this package's control. This package
// raises the cost of memory scraping; it is not a security boundary.
package securemem
