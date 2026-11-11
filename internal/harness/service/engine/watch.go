// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package engine

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"

	"code.feizaonet.com/ai/harness/internal/harness/service"
)

const (
	// watchTick is how often the watched files are looked at.
	watchTick = time.Second
	// defaultWatchSettle is how long a change has to stop changing before it
	// counts, when the catalog does not say.
	//
	// An editor saving a file is usually three events: a write, a rename and a
	// chmod. Restarting on the first one restarts against a half-written file,
	// and restarting on all three restarts three times.
	defaultWatchSettle = 500 * time.Millisecond
)

// flapWindow and flapThreshold bound how often a watch may restart a process
// before the watch is taken away from it.
//
// A process that builds into a directory it also watches restarts on its own
// output, and each restart writes the files that trigger the next one. No rule
// about cause can break that, because every restart really does produce a
// change; only the rate distinguishes a loop from a person saving quickly.
//
// They are variables rather than constants for one reason: a test of the
// suspension would otherwise take a minute, and a minute-long test is a test
// that gets deleted. Nothing writes them at run time.
var (
	flapWindow    = time.Minute
	flapThreshold = 10
)

// defaultIgnoreDirs are directory names that are never anybody's source. They are
// pruned while walking rather than filtered afterwards, which is what keeps a
// watch over a checkout as cheap as the source it contains — .git and
// node_modules are where the files are.
var defaultIgnoreDirs = []string{
	".git", ".hg", ".svn", ".idea", ".vscode",
	"node_modules", "vendor", "target", "dist", "build", "bin",
	".venv", "venv", "__pycache__", ".mypy_cache", ".pytest_cache",
	".next", ".nuxt", ".terraform", ".gradle", ".direnv", "result",
}

// defaultIgnoreFiles are base-name patterns dropped from every watch. Log files
// matter because a service's output is written into the checkout, and editor
// scratch files because they accompany every save.
var defaultIgnoreFiles = []string{
	"*.log", "*.log.gz", "*.swp", "*.swx", "*~", ".#*", "#*#", "4913",
	".DS_Store", "*.tmp",
}

// fileStamp is what "has this file changed" is decided on. Size as well as
// modification time, because a rewrite within the same second — which is what
// a script doing `cp` does — leaves the time alone.
type fileStamp struct {
	mod  int64
	size int64
}

// watcher reports when the files a process watches have changed.
//
// # Why this polls
//
// A filesystem notification is the obvious answer and the wrong one here. Every
// editor saves by writing a temporary file and renaming it, which invalidates
// the inode a subscription was made on; the directories have to be walked by
// hand on some platforms and not others; and a subscription that survives a
// file being replaced has to be re-established at exactly the moment the
// interesting change arrives. A poll of the paths themselves has none of those
// problems, and the cost is one stat per watched file per second.
//
// The walk is repeated rather than expanded once at startup, because a file that
// did not exist when the watch began is exactly the kind of file a watch over a
// source tree is for. Pruning the default ignore directories is what keeps that
// affordable.
//
// The package's log follower reached the same conclusion for the same reasons,
// and says so at more length.
type watcher struct {
	// patterns are the catalog's watch paths as absolute patterns. Each was
	// checked when the catalog was validated; parsing them again here is what
	// makes the watcher usable on its own.
	patterns []string
	// roots are the directories to walk: the part of each pattern before its
	// first wildcard.
	roots []string
	// ignore is the catalog's own ignore list, and defaults is whether the
	// built-in excludes apply as well.
	ignore   []string
	defaults bool
	// never is a list of absolute patterns that are excluded whatever else is
	// said: this process's own log file. Without it, a process whose log lives
	// inside a watched tree restarts every time it writes a line.
	never []string
	// settle is how long quiet has to last before a change counts.
	settle time.Duration
	// root is the checkout, which the ignore rules are relative to.
	root string

	last map[string]fileStamp
	// based is whether a first walk has recorded the state of the world. Until
	// it has, every file is new and none of them is a change: a watch that
	// restarted its process for the files that were already there would restart
	// everything the moment it started. Afterwards a file that appears is a
	// change like any other — which is the commonest way source changes at all,
	// a new file being the whole of what a person often does.
	based bool

	// pending is when a change was last noticed, and moved is what changed. The
	// settle delay is measured from pending, so a file that is still being
	// written keeps pushing it forward.
	pending time.Time
	moved   string
}

// newWatcher builds a watcher for a process's watch spec. ownLog is the file the
// supervisor writes that process's output to, which is never a change.
func newWatcher(w *service.WatchSpec, root, ownLog string) (*watcher, error) {
	if w == nil {
		return nil, nil
	}
	settle := defaultWatchSettle
	if w.DebounceSeconds > 0 {
		settle = time.Duration(w.DebounceSeconds * float64(time.Second))
	}

	watched := &watcher{
		ignore:   w.Ignore,
		defaults: !w.DisableDefaultExcludes,
		settle:   settle,
		root:     root,
		last:     map[string]fileStamp{},
	}
	seen := map[string]bool{}
	for _, p := range w.Paths {
		if !doublestar.ValidatePattern(p) {
			return nil, fmt.Errorf("%w: watch pattern %q is not a valid pattern",
				service.ErrBadCatalog, p)
		}
		absolute := p
		if !filepath.IsAbs(absolute) {
			absolute = filepath.Join(root, absolute)
		}
		watched.patterns = append(watched.patterns, absolute)
		if dir := patternRoot(absolute); !seen[dir] {
			seen[dir] = true
			watched.roots = append(watched.roots, dir)
		}
	}
	if ownLog != "" {
		// The rotated siblings too: a log that is truncated or rolled aside is
		// still this process's own output appearing in the tree.
		for _, suffix := range []string{"", "-*", "-*.gz"} {
			watched.never = append(watched.never, ownLog+suffix)
		}
	}
	return watched, nil
}

