// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// spec is the OpenAPI document, served as it is written.
//
// Served as YAML and not converted to JSON: it is the file a reader edits, and
// a converter between the two is a second thing that can disagree with the
// first. The route is named after what it returns.
//
//go:embed openapi.yaml
var spec []byte

// KeyFor is the identity a checkout's socket and its state rows are scoped by.
//
// It is the repository root, symlink-free, so that the three things keyed by it
// — the state rows, the supervisor lock and the control socket — cannot end up
// disagreeing about which checkout they belong to.
func KeyFor(cfg *service.Config) string { return store.NamespaceKey(cfg.RepoRoot()) }

// waitForStop is how long a stop over the API is willing to wait for the
// process to actually be gone before answering anyway.
const waitForStop = 30 * time.Second

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"namespace": s.eng.Namespace(),
		"processes": len(s.eng.Snapshot()),
	})
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, State{
		Namespace: s.eng.Namespace(),
		Processes: s.processesOf(),
		At:        time.Now(),
	})
}

func (s *Server) processes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.processesOf())
}

func (s *Server) process(w http.ResponseWriter, r *http.Request) {
	one, ok := s.one(r.PathValue("name"))
	if !ok {
		httpError(w, http.StatusNotFound, fmt.Errorf("%s is not supervised here", r.PathValue("name")))
		return
	}
	writeJSON(w, http.StatusOK, one)
}

func (s *Server) log(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.one(name); !ok {
		httpError(w, http.StatusNotFound, fmt.Errorf("%s is not supervised here", name))
		return
	}
	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			httpError(w, http.StatusBadRequest, fmt.Errorf("tail=%q is not a count", v))
			return
		}
		tail = n
	}
	lines := s.eng.Lines(name, tail)
	if lines == nil {
		lines = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"process": name, "lines": lines})
}

func (s *Server) restart(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.eng.Restart(name); err != nil {
		httpError(w, http.StatusNotFound, err)
		return
	}
	// Answered as soon as it is accepted, not when the process is back: a
	// restart includes a backoff and a readiness wait, and holding a request
	// open for that would make every caller wait for one that is already
	// watching the state.
	writeJSON(w, http.StatusAccepted, s.oneOrEmpty(name))
}

func (s *Server) stop(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.eng.StopOne(name); err != nil {
		httpError(w, http.StatusNotFound, err)
		return
	}
	if err := s.awaitGone(r, name); err != nil {
		httpError(w, http.StatusGatewayTimeout, err)
		return
	}
	writeJSON(w, http.StatusOK, s.oneOrEmpty(name))
}

func (s *Server) stopAll(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := contextWithTimeout(r, waitForStop)
	defer cancel()
	if err := s.eng.Stop(ctx); err != nil {
		httpError(w, http.StatusGatewayTimeout, err)
		return
	}
	writeJSON(w, http.StatusOK, s.processesOf())
}

// configView is what the catalog says, with everything secret left out.
//
// Environment and arguments are absent rather than redacted: a redaction is
// something that can be got wrong, and the point of this endpoint is to answer
// "what is in this project" rather than "how exactly is it run".
func (s *Server) configView(w http.ResponseWriter, _ *http.Request) {
	cfg := s.eng.Config()
	type view struct {
		Name        string            `json:"name"`
		Bin         string            `json:"bin"`
		Port        string            `json:"port"`
		Description string            `json:"description,omitempty"`
		Groups      []string          `json:"groups,omitempty"`
		Waits       map[string]string `json:"waits_for,omitempty"`
	}
	names := cfg.Names()
	sort.Strings(names)
	out := make([]view, 0, len(names))
	for _, name := range names {
		p := cfg.Process(name)
		v := view{Name: name, Bin: p.Bin, Port: p.Port, Description: p.Description, Groups: p.Group}
		if len(p.DependsOn) > 0 {
			v.Waits = map[string]string{}
			for dep, edge := range p.DependsOn {
				cond := service.CondStarted
				if edge != nil && edge.Condition != "" {
					cond = edge.Condition
				}
				v.Waits[dep] = cond
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"namespace": s.eng.Namespace(),
		"processes": out,
	})
}

func (s *Server) openapi(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(spec)
}

// processesOf is the snapshot in the API's own words.
func (s *Server) processesOf() []Process {
	states := s.eng.Snapshot()
	out := make([]Process, 0, len(states))
	for _, st := range states {
		out = append(out, Process{
			Name:     st.Name,
			State:    string(st.State),
			Ready:    st.Ready,
			PID:      st.PID,
			Restarts: st.Restarts,
			Detail:   st.Detail,
			Paused:   st.Paused,
			Groups:   st.Groups,
		})
	}
	return out
}

func (s *Server) one(name string) (Process, bool) {
	for _, p := range s.processesOf() {
		if p.Name == name {
			return p, true
		}
	}
	return Process{}, false
}

func (s *Server) oneOrEmpty(name string) Process {
	p, _ := s.one(name)
	return p
}

// awaitGone waits for a stopped process to reach a state it can stay in, so
// that a stop which answers "stopped" is one where it is.
func (s *Server) awaitGone(r *http.Request, name string) error {
	deadline := time.Now().Add(waitForStop)
	for time.Now().Before(deadline) {
		if p, ok := s.one(name); !ok || engine.State(p.State).Terminal() {
			return nil
		}
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return fmt.Errorf("%s did not stop within %s", name, waitForStop)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func httpError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func filepathDir(p string) string { return filepath.Dir(p) }

// namespaceKey is the checkout this server's supervisor is scoped to.
func namespaceKey(eng *engine.Engine) string { return KeyFor(eng.Config()) }

// contextWithTimeout bounds a request by its own context as well as a deadline,
// so that a caller hanging up ends the work rather than leaving it to run.
func contextWithTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
