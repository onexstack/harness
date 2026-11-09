// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package env centralizes the harness environment-variable prefix.
//
// The tool was renamed from onexai to harness. New deployments use HARNESS_*;
// the old ONEXAI_* names keep working for one release so existing scripts and
// IDE configurations do not break silently.
package env

import (
	"os"
	"strings"
)

const (
	// Prefix is the current environment-variable prefix.
	Prefix = "HARNESS_"
	// LegacyPrefix is the prefix used before the rename.
	LegacyPrefix = "ONEXAI_"
)

// Name returns the current variable name for a suffix, e.g. "CONFIG" ->
// "HARNESS_CONFIG".
func Name(suffix string) string { return Prefix + strings.TrimPrefix(suffix, Prefix) }

// Get returns the value of suffix, preferring HARNESS_* over the legacy
// ONEXAI_* name.
func Get(suffix string) string {
	if v := os.Getenv(Name(suffix)); v != "" {
		return v
	}
	return os.Getenv(LegacyPrefix + strings.TrimPrefix(suffix, Prefix))
}

// Lookup is Get with an explicit presence flag.
func Lookup(suffix string) (string, bool) {
	if v, ok := os.LookupEnv(Name(suffix)); ok {
		return v, true
	}
	return os.LookupEnv(LegacyPrefix + strings.TrimPrefix(suffix, Prefix))
}

// MigrateLegacy copies every ONEXAI_* variable to its HARNESS_* equivalent when
// the new name is unset. It exists because viper and third-party helpers read
// the environment directly and cannot consult Get.
func MigrateLegacy() {
	for _, kv := range os.Environ() {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || value == "" || !strings.HasPrefix(name, LegacyPrefix) {
			continue
		}
		current := Prefix + strings.TrimPrefix(name, LegacyPrefix)
		if os.Getenv(current) == "" {
			_ = os.Setenv(current, value)
		}
	}
}
