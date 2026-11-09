// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"fmt"
	"maps"
	"strings"
	"text/template"
)

// renderVars renders one catalog value as a Go template over the variables in
// scope.
//
// # The sandbox is the absence of a FuncMap
//
// text/template's built-ins can address a map, compare and print, and that is
// all they can do. No function is registered here — no readFile, no exec, no
// env — so a template cannot reach the filesystem, run a program or read the
// environment. That matters because the text being rendered comes from a file
// in a checkout, and a checkout is a thing somebody clones and runs: the
// substitutions are a way to spell a value, and nothing more. (The supervisor
// this borrows from has no FuncMap either, and for the same reason.)
//
// An unknown variable renders as "<no value>" rather than as nothing, which is
// what text/template does by default and is the louder of the two: a path with
// that in it is a mistake a reader notices, and one that is silently empty is
// not.
func renderVars(vars map[string]string, s string) (string, error) {
	// The fast path is not an optimisation with a behaviour of its own: a value
	// with no action in it renders to itself, so a path that happens to contain
	// a brace is never handed to the parser.
	if !strings.Contains(s, "{{") {
		return s, nil
	}
	t, err := template.New("").Parse(s)
	if err != nil {
		return "", fmt.Errorf("not a valid template: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, vars); err != nil {
		return "", fmt.Errorf("could not be rendered: %w", err)
	}
	return buf.String(), nil
}

// renderProcess renders the fields a catalog may template, and nothing else.
//
// # Which fields, and why not the others
//
// `command`, `working_dir`, `description`, each environment entry and the probe
// fields are rendered; `args`, `ready_log_line`, `shutdown.*` and `watch.paths`
// are not. The line is drawn on what a variable is *for* here: spelling a value
// that varies by machine — a directory, a port, a host. A variable inside a
// shutdown command or a watched path would be a variable that changes what is
// watched or how a service is killed, which is not a thing to discover at run
// time; and `args` is left alone because a process's argv is already structured
// and a template there would be a way to smuggle a second command line past the
// one the shell is given.
//
// `is_template_disabled` turns off the first of them only, which is what it
// says: a command line is the field whose shell syntax can collide with a
// template's braces.
func (c *Config) renderProcess(name string, p *Process) error {
	vars := map[string]string{}
	maps.Copy(vars, c.Vars)
	maps.Copy(vars, p.Vars)

	render := func(field, s string) (string, error) {
		if s == "" {
			return s, nil
		}
		out, err := renderVars(vars, s)
		if err != nil {
			return "", fmt.Errorf("%w: %s.%s %s", ErrBadCatalog, name, field, err)
		}
		return out, nil
	}

	var err error
	if !p.DisableCommandTemplate {
		if p.Command, err = render("command", p.Command); err != nil {
			return err
		}
	}
	if p.WorkingDir, err = render("working_dir", p.WorkingDir); err != nil {
		return err
	}
	if p.Description, err = render("description", p.Description); err != nil {
		return err
	}
	if p.LogLocation, err = render("log_location", p.LogLocation); err != nil {
		return err
	}
	for k, v := range p.Env {
		rendered, rerr := render("env."+k, v)
		if rerr != nil {
			return rerr
		}
		p.Env[k] = rendered
	}
	for _, probe := range []struct {
		field string
		p     *Probe
	}{{"readiness_probe", p.ReadinessProbe}, {"liveness_probe", p.LivenessProbe}} {
		if err := renderProbe(probe.field, probe.p, render); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// renderProbe renders the fields of one probe that name something.
func renderProbe(field string, p *Probe, render func(string, string) (string, error)) error {
	if p == nil {
		return nil
	}
	var err error
	if p.Exec != nil {
		if p.Exec.Command, err = render(field+".exec.command", p.Exec.Command); err != nil {
			return err
		}
		if p.Exec.WorkingDir, err = render(field+".exec.working_dir", p.Exec.WorkingDir); err != nil {
			return err
		}
	}
	if g := p.HTTPGet; g != nil {
		for _, f := range []struct {
			name string
			val  *string
		}{
			{"host", &g.Host}, {"scheme", &g.Scheme}, {"path", &g.Path},
		} {
			if *f.val, err = render(field+".http_get."+f.name, *f.val); err != nil {
				return err
			}
		}
		// A probe's port is a number, so a template there is a YAML type error
		// before this ever runs — the field cannot hold one.
	}
	return nil
}
