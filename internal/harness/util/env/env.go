// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package env centralizes the harness environment-variable prefix.
package env

import (
	"os"
	"strings"
)

// Prefix is the environment-variable prefix.
const Prefix = "HARNESS_"

// Name returns the variable name for a suffix, e.g. "CONFIG" ->
// "HARNESS_CONFIG".
func Name(suffix string) string { return Prefix + strings.TrimPrefix(suffix, Prefix) }

// Get returns the value of suffix from the HARNESS_* environment.
func Get(suffix string) string { return os.Getenv(Name(suffix)) }
