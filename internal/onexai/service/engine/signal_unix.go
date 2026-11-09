// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package engine

import (
	"fmt"
	"sort"
	"strings"
	"syscall"
)

// signals is every signal this can be asked for by name.
//
// It is a table rather than a switch so that the names can be listed back to
// somebody who asked for one that is not there. The set is the useful half of
// what a service might want to be sent: the ones a program handles (HUP, USR1,
// USR2, TERM, INT, QUIT), the ones that end it (KILL, ABRT), and the two that
// suspend and resume it (STOP, CONT).
var signals = map[string]syscall.Signal{
	"SIGHUP":  syscall.SIGHUP,
	"SIGINT":  syscall.SIGINT,
	"SIGQUIT": syscall.SIGQUIT,
	"SIGKILL": syscall.SIGKILL,
	"SIGTERM": syscall.SIGTERM,
	"SIGUSR1": syscall.SIGUSR1,
	"SIGUSR2": syscall.SIGUSR2,
	"SIGSTOP": syscall.SIGSTOP,
	"SIGCONT": syscall.SIGCONT,
	"SIGABRT": syscall.SIGABRT,
	"SIGPIPE": syscall.SIGPIPE,
}

// NamedSignal turns a signal's name into the signal, or says which names there
// are.
//
// # Why this is strict where a catalog is not
//
// A catalog writing `signal: SIGUSR1` with a typo gets SIGTERM, which is the
// polite thing to do with a name somebody is about to read on the next line of
// the file they wrote. A name that arrives over a wire has no such reader: the
// caller is a program, it asked for something, and answering it with a different
// signal it did not choose is the kind of helpful that kills a process.
func NamedSignal(name string) (syscall.Signal, error) {
	if s, ok := signals[name]; ok {
		return s, nil
	}
	names := make([]string, 0, len(signals))
	for n := range signals {
		names = append(names, n)
	}
	sort.Strings(names)
	return 0, fmt.Errorf("%q is not a signal this can send (names: %s)",
		name, strings.Join(names, " "))
}

// sigOf turns a signal's name into the signal, for a catalog.
//
// The set is the one above, and anything else is SIGTERM: a name that reached
// here without being validated is better answered with the polite signal than
// with a signal nobody chose.
func sigOf(name string) syscall.Signal {
	if s, ok := signals[name]; ok {
		return s
	}
	return syscall.SIGTERM
}

// sigKill is the signal that cannot be refused.
func sigKill() syscall.Signal { return syscall.SIGKILL }

// sigStop and sigCont are how a process is paused and resumed: the kernel stops
// scheduling it, and everything it holds stays where it is.
func sigStop() syscall.Signal { return syscall.SIGSTOP }
func sigCont() syscall.Signal { return syscall.SIGCONT }
