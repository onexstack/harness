// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// PortSource says where a service's port came from.
type PortSource string

const (
	// PortSourceConfig is a port the catalog declared: either read out of the
	// service's own config file through `port:`, or written in the catalog as a
	// literal number. Either way somebody chose it, which is what makes it ours
	// to report as this service's port.
	PortSourceConfig PortSource = "config"
	// PortSourceDefault is the built-in table's number, standing in for a config
	// that could not supply one.
	//
	// Acting on it is right — stopping a process whose config has gone missing
	// is the one thing that must always work — but reporting it as the service's
	// port is not. Nothing configured the service to listen there, so whatever
	// is found on that number belongs to somebody else, and a row that treated
	// it as ours would name a stranger's process as this service's.
	PortSourceDefault PortSource = "default"
	// PortSourceUnknown is neither: no port in the config, and no built-in
	// number to stand in for it.
	PortSourceUnknown PortSource = "unknown"
)

// ResolvePort returns a service's port, and where it came from.
//
// The distinction exists because the two answers are the same type and nothing
// like the same fact: one is where this service listens, the other is where it
// would listen if anyone had configured it to. Callers that are about to act
// want either; callers that are about to report want to know which.
func (c *Config) ResolvePort(name string) (int, PortSource, error) {
	svc := c.Process(name)
	if svc == nil {
		return 0, PortSourceUnknown, fmt.Errorf("%w: unknown service %q", ErrBadCatalog, name)
	}

	// A process that has said it does not listen is not a process whose port
	// failed to resolve, and the difference is worth a message of its own: the
	// fallback below exists to keep a service with an unreadable config
	// stoppable, and it must not be reached for one that never had a port.
	if svc.Port == PortNone {
		return 0, PortSourceUnknown, fmt.Errorf("%w: %s declares no port (%s)",
			ErrNoConfig, name, PortNone)
	}

	// A bare number is the port itself. It is checked first because a catalog
	// that spells the port out is not asking anyone to look it up, and reading
	// it as a dotted key would send the lookup after a field named "8188".
	if p, err := strconv.Atoi(svc.Port); err == nil {
		if p <= 0 || p > 65535 {
			return 0, PortSourceUnknown, fmt.Errorf("%w: port %d for %s is out of range", ErrBadCatalog, p, name)
		}
		return p, PortSourceConfig, nil
	}

	path := c.ConfigPath(name)
	if path == "" {
		return 0, PortSourceUnknown, fmt.Errorf(
			"%w: %s has no config file, so the port key %q cannot be read; write the port itself",
			ErrNoConfig, name, svc.Port)
	}
	if root, err := readYAMLMap(path); err == nil {
		if v, ok := lookupDotted(root, svc.Port); ok {
			if p, err := portFromValue(v); err == nil {
				return p, PortSourceConfig, nil
			}
		}
	}

	// The fallback exists only so that a temporarily unreadable config can never
	// stop us *stopping* an already-running process, which is the one thing that
	// must always work. It is not an answer about where the service listens, and
	// it says so by naming itself.
	if svc.PortFallback > 0 {
		return svc.PortFallback, PortSourceDefault, nil
	}
	return 0, PortSourceUnknown, fmt.Errorf("%w: no port for %s (key %q in %s)", ErrNoConfig, name, svc.Port, path)
}

// PortOf is ResolvePort for the callers that are about to act on the port, and
// who are therefore owed an answer even when the config has none. A caller that
// is going to *report* the number wants ResolvePort, so it can tell the two
// apart.
func (c *Config) PortOf(name string) (int, error) {
	port, _, err := c.ResolvePort(name)
	return port, err
}

// portFromValue turns a config value into a port number. The value is an
// address string ("0.0.0.0:8180", ":8180", "127.0.0.1:8199") or, in a config
// that spells it that way, a bare number.
func portFromValue(v any) (int, error) {
	switch t := v.(type) {
	case int:
		return t, nil
	case int64:
		return int(t), nil
	case string:
		return ParseAddrPort(t)
	}
	return 0, fmt.Errorf("port value %v is not an address", v)
}

// ParseAddrPort extracts the port from an address, taking the last colon so a
// bracketed IPv6 host does not confuse it.
func ParseAddrPort(addr string) (int, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0, fmt.Errorf("empty address")
	}
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return 0, fmt.Errorf("address %q has no port", addr)
	}
	p, err := strconv.Atoi(strings.TrimSpace(addr[idx+1:]))
	if err != nil {
		return 0, fmt.Errorf("address %q has no numeric port", addr)
	}
	if p <= 0 || p > 65535 {
		return 0, fmt.Errorf("address %q has an out-of-range port", addr)
	}
	return p, nil
}

// lookupDotted walks a nested map along a dotted key, e.g. "mesh.http-addr".
func lookupDotted(root map[string]any, dotted string) (any, bool) {
	if root == nil || dotted == "" {
		return nil, false
	}
	var cur any = root
	for _, seg := range strings.Split(dotted, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[seg]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func readYAMLMap(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return m, nil
}
