// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// RegistryFile is the machine's list of namespaces, relative to $HOME.
//
// # Why a file and not a table in harness.db
//
// The database holds credentials and is allowed to be unavailable — the CLI's
// session leaves its Store nil when it cannot open one. A machine whose
// credential cache is broken must still be able to run `harness compose -a list`,
// and the two facts have nothing to do with each other. A file also has the
// property a table does not: it is text a person can read and correct, which is
// the recovery path for a checkout this command has never seen.
const RegistryFile = ".harness/namespaces.yaml"

// RegistryVersion is the schema this build writes and understands. A file
// claiming a newer one is refused rather than half-read: the fields it added
// are exactly the ones this build would silently drop on the next save.
const RegistryVersion = 1

// Namespace is one registered scope: a catalog root, and the handle it is shown
// and disambiguated by.
type Namespace struct {
	// Name is the label — what the NAMESPACE column shows, what the
	// ambiguity error tells the user to pass to --namespace. It is assigned once,
	// when the namespace is first registered, and then left alone: a name is a
	// thing the user may have typed into a script. It is not derived from the
	// path on every read, which would make it depend on registration order.
	Name string `yaml:"name"`
	// Path is the catalog root, absolute and symlink-free (see NamespaceKey).
	// It is the namespace's identity; Name is only how it is addressed.
	Path string `yaml:"path"`
	// Registered is when a command first resolved this namespace. It is written
	// once, at that moment, and never updated: a registered entry is not written
	// to again, which is what keeps `harness compose list` from touching the file at
	// all on a machine that has already seen the checkout.
	Registered int64 `yaml:"registered"`
}

// SamePath reports whether p is the directory this namespace names.
//
// Both sides go through the symlink-free form the entry was stored in, so /var
// and /private/var — one directory on macOS — are one path here too. It is how a
// caller asks "is this the directory that answered, or a different one with the
// same name" without knowing how identity is spelled.
func (n Namespace) SamePath(p string) bool {
	return n.Path != "" && n.Path == store.NamespaceKey(p)
}

// Registry is the machine's namespace list, in registration order.
type Registry struct {
	Version    int         `yaml:"version"`
	Namespaces []Namespace `yaml:"namespaces"`
}

// registryHeader is written above the file's content. The file is meant to be
// hand-editable — that is most of the reason it is a file — and the two rules
// that a hand edit can break are the two worth stating where the edit happens.
const registryHeader = `# Namespaces known to harness, written by ` + "`harness compose`" + `.
#
# Editing this file by hand is supported. Two rules: a name must be unique, and
# a path must be the root of a directory holding a .harness.yaml (or of the onex
# checkout itself). An entry whose directory is gone is skipped, with a warning,
# by the commands that read the whole list.
`

func registryPath(home string) string {
	if home == "" {
		home = homeDir()
	}
	return filepath.Join(home, RegistryFile)
}

// LoadRegistry reads the machine's namespace list.
//
// A missing file is an empty registry — a machine that has never run this
// command has registered nothing, and saying so is not an error. A file that
// will not parse is an error and not an empty registry: "nothing is registered"
// and "your registry is unreadable" are different sentences, and only one of
// them would be true.
func LoadRegistry(home string) (*Registry, error) {
	path := registryPath(home)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Registry{Version: RegistryVersion}, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	var reg Registry
	if err := yaml.Unmarshal(b, &reg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if reg.Version > RegistryVersion {
		return nil, fmt.Errorf("%s was written by a newer harness (version %d, this one understands %d)",
			path, reg.Version, RegistryVersion)
	}

	// Every path is put through NamespaceKey on the way in, so that
	// Namespace.Path means one thing everywhere it is read rather than being
	// normalised only when this build happened to write it. It is what makes a
	// path someone typed into the file by hand — in the /var form macOS gives
	// for a directory whose real name is /private/var — the same namespace as
	// the one a command registered.
	for i := range reg.Namespaces {
		reg.Namespaces[i].Path = store.NamespaceKey(reg.Namespaces[i].Path)
	}
	return &reg, nil
}

// Save writes the registry, replacing the file atomically.
//
// # The race this accepts
//
// Two commands running at once each read the list, add to their copy and write
// it back, so one of the two additions can be lost. The temp-file-and-rename
// keeps that from ever producing a half-written file, and the loss is bounded:
// the next command in that namespace registers it again. A lock would buy
// nothing a person would notice.
func (r *Registry) Save(home string) error {
	path := registryPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	body, err := yaml.Marshal(r)
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".namespaces-*.yaml")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }() // no-op once the rename has happened

	if _, err := tmp.WriteString(registryHeader); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	// Close before renaming: on a filesystem that would not have flushed the
	// buffer, the rename could publish a file that is still short.
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// Upsert registers path and returns the entry it is known by, plus whether this
// call added it. An entry that is already there is returned untouched — it keeps
// the name it has, and nothing about it is rewritten.
//
// The "added" answer is what lets the caller decide whether there is anything to
// save. A command that finds the checkout already registered writes no file,
// which is what makes `harness compose list` read-only on every machine that has run
// it before.
func (r *Registry) Upsert(path string) (ns Namespace, added bool) {
	key := store.NamespaceKey(path)
	for i := range r.Namespaces {
		if r.Namespaces[i].Path == key {
			return r.Namespaces[i], false
		}
	}

	ns = Namespace{Name: r.freeName(key), Path: key, Registered: time.Now().Unix()}
	r.Namespaces = append(r.Namespaces, ns)
	return ns, true
}

