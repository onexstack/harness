// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// Options is what a server needs.
type Options struct {
	// Engine is what is being served. The server holds no state of its own: it
	// reads the supervisor's snapshot and forwards commands to it.
	Engine *engine.Engine
	// Network is "unix" (the default) or "tcp".
	Network string
	// Addr is the socket path, or host:port for TCP. Empty means the default
	// for the network: the checkout's socket, or DefaultTCPAddr.
	Addr string
	// Token, when set, is required as a bearer token. It is mandatory on TCP —
	// where every process on the machine can reach the port — and meaningless
	// on a unix socket, whose file mode is the access control.
	Token string
	// Stderr is where a warning about an unauthenticated TCP listener goes.
	Stderr io.Writer
}

// Server serves one supervisor's control surface.
type Server struct {
	eng  *engine.Engine
	opts Options

	srv  *http.Server
	ln   net.Listener
	addr string
	// socket is the file to remove on the way out, empty for TCP.
	socket string
}

// New builds the server and takes its endpoint, without serving yet.
func New(o Options) (*Server, error) {
	if o.Engine == nil {
		return nil, errors.New("api: no supervisor to serve")
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	s := &Server{eng: o.Engine, opts: o}

	ln, err := s.listen()
	if err != nil {
		return nil, err
	}
	s.ln = ln
	s.addr = ln.Addr().String()

	mux := http.NewServeMux()
	for _, rt := range routes() {
		mux.HandleFunc(rt.Method+" "+rt.Path, func(w http.ResponseWriter, r *http.Request) {
			rt.serve(s, w, r)
		})
	}
	s.srv = &http.Server{
		Handler:           s.authorize(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

// listen takes the endpoint, clearing a socket left behind by a supervisor that
// was killed rather than stopped.
func (s *Server) listen() (net.Listener, error) {
	if s.opts.Network == "tcp" {
		addr := s.opts.Addr
		if addr == "" {
			addr = DefaultTCPAddr
		}
		if s.opts.Token == "" {
			fmt.Fprintf(s.opts.Stderr,
				"Warning: serving %s over TCP with no token; anything that can reach the port can stop your services\n",
				addr)
		}
		return net.Listen("tcp", addr)
	}

	path := s.opts.Addr
	if path == "" {
		p, err := SocketPath(namespaceKey(s.eng))
		if err != nil {
			return nil, err
		}
		path = p
	}
	if err := os.MkdirAll(filepathDir(path), 0o700); err != nil {
		return nil, fmt.Errorf("api: create the run directory: %w", err)
	}
	// A socket file outlives the process that made it, so a supervisor that was
	// killed leaves one that listen() refuses. Dialing it settles the question:
	// something answering means the precondition really is taken, and nothing
	// answering means the file is the last supervisor's remains.
	if _, err := os.Stat(path); err == nil {
		if c, derr := net.DialTimeout("unix", path, time.Second); derr == nil {
			_ = c.Close()
			return nil, fmt.Errorf("api: another supervisor is already listening on %s", path)
		}
		if rerr := os.Remove(path); rerr != nil {
			return nil, fmt.Errorf("api: remove the stale socket %s: %w", path, rerr)
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	// After the listener exists, so the mode is set on the socket that is
	// there rather than on a name that does not exist yet.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("api: tighten the socket %s: %w", path, err)
	}
	s.socket = path
	return ln, nil
}

// Start serves until Close. It returns immediately: the caller has a supervisor
// to run.
func (s *Server) Start() {
	go func() {
		// A closed listener is how Close ends this, and it is not a failure to
		// report.
		if err := s.srv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(s.opts.Stderr, "Warning: the control surface stopped: %v\n", err)
		}
	}()
}

// Addr is where it is listening: a socket path, or host:port.
func (s *Server) Addr() string { return s.addr }

// Close stops serving and takes the socket file with it.
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := s.srv.Shutdown(ctx)
	if s.socket != "" {
		// Removed rather than left: a socket file with nothing behind it is a
		// connection refused that looks like a supervisor refusing to answer.
		_ = os.Remove(s.socket)
	}
	return err
}

// authorize requires the token, when there is one.
func (s *Server) authorize(next http.Handler) http.Handler {
	if s.opts.Token == "" {
		return next
	}
	want := []byte(s.opts.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		// Constant time, because a token compared with == is a token an
		// attacker can read one byte at a time out of the timing.
		if subtle.ConstantTimeCompare(got, want) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
