// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"code.feizaonet.com/ai/harness/internal/harness/render"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/api"
)

// unsupervisedAdvice is what a command that leaves processes behind says about
// them.
//
// It exists because the two commands that start services differ in exactly one
// way a reader cannot see on the screen — whether anything is left watching —
// and the version of this that was only a paragraph in the help text did not
// work: by the time somebody goes looking for it, they have already picked the
// verb. Said at the moment it is true, it is the whole of "start and up are not
// the same command, and you have just run the one without a supervisor".
const unsupervisedAdvice = `These services are unsupervised: nothing brings them back if one exits.
Run "harness compose up" to be there when it does.
`

// keepAdvice is the same observation for `up --keep`, which is the only other
// way a command here ends with processes it is no longer watching. It is not
// unsupervisedAdvice because the advice would be circular: the reader has just
// run up. What is worth knowing is that --keep is why nothing is watching.
const keepAdvice = `--keep left these services running unsupervised, as asked: nothing will restart them now.
`

// unsupervisedNote is the line that goes under a start or a start --restart. It
// returns "" when the advice would be a lie rather than a reminder:
//
//   - a machine payload (-o json, -o yaml) has no room for a sentence and no
//     reader for one, and the JSON is the contract — stdout stays parseable;
//   - a run where anything failed is already saying something louder, and the
//     exit code is non-zero, so advice about what happens next is premature;
//   - a namespace a live supervisor answers for is being watched, whatever the
//     rows this command wrote say. `up` in one terminal and `start` in another
//     is exactly the case where the naive version of this line is simply wrong:
//     start reports "left alone: pid N" because the supervisor's process is
//     already serving, and that process is very much supervised;
//   - a run that left nothing listening has nothing to warn about.
//
// The action is a parameter rather than a caller's concern so that the rules are
// in one place and can be tested without a command tree.
func unsupervisedNote(action string, results []svc.Result, supervised map[string]bool, format string) string {
	if action != svc.ActionStart && action != svc.ActionRestart {
		return ""
	}
	if !render.IsTable(format) {
		return ""
	}
	orphans := false
	for _, r := range results {
		if r.Failed {
			return ""
		}
		// A pid is what says a process is out there to lose: a row with none
		// describes a service this run did not leave running — a dry run, or a
		// selection that turned out to be empty.
		if r.PID > 0 && !supervised[r.Namespace] {
			orphans = true
		}
	}
	if !orphans {
		return ""
	}
	return unsupervisedAdvice
}

// supervisedNamespaces asks, per namespace of a run, whether a live supervisor
// answered for it.
//
// It is Reachable's question and not a socket file's: a socket outlives the
// process that made it, so a connect alone would report a supervisor that was
// killed a week ago as present. The Runtime asks the same question before it
// decides whether to consult a supervisor at all — this asks it again because
// the answer is wanted after the run rather than before it, and a run is over
// too quickly for the answer to be worth carrying through the loop.
func supervisedNamespaces(scope svc.Targets) map[string]bool {
	out := make(map[string]bool, len(scope))
	for _, t := range scope {
		if t.Config == nil {
			// A namespace that would not load has no socket to ask about. Its
			// result is a failure, which already returns "" from the note.
			continue
		}
		if _, err := api.Reachable(t.Config); err == nil {
			out[t.Namespace.Name] = true
		}
	}
	return out
}
