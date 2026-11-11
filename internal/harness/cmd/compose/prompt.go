// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

// catalogPrompt is the whole instruction the agent is given by
// "harness compose init". It is one string, and it is the feature: everything
// else here starts a process, parses an answer and writes a file.
//
// It states the schema rather than pointing at one, because the agent has no
// idea this repository (or the harness CLI) exists — the catalog it writes has to
// be correct from the prompt alone. It says what to leave out as carefully as
// what to write, since every field a generated entry restates is a field that
// can be wrong.
const catalogPrompt = `Write the .harness.yaml service catalog for the repository in your working
directory.

harness compose starts, stops and reports on this repository's local backend
processes: one process per service, each with a binary, a port, and a way to
tell whether it is serving. It reads what it needs from .harness.yaml at the
repository root. Your job is to write that file by finding out what the services
here actually are.

HOW TO FIND OUT

- cmd/ holds one directory per service; cmd/<name>/main.go is the convention.
- The Makefile says which target builds which binary and where it lands — by
  default _output/platforms/<goos>/<goarch>/<bin>.
- Each service's own config file gives its listen address and sometimes a health
  path. It is named after the binary, so a service whose bin is
  ox-iam-apiserver has configs/ox-iam-apiserver.yaml here, or the machine's copy
  at ~/.onex/ox-iam-apiserver.yaml.
- A service here is something that runs and listens. A library, a test helper or
  a one-shot tool is not one.

THE FILE, BY EXAMPLE

version: 2

# One entry per service. The order they are written in is the order they start
# in, so jobserver goes last if it is here: it takes a lock lease, and starting
# it earlier leaves it waiting on a lock that nothing else has taken yet.
#
# An entry with no body — "iam:" and nothing under it — means "this one, with
# everything defaulted". That is the usual case, and writing the defaults out is
# how a correct file becomes a file with a mistake in it.
processes:
  iam:
  content:
  agent:

  # Only where a service differs from the conventions below.
  mqserver:
    bin: ox-mqserver
    port: obs.bind-address
  fake-wechatpay:
    bin: ox-fake-wechatpay
    port: listen
    readiness_probe:
      tcp: {}
  jobserver:
    bin: ox-jobserver
    port: watch.healthz-addr
    ready_log_line: "Successfully started watch server"
    shutdown:
      timeout_seconds: 30
    lease:
      wait_seconds: 12

WHAT AN ENTRY CAN SAY

  bin      the executable's name in the build output.
           Default: ox-<name>-apiserver.
  port     a dotted path into that service's own config file.
           Default: mesh.http-addr. A root-level key is one segment: listen.
           A bare number is taken as the port itself.
  readiness_probe
           how "serving" is decided, and the default is HTTP GET /healthz
           expecting 200 because that is what these apiservers serve. Exactly
           one of:
             http_get: {path: /healthz, status_code: 200}
             exec:     {command: "curl -fsS localhost:8080/healthz"}
             tcp:      {}      nothing to ask; a listener is all there is
           plus, when the defaults do not fit: initial_delay_seconds,
           period_seconds, timeout_seconds, success_threshold,
           failure_threshold.
  liveness_probe
           the same shape, checked while the service is running rather than
           while it starts.
  ready_log_line
           a line that must appear in the log before the service counts as
           started, for one whose health endpoint answers before it is really
           working. It and readiness_probe decide the same thing, so writing
           both is an error.
  shutdown signal (default SIGTERM), timeout_seconds (how long to wait after it
           before SIGKILL; default 20, and 30 for jobserver), command (run once
           before the signal).
  lease    wait_seconds: how long a lock lease may still be held by a process
           that had to be killed.
  args     extra arguments, for a service that needs more than the standard
           --config <path> invocation. env: extra environment variables.
  depends_on
           what this one waits for, and what "ready" means for it:
             depends_on:
               iam:
                 condition: process_healthy
           The conditions are process_started, process_completed,
           process_completed_successfully, process_healthy and process_log_ready.
  restart  no (the default), always, on_failure, exit_on_failure.
  group    labels for grouping, e.g. [core]. Not a namespace.
  replicas how many copies to run. It may not be written together with port:
           copies would share one config file and race for one port.
  schedule, watch
           run on a timer, or restart when files change. Both need a reason to
           be there.

WHAT NOT TO WRITE

- Do not write repo, bin_dir, config_dir or log_dir. They are worked out from
  the checkout the file is found in, and an absolute path baked in here would be
  wrong for every other machine that clones this repository.
- Do not list a service you did not find.
- Do not write timeouts, an order or a field you have no reason to believe is
  different from the default. In particular: do not write restart, depends_on,
  liveness_probe, group or schedule unless the service's own code, flags or
  config show that they are needed. A plausible-looking guess here is worse than
  an absent field, because the absent field gets the right answer.

THE RULES

1. Read the port out of each service's config file. Do not guess it: a port key
   that does not exist is reported as a service with no port at all, which is a
   worse failure than leaving the service out of the file.
2. Leave out everything the conventions already cover. An entry is a difference,
   not a restatement.
3. Answer with the file and nothing else: no explanation before it, no summary
   after it, no markdown code fences. The first line of your answer is
   version: 2.
`
