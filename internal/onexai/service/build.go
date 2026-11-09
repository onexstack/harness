// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// build
// ---------------------------------------------------------------------------

// Build compiles the named services with a single build invocation, so the
// whole selection shares one version stamp — the Makefile reads the clock once
// per run, and a second invocation would stamp the other half differently.
func (r *Runtime) Build(ctx context.Context, names []string) []Result {
	started := time.Now()
	dir, argv := r.cfg.BuildCommand(names)
	if len(argv) == 0 {
		detail := "empty build command"
		r.headline("failed", ": "+detail)
		return []Result{{Service: strings.Join(names, " "), Action: ActionBuild, Failed: true,
			Detail: detail, Summary: StateFailed, Cause: CauseBuild}}
	}

	line := strings.Join(argv, " ")
	if r.dryRun {
		detail := fmt.Sprintf("would run `%s` in %s", line, r.cfg.Short(dir))
		r.headline("planned", ": "+detail)
		return []Result{{Service: strings.Join(names, " "), Action: ActionBuild, Summary: StatePlanned,
			Detail: detail}}
	}

	// The build is one command for the whole selection, so it gets one heading
	// rather than a line per service: there is nothing per-service to say until
	// it has finished.
	r.headline(fmt.Sprintf("building %d services", len(names)), " with `"+line+"` in "+r.cfg.Short(dir))

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// The buffer is kept either way: it is what the failure tail is cut from,
	// and what a caller with no screen gets instead of the whole of it.
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if r.buildOut != nil {
		// The same bytes, going out as they are written. A twelve-binary build
		// is minutes, and a screen with nothing on it for minutes is one a
		// reader cannot tell from a hung one.
		out := io.MultiWriter(&buf, r.buildOut)
		cmd.Stdout, cmd.Stderr = out, out
	}
	err := cmd.Run()

	if err != nil {
		r.headline("failed", ": "+err.Error())
		if r.buildOut == nil {
			// Only when nobody was watching: a caller that was handed the output
			// as it happened already has these lines.
			r.errf("last 30 lines of the build:")
			writeBufferTail(r.errOut, &buf, 30)
		}
		return []Result{{Service: strings.Join(names, " "), Action: ActionBuild, Failed: true,
			Detail: err.Error(), Summary: StateFailed, Cause: CauseBuild}}
	}

	out := make([]Result, 0, len(names))
	for _, n := range names {
		out = append(out, Result{Service: n, Action: ActionBuild, Summary: "built",
			Detail: r.cfg.BuildTarget(n)})
		r.record(n, ActionBuild, "ok", 0, r.cfg.BuildTarget(n), started)
	}
	r.headline("built", fmt.Sprintf(" %d services in %s", len(names), time.Since(started).Round(time.Second)))
	return out
}
