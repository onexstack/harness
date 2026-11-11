// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"
	"hash/fnv"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/fatih/color"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

// This file is the adapter between the engine's vocabulary and the board's.
// It lives here, in the command layer, because the alternative is the engine
// knowing about terminals and the TUI package knowing about supervisors — and
// the rule the whole layout rests on is that neither does.

// qual names a process the way a run that spans checkouts must. One checkout
// names its services plainly — it has one menu of them and nothing to
// disambiguate — so a run that does not span produces the output it always did.
//
// It is the rule listHeaders has for the NAMESPACE column and namespacesIn has
// for a payload, applied to a name instead of a column: a label that is the only
// one on the screen is a label that costs width and says nothing.
func qual(multi bool, ns, name string) string {
	if !multi || name == "" {
		return name
	}
	return ns + "/" + name
}

// boardRows turns a snapshot into what the board draws.
//
// The port comes from the catalog rather than from the process, because it is
// what the catalog says the service listens on: asking the process would mean
// asking the operating system, which is a different question with a different
// answer for a service that has not bound anything yet.
func boardRows(states []engine.ProcessState, cfg *svc.Config, eng *engine.Engine, multi bool, ns string) []tui.BoardRow {
	rows := make([]tui.BoardRow, 0, len(states))
	for _, s := range states {
		port, _ := cfg.PortOf(s.Name)
		rows = append(rows, tui.BoardRow{
			ID:       qual(multi, ns, s.Name),
			Port:     port,
			State:    string(s.State),
			Ready:    s.Ready,
			PID:      s.PID,
			Restarts: s.Restarts,
			Detail:   s.Detail,
			Paused:   s.Paused,
			Silent:   silenceOf(eng, s),
		})
	}
	return rows
}

// silentAfter is how long a running process may say nothing before the board
// mentions it.
//
// Two minutes: long enough that a service which is merely quiet is not accused
// of anything, short enough that one that hung during a startup is noticed while
// somebody is still watching. The services here log on every request, so a
// silent one is a silent one.
const silentAfter = 2 * time.Minute

// silenceOf renders how long a process has been quiet, or nothing at all when
// that is not worth saying yet.
func silenceOf(eng *engine.Engine, s engine.ProcessState) string {
	if s.State != engine.StateRunning || s.Paused {
		return ""
	}
	silent, ever := eng.SilentFor(s.Name)
	if !ever || silent < silentAfter {
		return ""
	}
	return silent.Round(time.Second).String()
}

// boardInfo is what the board's information pane shows for one process.
//
// It is built here rather than in the TUI package because it is a reading of the
// catalog, and that package's whole rule is that it draws and does not know what
// a service is.
//
// The namespace is a parameter rather than the engine it usually comes from, so
// that this can be read from a catalog alone: every optional part of a process —
// a schedule, a watch, a dependency, an environment — has to be checked for
// being absent, and none of those branches can be exercised through a running
// supervisor.
func boardInfo(cfg *svc.Config, namespace, name string) []tui.InfoLine {
	p := cfg.Process(name)
	if p == nil {
		return nil
	}
	port, source, _ := cfg.ResolvePort(name)
	portText := "unknown"
	switch {
	case p.Port == svc.PortNone:
		// A process that says so does not listen, which is a statement rather
		// than a gap: reporting it as unknown would be reporting the catalog's
		// most definite answer as a question.
		portText = "none (does not listen)"
	case port <= 0:
		portText = "unknown"
	case source == svc.PortSourceConfig:
		portText = fmt.Sprintf("%d (from %s)", port, p.Port)
	case source == svc.PortSourceDefault:
		portText = fmt.Sprintf("%d (the built-in default; nothing configured it)", port)
	}

	restart := p.Restart
	if restart == "" {
		restart = svc.RestartNo
	}
	if p.MaxRestarts > 0 {
		restart += fmt.Sprintf(", at most %d in a row", p.MaxRestarts)
	}

	lines := []tui.InfoLine{
		{Label: "描述", Value: cfg.Describe(name)},
		{Label: "二进制", Value: cfg.Short(cfg.BinPath(name))},
		{Label: "端口", Value: portText},
		{Label: "配置", Value: cfg.Short(cfg.ConfigPath(name))},
		{Label: "日志", Value: cfg.LogPath(namespace, name)},
		{Label: "重启策略", Value: restart},
		{Label: "分组", Value: strings.Join(p.Group, ", ")},
	}
	if len(p.DependsOn) > 0 {
		var waits []string
		for dep, edge := range p.DependsOn {
			cond := svc.CondStarted
			if edge != nil && edge.Condition != "" {
				cond = edge.Condition
			}
			waits = append(waits, dep+" ("+svc.ConditionName(cond)+")")
		}
		sort.Strings(waits)
		lines = append(lines, tui.InfoLine{Label: "等待", Value: strings.Join(waits, ", ")})
	}
	if p.Schedule != nil {
		when := p.Schedule.Cron
		if when == "" {
			when = "every " + p.Schedule.Interval
		}
		if p.Schedule.Timezone != "" {
			when += " (" + p.Schedule.Timezone + ")"
		}
		lines = append(lines, tui.InfoLine{Label: "计划", Value: when})
	}
	if p.Watch != nil && len(p.Watch.Paths) > 0 {
		lines = append(lines, tui.InfoLine{Label: "监听", Value: strings.Join(p.Watch.Paths, ", ")})
	}
	return lines
}

