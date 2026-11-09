// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package api

import "net/http"

// Route is one endpoint of the control surface, without the code that serves
// it. It is what the OpenAPI drift test compares against, and what a reader of
// the document is being promised.
type Route struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Summary string `json:"summary"`
}

// route is a Route with its handler.
type route struct {
	Route
	serve func(*Server, http.ResponseWriter, *http.Request)
}

// routes is the whole surface.
//
// One table rather than a run of mux.HandleFunc calls, for the same reason the
// verb subcommands share one implementation: there is then one place an
// endpoint has to be added, and it is the place the drift test looks. A mux
// built from this and a document checked against it cannot disagree about what
// exists without a test failing.
//
// What is deliberately absent: a scale endpoint (replicas are configuration,
// not a thing to change at runtime), and anything that would take a process's
// environment out of the process.
//
// The two streams are here, though they were once argued against on the grounds
// that the supervisor's own output is the stream: `compose up` prints to a terminal
// and `--no-tui` prints to a pipe, and both of those are a person reading. A
// program that wants to follow a supervisor — a console, a test, another
// checkout's tooling — has no terminal to read, and polling the state once a
// second is that program deciding for itself what it missed.
func routes() []route {
	return []route{
		{Route{"GET", "/v1/healthz",
			"Report that the supervisor is alive."}, (*Server).health},
		{Route{"GET", "/v1/state",
			"The whole project, in dependency order."}, (*Server).state},
		{Route{"GET", "/v1/project",
			"What is being supervised, and since when."}, (*Server).project},
		{Route{"GET", "/v1/graph",
			"The dependency graph: every process, and what waits for what."}, (*Server).graph},
		{Route{"GET", "/v1/groups",
			"The group labels the catalog gave, which are what --groups narrows by."}, (*Server).groups},
		{Route{"GET", "/v1/processes",
			"The processes, flat."}, (*Server).processes},
		{Route{"GET", "/v1/processes/{name}",
			"One process."}, (*Server).process},
		{Route{"GET", "/v1/processes/{name}/log",
			"Recent output of one process, from the supervisor's ring buffer."}, (*Server).log},
		{Route{"DELETE", "/v1/processes/{name}/log",
			"Forget the output the supervisor is holding for one process, leaving the file."}, (*Server).forgetLog},
		{Route{"GET", "/v1/processes/{name}/ports",
			"What one process is listening on, as the machine sees it."}, (*Server).ports},
		{Route{"GET", "/v1/processes/{name}/log/ws",
			"One process's output as it arrives, over a WebSocket."}, (*Server).logStream},
		{Route{"GET", "/v1/events",
			"The state as it changes, over a WebSocket, starting with a snapshot."}, (*Server).events},
		{Route{"POST", "/v1/processes/{name}/restart",
			"Take one process down and bring it back."}, (*Server).restart},
		{Route{"POST", "/v1/processes/{name}/stop",
			"Take one process down and leave it down."}, (*Server).stop},
		{Route{"POST", "/v1/processes/{name}/signal",
			"Send one signal to a process and everything it started."}, (*Server).signal},
		{Route{"POST", "/v1/processes/{name}/pause",
			"Stop a process from being scheduled without taking it down."}, (*Server).pause},
		{Route{"POST", "/v1/processes/{name}/unpause",
			"Let a paused process run again."}, (*Server).unpause},
		{Route{"POST", "/v1/project/stop",
			"Stop every process, in reverse dependency order."}, (*Server).stopAll},
		{Route{"GET", "/v1/config",
			"What the catalog says, without any environment in it."}, (*Server).configView},
		{Route{"GET", "/openapi.yaml",
			"This document."}, (*Server).openapi},
	}
}

// Routes is the surface with its handlers left out, for the drift test and for
// anything that wants to know what a supervisor can be asked.
func Routes() []Route {
	all := routes()
	out := make([]Route, 0, len(all))
	for _, rt := range all {
		out = append(out, rt.Route)
	}
	return out
}
