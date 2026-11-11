// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// YAML plumbing
// ---------------------------------------------------------------------------

func withTimeoutDefaults(t Timeouts) Timeouts {
	def := Timeouts{Term: 20, JobTerm: 30, Kill: 6, JobLeaseWait: 12, Health: 45, JobHealth: 70}
	if t.Term == 0 {
		t.Term = def.Term
	}
	if t.JobTerm == 0 {
		t.JobTerm = def.JobTerm
	}
	if t.Kill == 0 {
		t.Kill = def.Kill
	}
	if t.JobLeaseWait == 0 {
		t.JobLeaseWait = def.JobLeaseWait
	}
	if t.Health == 0 {
		t.Health = def.Health
	}
	if t.JobHealth == 0 {
		t.JobHealth = def.JobHealth
	}
	return t
}

// mergeMaps overlays src onto dst, returning a new map. Nested maps merge
// recursively; lists and scalars replace — an order list has no meaningful
// merge, and neither does an argument list.
func mergeMaps(dst, src map[string]any) map[string]any {
	out := make(map[string]any, len(dst)+len(src))
	for k, v := range dst {
		out[k] = v
	}
	for k, v := range src {
		if dm, ok := out[k].(map[string]any); ok {
			if sm, ok := v.(map[string]any); ok {
				out[k] = mergeMaps(dm, sm)
				continue
			}
		}
		out[k] = v
	}
	return out
}

// decodeStrict decodes the merged map, reporting unknown fields as warnings
// rather than failing: a config written by a newer harness should still load, and
// the misspelling that caused the warning is still visible on stderr.
func decodeStrict(m map[string]any, cfg *Config, stderr io.Writer) error {
	b, err := yaml.Marshal(m)
	if err != nil {
		return fmt.Errorf("re-encode merged catalog: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	err = dec.Decode(cfg)
	if err == nil {
		return nil
	}
	if !strings.Contains(err.Error(), "not found in type") {
		return fmt.Errorf("parse catalog: %w", err)
	}
	warnf(stderr, "catalog: %v (ignored)", err)

	*cfg = Config{}
	dec = yaml.NewDecoder(bytes.NewReader(b))
	return dec.Decode(cfg)
}

// extensionPrefix is what a catalog's own keys have to start with.
const extensionPrefix = "x-"

// DropUnknownKeys removes every key the inline maps captured that is not an
// extension, and describes what it removed.
//
// # Why the prefix is enforced rather than assumed
//
// Decoding a catalog strictly is what turns `restart: no` misspelled as
// `resrtart: no` into a line of stderr instead of a service that quietly keeps
// its old behaviour. Accepting every unknown key would throw that away; refusing
// every one of them would mean a catalog could not carry a note for the tool
// that reads it next. So `x-` is what is allowed, and everything else is
// reported — by the loader as a warning it goes on past, and by `compose init` as a
// failure, because a file a machine has just written that no later command can
// explain is worth stopping for.
//
// The report is the same shape either way: `"descripton" in processes.agent`.
func (c *Config) DropUnknownKeys() []string {
	var out []string
	check := func(where string, m map[string]any) {
		for k := range m {
			if strings.HasPrefix(k, extensionPrefix) {
				continue
			}
			what := fmt.Sprintf("%q", k)
			if where != "" {
				what += " in " + where
			}
			out = append(out, what)
			delete(m, k)
		}
	}
	check("", c.Extensions)
	for name, p := range c.Processes {
		if p != nil {
			check("processes."+name, p.Extensions)
		}
	}
	for name, t := range c.Templates {
		if t != nil {
			check("templates."+name, t.Extensions)
		}
	}
	sort.Strings(out)
	return out
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

// absPath makes a path absolute without resolving symlinks.
//
// Resolution is deliberately left to sameFile, at the one place that compares a
// path against a running process's executable. Doing it here would make the
// paths this catalog derives absolute-and-resolved while the ones a config file
// spells out stay as written — the same directory spelled two ways in one
// output, and a comparison between them that only sometimes works.
func absPath(p string) (string, error) {
	return filepath.Abs(p)
}

// absPathOrSelf is absPath for the places that are already holding the error's
// only sensible fallback. filepath.Abs fails when the working directory is gone
// or unreadable, and a command that cannot even name its working directory has
// a bigger problem than the shape of the path it reports.
func absPathOrSelf(p string) string {
	if abs, err := absPath(p); err == nil {
		return abs
	}
	return p
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

func warnf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "Warning: "+format+"\n", args...)
}