// freeName picks the label a new entry is shown by.
//
// The directory's own name is what a person calls it, so that is the first
// choice. When another path already answers to it — two checkouts both called
// `harness` somewhere on the disk — directories are added to the front until the
// name is free, which keeps the label as short as it can be while still being
// enough to tell the two apart (`zcloud-harness`, not a ninety-character path).
// The whole path is the last candidate, and it is unique by construction.
//
// The result is stored, not recomputed. Deriving it from the path on every read
// would make a name depend on which namespace happened to be registered first,
// and a name may already be written down in a script.
func (r *Registry) freeName(path string) string {
	var parts []string
	for dir := path; ; {
		parts = append([]string{filepath.Base(dir)}, parts...)
		if candidate := strings.Join(parts, "-"); r.nameIsFree(candidate, path) {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Every directory on the path is used up. The path itself is
			// unique, so returning it cannot be wrong — only ugly.
			return path
		}
		dir = parent
	}
}

// nameIsFree reports whether a name can be used for path. A name held by the
// same path is free: re-registering a namespace is not a collision with itself.
func (r *Registry) nameIsFree(name, path string) bool {
	for _, ns := range r.Namespaces {
		if ns.Name == name && ns.Path != path {
			return false
		}
	}
	return true
}

// Lookup finds a namespace by its label or by its path.
//
// It is what makes `--namespace <name>` work, and that is what makes the ambiguity
// error actionable: the message can name the label to type instead of a
// ninety-character path, which is the thing this feature exists to stop
// requiring.
func (r *Registry) Lookup(value string) (Namespace, bool) {
	if value == "" {
		return Namespace{}, false
	}
	key := store.NamespaceKey(value)
	for _, ns := range r.Namespaces {
		if ns.Name == value || ns.Path == value || ns.Path == key {
			return ns, true
		}
	}
	return Namespace{}, false
}

// Register adds path to the machine's registry and returns the entry it is
// known by, whether or not the write succeeded.
//
// A path that is already registered is not written at all, so this is a read of
// one small file on every command and a write exactly once per checkout — which
// is what lets a read-only verb call it without becoming a write.
//
// A path with no checkout in it is not registered at all. The registry is what -a
// iterates, so a directory that only shares a name with a checkout — `-n onex`
// landing on the Helm chart called onex — would otherwise be resolved by every
// later -a, on the built-in defaults, against a directory that holds no services.
// The entry is reported and dropped rather than saved, which is the same bargain
// the failed write below makes.
//
// It reports and does not fail, for the same reason the state store is allowed
// to be unavailable: a machine that cannot write a cache file must still be able
// to list and start its services. The returned Namespace is always usable — the
// name is decided in memory before anything is written — so a failed write
// costs the entry, not the run.
func Register(home, path string, stderr io.Writer) Namespace {
	reg, err := LoadRegistry(home)
	if err != nil {
		warnf(stderr, "%v; not recording this namespace", err)
		reg = &Registry{Version: RegistryVersion}
	}

	ns, added := reg.Upsert(path)
	if !added {
		return ns
	}
	if !hasCheckoutMarkers(ns.Path) {
		warnf(stderr, "%s is not a checkout (%s is missing); not recording it as a namespace",
			ns.Path, CatalogFile)
		return ns
	}
	if err := reg.Save(home); err != nil {
		warnf(stderr, "%v; this namespace is not recorded, so -a will not see it", err)
	}
	return ns
}
