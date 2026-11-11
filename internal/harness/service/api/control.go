// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// This file is the control surface's second half: the endpoints that answer
// questions no list of processes can, and the ones that do something other than
// start, stop or restart a process.
//
// The dividing line for what belongs here is the same one the whole supervisor
// is built on. An endpoint may report what the supervisor knows and may ask it
// to act on a process it is already supervising; nothing here can change the
// catalog, because the catalog is a file and a file is not something a socket
// should be able to rewrite.

// GraphNode is one process in the dependency graph.
type GraphNode struct {
	Name string `json:"name"`
	// State is the supervisor's word for where it is, and Paused the flag that
	// does not fit in that word.
	State    string   `json:"state"`
	Ready    bool     `json:"ready"`
	Paused   bool     `json:"paused,omitempty"`
	PID      int      `json:"pid,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	Restarts int      `json:"restarts,omitempty"`
}

// GraphEdge is one dependency: To waits for From under Condition.
type GraphEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Condition string `json:"condition"`
}

// Graph is the project as a graph.
//
// It exists because a list cannot show what a project is: which service is
// waiting for which is the shape of a startup, and the order a list happens to
// be in is a fact about the catalog rather than about who needs whom.
type Graph struct {
	Namespace string      `json:"namespace"`
	Nodes     []GraphNode `json:"nodes"`
	Edges     []GraphEdge `json:"edges"`
}

func (s *Server) graph(w http.ResponseWriter, _ *http.Request) {
	states := s.processesOf()
	nodes := make([]GraphNode, 0, len(states))
	for _, p := range states {
		nodes = append(nodes, GraphNode{
			Name:     p.Name,
			State:    p.State,
			Ready:    p.Ready,
			Paused:   p.Paused,
			PID:      p.PID,
			Groups:   p.Groups,
			Restarts: p.Restarts,
		})
	}

	edges := []GraphEdge{}
	if g := s.eng.Graph(); g != nil {
		cfg := s.eng.Config()
		// Built from the topological order rather than from the catalog, so that
		// an edge to something outside this run is absent here exactly as it is
		// absent from what is being run.
		for _, name := range g.TopoOrder() {
			deps := g.Dependencies(name)
			sort.Strings(deps)
			for _, dep := range deps {
				edges = append(edges, GraphEdge{
					From:      dep,
					To:        name,
					Condition: g.Condition(cfg, name, dep),
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, Graph{Namespace: s.eng.Namespace(), Nodes: nodes, Edges: edges})
}

// Ports is what a process is listening on.
type Ports struct {
	Process string `json:"process"`
	PID     int    `json:"pid"`
	// Ports is what the machine says, and Configured is what the catalog said to
	// listen on. Both are here because they can disagree: a service that read a
	// different file, or picked its own port, is a thing worth being able to see.
	Ports      []int `json:"ports"`
	Configured int   `json:"configured,omitempty"`
}

func (s *Server) ports(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, ok := s.one(name)
	if !ok {
		httpError(w, http.StatusNotFound, fmt.Errorf("%s is not supervised here", name))
		return
	}
	configured, _ := s.eng.Config().PortOf(name)
	out := Ports{Process: name, PID: p.PID, Configured: configured, Ports: []int{}}
	if p.PID > 0 {
		ports, err := service.ListeningPorts(p.PID)
		if err != nil {
			// Said rather than swallowed: "it is listening on nothing" and "this
			// machine cannot tell me what it is listening on" are different
			// answers, and the second one is not the service's fault.
			httpError(w, http.StatusServiceUnavailable, err)
			return
		}
		if ports != nil {
			out.Ports = ports
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// signalBody is the one thing this endpoint takes.
type signalBody struct {
	Signal string `json:"signal"`
}

func (s *Server) signal(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body signalBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		httpError(w, http.StatusBadRequest, fmt.Errorf("the body is not {\"signal\": \"SIGUSR1\"}: %w", err))
		return
	}
	if body.Signal == "" {
		httpError(w, http.StatusBadRequest, fmt.Errorf("no signal was named"))
		return
	}
	if err := s.eng.Signal(name, body.Signal); err != nil {
		httpError(w, statusFor(name, s, err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"process": name, "signal": body.Signal})
}

func (s *Server) pause(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.eng.Pause(name); err != nil {
		httpError(w, statusFor(name, s, err), err)
		return
	}
	writeJSON(w, http.StatusOK, s.oneOrEmpty(name))
}

func (s *Server) unpause(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.eng.Unpause(name); err != nil {
		httpError(w, statusFor(name, s, err), err)
		return
	}
	writeJSON(w, http.StatusOK, s.oneOrEmpty(name))
}

// forgetLog throws away what the supervisor remembers of a process's output.
//
// DELETE rather than POST, because it is the one endpoint here that takes
// something away. What it takes away is the supervisor's copy: the file on disk
// is untouched, which is why a client that clears the log can still read it.
func (s *Server) forgetLog(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := s.one(name); !ok {
		httpError(w, http.StatusNotFound, fmt.Errorf("%s is not supervised here", name))
		return
	}
	s.eng.TruncateLog(name)
	writeJSON(w, http.StatusOK, map[string]any{"process": name, "lines": []string{}})
}

// Project is what this supervisor is running and since when.
type Project struct {
	Namespace string `json:"namespace"`
	Repo      string `json:"repo"`
	// StartedAt is when supervision began, so that "how long has this been up"
	// is answerable without knowing when the question was first asked.
	StartedAt time.Time `json:"started_at"`
	Uptime    string    `json:"uptime"`
	Processes int       `json:"processes"`
	Running   int       `json:"running"`
	Paused    int       `json:"paused"`
	// Groups are the labels the catalog gave its processes: what `--groups`
	// accepts, and what a caller has to know to ask for a subset.
	Groups []string `json:"groups"`
	// Version is the catalog schema this supervisor reads, which is the one
	// number that says whether a caller and a supervisor speak the same language.
	Version int `json:"catalog_version"`
}

func (s *Server) project(w http.ResponseWriter, _ *http.Request) {
	states := s.processesOf()
	out := Project{
		Namespace: s.eng.Namespace(),
		Repo:      s.eng.Config().RepoRoot(),
		Processes: len(states),
		Groups:    s.eng.Config().Groups(),
		Version:   service.Version,
	}
	for _, p := range states {
		if p.State == string(engine.StateRunning) {
			out.Running++
		}
		if p.Paused {
			out.Paused++
		}
	}
	if at := s.eng.StartedAt(); !at.IsZero() {
		out.StartedAt = at
		out.Uptime = time.Since(at).Round(time.Second).String()
	}
	writeJSON(w, http.StatusOK, out)
}

// groups is what `--groups` accepts in this checkout.
//
// It is not called namespaces, though the supervisor this borrows from calls it
// that: a namespace here is a checkout, which is a different thing from a label
// a catalog puts on a process, and one word cannot mean both.
func (s *Server) groups(w http.ResponseWriter, _ *http.Request) {
	groups := s.eng.Config().Groups()
	writeJSON(w, http.StatusOK, map[string]any{"namespace": s.eng.Namespace(), "groups": groups})
}

// statusFor picks the status an error deserves: a process that is not here is a
// 404, and anything else is the request having reached a process that would not
// take it.
func statusFor(name string, s *Server, err error) int {
	if _, ok := s.one(name); !ok {
		return http.StatusNotFound
	}
	return http.StatusConflict
}
