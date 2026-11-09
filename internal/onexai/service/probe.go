// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// probeTick is how often readiness is re-checked. Short enough that a service
// which comes up in 300ms is reported promptly, long enough not to spin.
const probeTick = 200 * time.Millisecond

// ProbeTarget is what a probe is checked against.
//
// Port is supplied rather than looked up because the caller has already had to
// resolve it — a probe that resolved it again could disagree with the process
// the caller actually launched.
type ProbeTarget struct {
	// Port is the process's own port, used when the probe does not name one.
	Port int
	// Dir and Env are the working directory and environment an exec probe runs
	// in. The zero value means this process's own, which is what a check that
	// tests something the service itself would do wants.
	Dir string
	Env []string
	// ShellArgs is the argv prefix that turns an exec probe's command string
	// into a command — the project's shell, then the flag. Empty means the
	// /bin/sh default.
	ShellArgs []string
}

// ProbeSatisfied runs one check and returns why it did not pass.
//
// One check, not one `PeriodSeconds` of them: the threshold logic (three
// failures in a row, say) belongs to whoever is looping, because only they know
// how many attempts have already failed.
func ProbeSatisfied(ctx context.Context, p *Probe, t ProbeTarget) error {
	if p == nil {
		return nil
	}
	if p.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(p.TimeoutSeconds)*time.Second)
		defer cancel()
	}

	switch p.Kind() {
	case ProbeHTTPGet:
		return probeHTTP(ctx, p.HTTPGet, t.Port)
	case ProbeTCP:
		return probeTCP(ctx, p.TCP, t.Port)
	case ProbeExec:
		return probeExec(ctx, p.Exec, t)
	default:
		return fmt.Errorf("probe declares no check")
	}
}

// probeHTTP asks for a status code.
func probeHTTP(ctx context.Context, g *HTTPGetProbe, defaultPort int) error {
	host := orDefault(g.Host, "127.0.0.1")
	scheme := orDefault(g.Scheme, "http")
	port := g.Port
	if port == 0 {
		port = defaultPort
	}
	if port == 0 {
		return fmt.Errorf("http_get has no port to ask")
	}
	path := g.Path
	if path == "" {
		path = "/"
	}
	want := g.StatusCode
	if want == 0 {
		want = http.StatusOK
	}

	url := fmt.Sprintf("%s://%s:%d%s", scheme, host, port, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	// Its own client, not the default one: the default follows a redirect to
	// whatever the service says, and a health check that can be redirected is
	// a health check that can be answered by something else.
	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// Drained so the connection can be closed cleanly rather than reset.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != want {
		return fmt.Errorf("%s answered %d, want %d", url, resp.StatusCode, want)
	}
	return nil
}

// probeTCP waits for something to accept a connection.
func probeTCP(ctx context.Context, t *TCPProbe, defaultPort int) error {
	host := "127.0.0.1"
	port := defaultPort
	if t != nil {
		host = orDefault(t.Host, host)
		if t.Port != 0 {
			port = t.Port
		}
	}
	if port == 0 {
		return fmt.Errorf("tcp probe has no port to check")
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return conn.Close()
}

// WaitReady blocks until the service is serving, or the budget runs out.
//
// # Why readiness is separate from liveness
//
// "The process exists" and "the service answers" are different questions, and
// conflating them is how a start reports success against a process that never
// bound its port. Here the port must answer (or be listening, for a service
// with no health endpoint) *and* the process holding it must be the binary we
// meant to start — otherwise the 200 came from somebody else's copy, which the
// old script went out of its way to detect.
func (r *Runtime) WaitReady(name string, timeout time.Duration) error {
	p := r.cfg.Process(name)
	if p == nil {
		return fmt.Errorf("%w: unknown service %q", ErrBadCatalog, name)
	}
	port, err := r.cfg.PortOf(name)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)

	// A process with no readiness signal is ready as soon as it is running.
	// Waiting for a check it never declared would only ever time out.
	if p.ReadinessProbe != nil {
		target := ProbeTarget{Port: port}
		for time.Now().Before(deadline) {
			if ProbeSatisfied(context.Background(), p.ReadinessProbe, target) == nil {
				if err := r.confirmListenerIsOurs(name, port); err != nil {
					return err
				}
				break
			}
			time.Sleep(probeTick)
		}
		if err := ProbeSatisfied(context.Background(), p.ReadinessProbe, target); err != nil {
			return fmt.Errorf("%w: %s on port %d after %s: %v", ErrHealthTimeout, name, port, timeout, err)
		}
	}

	if p.ReadyLogLine != "" {
		if err := r.WaitLogLine(name, p.ReadyLogLine, time.Until(deadline)); err != nil {
			return err
		}
	}
	return nil
}

// confirmListenerIsOurs checks that whatever holds the port is the binary this
// catalog would have started. It is skipped when the port cannot be attributed
// (lsof unavailable, or a fixture whose listener we did not launch), because
// refusing to start over an unattributable listener would be worse than the
// ambiguity — the port-holder check in Start already refuses a foreign one.
func (r *Runtime) confirmListenerIsOurs(name string, port int) error {
	want := r.cfg.BinPath(name)
	if _, err := os.Stat(want); err != nil {
		return nil
	}
	pids, err := ListenersOn(port)
	if err != nil || len(pids) == 0 {
		return nil
	}
	for _, pid := range pids {
		if exe, err := ExeOf(pid); err == nil && sameFile(exe, want) {
			return nil
		}
	}
	exe, _ := ExeOf(pids[0])
	return fmt.Errorf("%w: %s: port %d is answered by %s, not %s",
		ErrForeignListener, name, port, exe, want)
}

// WaitLogLine waits for a fixed string to appear in the service's log. It is the
// only readiness signal for a service whose health endpoint is served before it
// is actually working (jobserver: /healthz answers from a goroutine started
// before the lease is taken, and a process that never takes the lease is
// Running, healthy and syncing nothing).
func (r *Runtime) WaitLogLine(name, line string, within time.Duration) error {
	if within <= 0 {
		return fmt.Errorf("%w: %s: %q did not appear", ErrHealthTimeout, name, line)
	}
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if logContains(r.logPath(name), line) {
			return nil
		}
		time.Sleep(probeTick)
	}
	return fmt.Errorf("%w: %s: the log never said %q", ErrHealthTimeout, name, line)
}

func logContains(path, needle string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(b), needle)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
