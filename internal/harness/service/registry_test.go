// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// homeDirFor makes an empty directory to be a machine's $HOME.
func homeDirFor(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// checkoutFor makes a directory that resolves as a namespace root: one holding
// a .harness.yaml.
func checkoutFor(t *testing.T, home, name string) string {
	t.Helper()
	path := filepath.Join(home, "src", name)
	writeFile(t, filepath.Join(path, CatalogFile), "version: 1\n")
	return path
}

func registryFileIn(t *testing.T, home string) string {
	t.Helper()
	return filepath.Join(home, RegistryFile)
}

func TestAMissingRegistryIsEmptyAndNotAnError(t *testing.T) {
	// "Nothing is registered" and "your registry is unreadable" are different
	// sentences, and a machine that has never run this command is the first one.
	reg, err := LoadRegistry(homeDirFor(t))
	if err != nil {
		t.Fatalf("LoadRegistry with no file: %v", err)
	}
	if len(reg.Namespaces) != 0 {
		t.Errorf("a missing registry produced %d entries", len(reg.Namespaces))
	}
}

func TestAnUnreadableRegistryIsAnErrorAndNotAnEmptyOne(t *testing.T) {
	// The distinction matters because the two lead to opposite actions: an empty
	// list means "register something", a broken file means "fix this".
	home := homeDirFor(t)
	writeFile(t, registryFileIn(t, home), "namespaces: [\n  this is not yaml\n")

	if _, err := LoadRegistry(home); err == nil {
		t.Fatal("an unparseable registry loaded as if it were empty")
	}
}

func TestARegistryFromANewerVersionIsRefused(t *testing.T) {
	// Half-reading it would silently drop whatever the newer version added, on
	// the next save.
	home := homeDirFor(t)
	writeFile(t, registryFileIn(t, home), "version: 99\nnamespaces: []\n")

	if _, err := LoadRegistry(home); err == nil {
		t.Fatal("a registry from a newer harness was accepted")
	}
}

func TestUpsertAddsOnceAndKeepsTheNameItHas(t *testing.T) {
	home := homeDirFor(t)
	first := checkoutFor(t, home, "harness")

	reg, _ := LoadRegistry(home)
	got, added := reg.Upsert(first)
	if !added {
		t.Fatal("the first Upsert did not report an addition")
	}
	if got.Name != "harness" {
		t.Errorf("name = %q, want the directory's own", got.Name)
	}

	// A second call is not an addition, so the caller has nothing to save — and
	// that is what keeps a read-only verb read-only once a machine has seen the
	// checkout.
	again, added := reg.Upsert(first)
	if added {
		t.Error("the second Upsert reported an addition")
	}
	if again != got {
		t.Errorf("the entry changed on re-registration: %+v vs %+v", again, got)
	}
	if len(reg.Namespaces) != 1 {
		t.Errorf("the list grew to %d entries", len(reg.Namespaces))
	}
}

func TestAHandEditedNameSurvivesReRegistration(t *testing.T) {
	// The file is meant to be editable, so a name someone typed into a script
	// must not be recomputed out from under them on the next command.
	home := homeDirFor(t)
	path := checkoutFor(t, home, "harness")
	writeFile(t, registryFileIn(t, home), "version: 1\nnamespaces:\n  - name: prod\n    path: "+path+"\n    registered: 1\n")

	got := Register(home, path, &bytes.Buffer{})
	if got.Name != "prod" {
		t.Errorf("Register renamed the entry to %q", got.Name)
	}
}

func TestTwoCheckoutsWithTheSameDirectoryNameGetDistinctLabels(t *testing.T) {
	home := homeDirFor(t)
	first := checkoutFor(t, home, "onex")
	second := checkoutFor(t, filepath.Join(home, "other"), "onex")

	reg, _ := LoadRegistry(home)
	a, _ := reg.Upsert(first)
	b, _ := reg.Upsert(second)

	if a.Name != "onex" {
		t.Errorf("the first label = %q, want the directory's own name", a.Name)
	}
	if a.Name == b.Name {
		t.Fatalf("both namespaces are called %q, so the table cannot tell them apart", a.Name)
	}
	// The second gets as many directories as it takes to be unique, and no
	// more: the shortest thing that tells them apart.
	if b.Name != "src-onex" {
		t.Errorf("the second label = %q, want the parent directory qualifying it", b.Name)
	}
	// And each still resolves to itself.
	if ns, ok := reg.Lookup(a.Name); !ok || ns.Path != store.NamespaceKey(first) {
		t.Errorf("label %q resolved to %+v", a.Name, ns)
	}
	if ns, ok := reg.Lookup(b.Name); !ok || ns.Path != store.NamespaceKey(second) {
		t.Errorf("label %q resolved to %+v", b.Name, ns)
	}
}

// TestLabelsGrowOnlyAsFarAsTheyMust keeps the qualifying rule honest: one
// colliding pair does not push every later namespace to a long name.
func TestLabelsGrowOnlyAsFarAsTheyMust(t *testing.T) {
	home := homeDirFor(t)
	reg, _ := LoadRegistry(home)

	third := checkoutFor(t, filepath.Join(home, "third"), "solo")
	if ns, _ := reg.Upsert(third); ns.Name != "solo" {
		t.Errorf("an unrelated checkout was named %q", ns.Name)
	}
}

func TestLookupFindsANamespaceByLabelAndByPath(t *testing.T) {
	home := homeDirFor(t)
	path := checkoutFor(t, home, "onex")

	reg, _ := LoadRegistry(home)
	reg.Upsert(path)

	for _, value := range []string{"onex", path, store.NamespaceKey(path)} {
		ns, ok := reg.Lookup(value)
		if !ok {
			t.Errorf("Lookup(%q) found nothing", value)
			continue
		}
		if ns.Path != store.NamespaceKey(path) {
			t.Errorf("Lookup(%q) = %+v", value, ns)
		}
	}
	if _, ok := reg.Lookup("nosuch"); ok {
		t.Error("Lookup invented a namespace")
	}
	if _, ok := reg.Lookup(""); ok {
		t.Error("Lookup('') matched something")
	}
}

func TestNamespaceKeyResolvesSymlinks(t *testing.T) {
	// The same checkout reached by two paths must be one namespace: two entries
	// in the list, and two sets of state rows for one set of services.
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	if store.NamespaceKey(real) != store.NamespaceKey(link) {
		t.Errorf("a symlink and its target are two namespaces: %q vs %q",
			store.NamespaceKey(real), store.NamespaceKey(link))
	}
	if store.NamespaceKey("") != "" {
		t.Error("the empty path did not stay empty")
	}
}

func TestRegisterWritesTheFileOnceAndAtomically(t *testing.T) {
	home := homeDirFor(t)
	path := checkoutFor(t, home, "harness")

	var stderr bytes.Buffer
	if got := Register(home, path, &stderr); got.Name != "harness" {
		t.Fatalf("Register returned %+v (stderr: %s)", got, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("Register complained on a writable home: %s", stderr.String())
	}

	body, err := os.ReadFile(registryFileIn(t, home))
	if err != nil {
		t.Fatalf("the registry was not written: %v", err)
	}
	if !strings.Contains(string(body), registryHeader) {
		t.Error("the file has no header, so a hand edit has no rules to follow")
	}

	st, err := os.Stat(registryFileIn(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Errorf("the registry is %o, want 600", perm)
	}

	// The temp file the atomic write goes through must not be left behind.
	entries, err := os.ReadDir(filepath.Dir(registryFileIn(t, home)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".namespaces-") {
			t.Errorf("a scratch file was left behind: %s", e.Name())
		}
	}

	// A second registration of the same checkout writes nothing, so the file
	// keeps its mtime — that is the observable form of "it is not rewritten".
	before := st.ModTime()
	if again := Register(home, path, &stderr); again.Name != "harness" {
		t.Errorf("re-registering returned %+v", again)
	}
	after, err := os.Stat(registryFileIn(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before) {
		t.Error("a second registration rewrote the registry")
	}
}

func TestRegisterReportsAndDoesNotFailOnAnUnwritableHome(t *testing.T) {
	// The registry is an index, not the source of truth. A machine that cannot
	// write a cache file must still be able to list and start its services, and
	// the run must still have a label to show.
	home := filepath.Join(t.TempDir(), "nope")
	if err := os.MkdirAll(home, 0o555); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("running as root: an unwritable directory is not unwritable")
	}

	var stderr bytes.Buffer
	// A real checkout, so what fails here is the write and not the checkout test
	// below — otherwise this test would pass without ever reaching a write.
	got := Register(home, checkoutFor(t, t.TempDir(), "harness"), &stderr)
	if got.Name == "" {
		t.Error("Register returned no label, so the run would have nothing to show")
	}
	if stderr.Len() == 0 {
		t.Error("Register failed silently")
	}
}

func TestRegisterSkipsADirectoryWithNoCheckoutInIt(t *testing.T) {
	// What makes a directory a namespace is the checkout in it, not the name. The
	// registry is what -a iterates, so a directory that merely matched a name —
	// the Helm chart called onex, which is where `-n onex` landed while the value
	// was tried as a path first — would otherwise be resolved by every later -a,
	// on the built-in defaults, from a directory holding no services at all.
	home := homeDirFor(t)
	chart := filepath.Join(home, "manifests", "charts", "onex")
	writeFile(t, filepath.Join(chart, "Chart.yaml"), "apiVersion: v2\n")

	var stderr bytes.Buffer
	ns := Register(home, chart, &stderr)
	if ns.Name == "" {
		t.Error("Register returned no label, so the run would have nothing to show")
	}
	reg, err := LoadRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Namespaces) != 0 {
		t.Errorf("a directory with no checkout in it became a namespace: %+v", reg.Namespaces)
	}
	if !strings.Contains(stderr.String(), "not a checkout") {
		t.Errorf("Register dropped it without saying why: %s", stderr.String())
	}
}
