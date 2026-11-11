// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

// This file holds the schema-1 reader. It is what lets a checkout keep its
// existing `.harness.yaml` working while the schema moves to a `processes:` map:
// the old shape is rewritten into the new one as the file is read, so the rest
// of the package only ever sees one representation.
//
// The rewrite is a pure function over the decoded map rather than a second set
// of types, because a second set is what "two representations" means, and every
// consumer would then need to know which one it was holding.
//
// It is read-only on purpose. A command that rewrites a checked-in file behind
// the user's back turns a `list` into a merge conflict; the explicit way in is
// `harness compose init --migrate`.

// isV1 reports whether a decoded catalog is in the old shape.
//
// The test is positive rather than a version comparison: a file with no
// `version:` at all is v1 (that is what every file written before this existed
// looks like), and a file that says `version: 1` is v1 even if someone added a
// stray `processes:` key. A file that has `processes:` and no `services:` is
// v2 regardless of what its version says, because that is what it means.
func isV1(m map[string]any) bool {
	if _, ok := m["services"]; ok {
		if _, isV2 := m["processes"]; !isV2 {
			return true
		}
	}
	if _, ok := m["overrides"]; ok {
		if _, isV2 := m["processes"]; !isV2 {
			return true
		}
	}
	return false
}

// adaptV1 rewrites a schema-1 catalog into the schema-2 shape, returning the
// new map and the process order the old `services:` list declared.
//
// The mapping is:
//
//	services: [a, b]        -> processes: {a: ..., b: ...}, in that order
//	overrides.<name>.<k>    -> processes.<name>.<k>, subtree and comments intact
//	health: {mode, path, require_log}
//	                        -> readiness_probe / ready_log_line
//	stop: {term_timeout, lease_wait}
//	                        -> shutdown.timeout_seconds, lease.wait_seconds
//	start: {args, env}      -> args, env
//
// `overrides` disappearing is the point of the rewrite rather than a casualty
// of it: it described "this checkout's deviation from the conventions", and the
// new `processes` map says the same thing by itself, per key, because a later
// layer now merges into a process instead of replacing an entry.
func adaptV1(m map[string]any) map[string]any {
	out := make(map[string]any, len(m)+1)
	for k, v := range m {
		if k == "services" || k == "overrides" {
			continue
		}
		out[k] = v
	}
	out["version"] = Version

	overrides, _ := m["overrides"].(map[string]any)
	names, _ := m["services"].([]any)

	processes := map[string]any{}
	for _, raw := range names {
		name, ok := raw.(string)
		if !ok {
			continue
		}
		processes[name] = adaptV1Process(asMap(overrides[name]))
	}
	// An override for a service this layer does not list is still a description
	// of it, and dropping it would silently discard the most common
	// machine-local override there is: a home config that selects nothing and
	// adjusts one service's lease. Such a layer must not become the *selection*
	// either, which is why the order below comes from `services:` alone — a
	// layer with no list contributes no order, and the layer under it decides.
	for name, ov := range overrides {
		if _, listed := processes[name]; listed {
			continue
		}
		processes[name] = adaptV1Process(asMap(ov))
	}
	out["processes"] = processes
	return out
}

// v1Order returns the start order a schema-1 catalog declared. It is the order
// of `services:`, which is what the old schema used in place of a map's
// declaration order.
func v1Order(m map[string]any) []string {
	raw, _ := m["services"].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if name, ok := v.(string); ok {
			out = append(out, name)
		}
	}
	return out
}

// adaptV1Process rewrites one `overrides.<name>` subtree.
func adaptV1Process(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]any, len(src)+2)
	for k, v := range src {
		switch k {
		case "health":
			adaptV1Health(asMap(v), out)
		case "stop":
			adaptV1Stop(asMap(v), out)
		case "start":
			adaptV1Start(asMap(v), out)
		default:
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// adaptV1Health maps the old two-mode health spec onto probes.
//
// The http mode's path is only carried over when it is not the convention's
// own: leaving it out lets the convention supply it, which keeps the rewritten
// file saying only what the original said.
func adaptV1Health(src, out map[string]any) {
	mode, _ := src["mode"].(string)
	path, _ := src["path"].(string)
	requireLog, _ := src["require_log"].(string)

	switch mode {
	case HealthPort:
		out["readiness_probe"] = map[string]any{"tcp": map[string]any{}}
	case HealthHTTP, "":
		if path != "" && path != defaultHealthPath {
			out["readiness_probe"] = map[string]any{
				"http_get": map[string]any{"path": path},
			}
		}
	}
	if requireLog != "" {
		// Two readiness answers would need a rule for disagreeing, and the old
		// schema only ever gave one: a require_log entry meant the log line.
		delete(out, "readiness_probe")
		out["ready_log_line"] = requireLog
	}
}

// adaptV1Stop maps the old stop tuning onto the shutdown chain and the lease.
func adaptV1Stop(src, out map[string]any) {
	if v, ok := src["term_timeout"]; ok {
		out["shutdown"] = map[string]any{"timeout_seconds": v}
	}
	if v, ok := src["lease_wait"]; ok {
		out["lease"] = map[string]any{"wait_seconds": v}
	}
}

// adaptV1Start lifts the old launch adjustment to the process itself.
func adaptV1Start(src, out map[string]any) {
	if v, ok := src["args"]; ok {
		out["args"] = v
	}
	if v, ok := src["env"]; ok {
		out["env"] = v
	}
}

// asMap is the map-or-nothing conversion the adapter needs at every level of a
// tree that came out of YAML, where a missing key and a key of the wrong shape
// are both just "nothing to rewrite".
func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