// boardGraph is the dependency pane's data: what each process waits for.
//
// The names are qualified the way the rows are, and so is every edge: an edge
// that pointed at a bare name would point at the other checkout's process when
// both have one, and the tree keys its fold state by name. The group is what
// gives each checkout its own section — the pane's heading for "these edges are
// a different graph".
func boardGraph(cfg *svc.Config, names []string, ns string, multi bool) []tui.GraphNode {
	graph, err := cfg.BuildGraph(names)
	if err != nil {
		// A selection whose graph cannot be built is one the supervisor already
		// refused to start; the pane says nothing rather than showing a shape
		// that is not the one running.
		return nil
	}
	group := ""
	if multi {
		group = ns
	}
	out := make([]tui.GraphNode, 0, len(names))
	for _, name := range graph.TopoOrder() {
		deps := graph.Dependencies(name)
		sort.Strings(deps)
		for i, d := range deps {
			deps[i] = qual(multi, ns, d)
		}
		out = append(out, tui.GraphNode{
			Name:  qual(multi, ns, name),
			Waits: deps,
			Group: group,
		})
	}
	return out
}

// boardSignals is the signals the dialog offers, in the order a person is most
// likely to want them rather than alphabetically: the graceful ones first.
func boardSignals() []string {
	return []string{
		"SIGTERM", "SIGINT", "SIGHUP", "SIGQUIT",
		"SIGUSR1", "SIGUSR2", "SIGCONT", "SIGSTOP", "SIGKILL",
	}
}

// toBoard turns an engine event into something the board shows, and reports
// whether it is one.
//
// State changes are not shown in the log pane: the board's rows already carry
// the state, and a log is for what the processes said rather than for what the
// supervisor concluded.
func toBoard(ev engine.Event) (tui.BoardMessage, bool) {
	switch ev.Kind {
	case engine.EventLog:
		if ev.Truncated {
			return tui.BoardMessage{Kind: "clear", Process: ev.Process}, true
		}
		return tui.BoardMessage{Kind: "log", Process: ev.Process, Line: ev.Line}, true
	case engine.EventNote:
		line := ev.Detail
		if line == "" {
			line = ev.Line
		}
		if ev.Process != "" {
			line = ev.Process + ": " + line
		}
		return tui.BoardMessage{Kind: "note", Line: line}, true
	default:
		return tui.BoardMessage{}, false
	}
}

// headless prints one line per event, for the runs that have no terminal to
// draw on: `--no-tui`, a pipe, or a CI job. stdout stays clean so that `-o json`
// can be piped into something else.
type headless struct {
	w     io.Writer
	width int
	// multi is whether this run spans checkouts, which is the same question the
	// board asks: a run of one prints the names it always printed.
	multi bool
	// paint colours the process column. It is the same gate the table uses, so
	// that a run whose output is captured gets no escapes in it.
	paint colorizer
}

// line prints one event.
//
// # Why a process's own output is here at all
//
// It is the only place a person running this without a terminal can see why a
// service did not come up. State changes say "Error"; the line the service wrote
// before it died says which file it could not open. Everything else in this
// command's output is the supervisor talking about the processes, and this one
// case is the processes talking.
//
// The lines are not coloured by severity, though the supervisor this borrows
// from does colour whole lines red for stderr: a process's output reaches the
// engine as one file, with nothing in it that says which stream a line came
// from. Colouring by a guess would be worse than not colouring.
func (h *headless) line(ev engine.Event) {
	stamp := ev.At.Format("15:04:05")
	name := h.paint.paint(nameColor(ev.Process), fmt.Sprintf("%-*s", h.width, ev.Process))
	switch ev.Kind {
	case engine.EventState:
		detail := ev.Detail
		if detail != "" {
			detail = "  " + detail
		}
		fmt.Fprintf(h.w, "[%s] %-*s %-11s%s\n", stamp, h.width, ev.Process, ev.To, detail)
	case engine.EventNote:
		fmt.Fprintf(h.w, "[%s] %-*s %s\n", stamp, h.width, ev.Process, ev.Detail)
	case engine.EventLog:
		if ev.Truncated {
			fmt.Fprintf(h.w, "[%s] %s --- output cleared ---\n", stamp, name)
			return
		}
		fmt.Fprintf(h.w, "[%s] %s %s\n", stamp, name, ev.Line)
	}
}

// fit sets the column width from the longest process name as this run shows it.
func (h *headless) fit(states []engine.ProcessState, ns string) {
	for _, s := range states {
		if n := len(qual(h.multi, ns, s.Name)); n > h.width {
			h.width = n
		}
	}
}

// logPalette is what a process's name is drawn in. Foreground colours only, and
// no red or green: those two are already how this command says failed and
// running, so a name in one of them would look like a verdict about the process
// rather than a way to tell two processes apart.
var logPalette = []color.Attribute{
	color.FgCyan, color.FgYellow, color.FgBlue, color.FgMagenta,
}

// nameColor picks a palette entry from the name itself, so that the same
// service is the same colour in every run and in everyone's terminal — a
// mapping kept in a table somewhere would have to be maintained, and one kept in
// memory would change between runs.
func nameColor(name string) color.Attribute {
	if name == "" {
		return noColour
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return logPalette[int(h.Sum32()%uint32(len(logPalette)))]
}