// patternRoot is the deepest directory a pattern can match under: everything
// before the first component that contains a wildcard.
func patternRoot(pattern string) string {
	dir := filepath.Dir(pattern)
	for {
		if !strings.ContainsAny(dir, "*?[{}") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}
		dir = parent
	}
}

// changed reports the first watched file that has changed and settled.
//
// Settled means it changed and then stopped: the caller is about to restart
// something, and restarting against a file an editor is still writing is a
// restart that will have to happen again.
func (w *watcher) changed(now time.Time) (string, bool) {
	for _, root := range w.roots {
		w.walk(root)
	}
	w.based = true

	if !w.pending.IsZero() && now.Sub(w.pending) >= w.settle {
		// Quiet for long enough. This is the pass that fires, and it is
		// deliberately not the pass that noticed the change: an editor saving a
		// file writes it, renames it and chmods it, and restarting against the
		// first of those restarts against a half-written file.
		w.pending = time.Time{}
		file := w.moved
		w.moved = ""
		return w.reason(file), true
	}
	return "", false
}

// walk stamps every watched file under dir, recording the newest change.
//
// A directory that cannot be read is skipped rather than reported: a watch is
// best-effort by nature, and a tree that is being rebuilt underneath us will
// have directories that vanish mid-walk. Running it twice reports nothing.
func (w *watcher) walk(dir string) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != dir && w.pruned(p) {
				return fs.SkipDir
			}
			return nil
		}
		if !w.watched(p) {
			return nil
		}
		st, serr := d.Info()
		if serr != nil {
			return nil
		}
		stamp := fileStamp{mod: st.ModTime().UnixNano(), size: st.Size()}
		prev, seen := w.last[p]
		w.last[p] = stamp
		// A file that is new counts, but only after the first walk: see `based`.
		if w.based && (!seen || prev != stamp) {
			w.moved = p
			w.pending = time.Now()
		}
		return nil
	})
}

// watched reports whether a file is one this watcher cares about.
func (w *watcher) watched(p string) bool {
	for _, pattern := range w.never {
		if ok, _ := doublestar.Match(pattern, p); ok {
			return false
		}
	}
	rel := w.rel(p)
	base := path.Base(rel)
	if w.defaults && matchAny(defaultIgnoreFiles, rel, base) {
		return false
	}
	if matchAny(w.ignore, rel, base) {
		return false
	}
	for _, pattern := range w.patterns {
		if ok, _ := doublestar.Match(pattern, p); ok {
			return true
		}
	}
	return false
}

// pruned reports whether a directory should not be descended into.
func (w *watcher) pruned(p string) bool {
	rel := w.rel(p)
	base := path.Base(rel)
	if w.defaults {
		for _, ignored := range defaultIgnoreDirs {
			if base == ignored {
				return true
			}
		}
	}
	// An ignore pattern that names a directory prunes it, so that
	// `ignore: ["vendor/**"]` does not have to walk vendor to find out.
	return matchAny(w.ignore, rel, base)
}

// rel is a path relative to the checkout, slash-separated, which is what the
// ignore rules are matched against.
func (w *watcher) rel(p string) string {
	rel, err := filepath.Rel(w.root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// reason is what a person is told changed: the path as it would be written in a
// catalog, when it is inside the checkout, and the absolute path otherwise.
func (w *watcher) reason(p string) string {
	rel := w.rel(p)
	if strings.HasPrefix(rel, "../") {
		return p
	}
	return rel
}

// matchAny applies the rule the watcher borrows from the supervisor it learned
// from: a pattern containing a slash is matched against the checkout-relative
// path, and one without against the base name.
//
// The rule exists to avoid the trap where `ignore: ["*_test.go"]` silently fails
// below the top level, and where `ignore: ["docs/*.md"]` silently matches
// nothing.
func matchAny(patterns []string, rel, base string) bool {
	for _, pattern := range patterns {
		target := base
		if strings.Contains(pattern, "/") {
			target = rel
		}
		if ok, err := doublestar.Match(pattern, target); err == nil && ok {
			return true
		}
	}
	return false
}

// flapDetector decides when a watch has restarted a process so often that it is
// almost certainly restarting it on its own output.
//
// It belongs to one process's watch goroutine and holds no lock: the goroutine
// that calls it is the only one that ever does.
type flapDetector struct {
	seen map[string][]time.Time
}

func newFlapDetector() *flapDetector {
	return &flapDetector{seen: map[string][]time.Time{}}
}

// record notes a restart and reports whether the process is now flapping.
func (f *flapDetector) record(name string, at time.Time) bool {
	cutoff := at.Add(-flapWindow)
	kept := f.seen[name][:0]
	for _, when := range f.seen[name] {
		if when.After(cutoff) {
			kept = append(kept, when)
		}
	}
	kept = append(kept, at)
	f.seen[name] = kept
	return len(kept) >= flapThreshold
}

// forget clears a process's history, so that a watch resumed afterwards starts
// from nothing rather than from the restarts that suspended it.
func (f *flapDetector) forget(name string) { delete(f.seen, name) }
