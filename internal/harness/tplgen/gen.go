//go:build ignore

// gen builds the deterministic, plaintext template archive (assets.zip).
//
// Usage:
//
//	cd internal/harness/tplgen && go run gen.go
//
// or: go generate ./internal/harness/tplgen/...
//
// Walk rules intentionally match the previous statik/asset container so the
// generated file set is unchanged:
//   - directories themselves are not archived (they are implied by file paths);
//   - entries whose basename starts with "." are skipped, but dot-directories
//     are still descended (so .storybook/main.ts is kept);
//   - file symlinks are followed; their target's permission bits are recorded;
//   - the Go files at the template root (currently only tpl/embed.go) are
//     excluded so the adapter source never ships inside the archive.
//
// The output is byte-deterministic for a given Go toolchain: entries are sorted
// by name and every entry uses a fixed timestamp and normalized mode. Note that
// compress/flate output is not guaranteed to be stable across Go versions, so
// regenerate and verify with the toolchain recorded in go.mod.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxEntries    = 20000
	maxFileBytes  = 32 << 20
	maxTotalBytes = 128 << 20
)

type source struct {
	name string // forward-slash path relative to the template root, no leading "/"
	data []byte
	mode fs.FileMode // 0644 or 0755
}

func main() {
	tplRoot := flag.String("tpl", "../tpl", "template root directory")
	out := flag.String("out", "assets.zip", "archive output path")
	flag.Parse()

	sources, err := collect(*tplRoot)
	if err != nil {
		fatal(err)
	}
	if err := writeZip(*out, sources); err != nil {
		fatal(err)
	}

	var total int
	for _, src := range sources {
		total += len(src.data)
	}
	fmt.Fprintf(os.Stderr, "tplgen: wrote %s with %d files, %d bytes uncompressed\n", *out, len(sources), total)
}

func collect(root string) ([]source, error) {
	var (
		sources []source
		total   int64
		seen    = make(map[string]struct{})
	)

	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || strings.HasPrefix(info.Name(), ".") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		// Never embed the Go adapter that embeds this archive.
		if !strings.Contains(rel, "/") && strings.HasSuffix(rel, ".go") {
			return nil
		}
		if _, dup := seen[rel]; dup {
			return fmt.Errorf("duplicate archive path %q", rel)
		}
		seen[rel] = struct{}{}

		data, err := os.ReadFile(path) // follows file symlinks
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		if len(data) > maxFileBytes {
			return fmt.Errorf("%s: %d bytes exceeds per-file limit %d", rel, len(data), maxFileBytes)
		}
		total += int64(len(data))
		if total > maxTotalBytes {
			return fmt.Errorf("template tree exceeds %d bytes", maxTotalBytes)
		}
		if len(sources) >= maxEntries {
			return fmt.Errorf("template tree exceeds %d entries", maxEntries)
		}

		sources = append(sources, source{name: rel, data: data, mode: archiveMode(path, info)})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(sources, func(i, j int) bool { return sources[i].name < sources[j].name })
	return sources, nil
}

// archiveMode normalizes a template file to 0644 or 0755. Symlinks are resolved
// so their targets' permission bits are used (the old container recorded the
// symlink's own 0777, which made copied files executable for no reason).
func archiveMode(path string, lstat os.FileInfo) fs.FileMode {
	info := lstat
	if lstat.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(path)
		if err != nil {
			return 0o644
		}
		info = target
	}
	if info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return 0o755
	}
	return 0o644
}

func writeZip(out string, sources []source) error {
	tmp, err := os.CreateTemp(filepath.Dir(out), ".assets-*.zip")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	zw := zip.NewWriter(tmp)
	// A fixed timestamp keeps the archive byte-identical across checkouts.
	modified := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, src := range sources {
		header := &zip.FileHeader{
			Name:     src.name,
			Method:   zip.Deflate,
			Modified: modified,
		}
		header.SetMode(src.mode)

		w, err := zw.CreateHeader(header)
		if err != nil {
			cleanup()
			return err
		}
		if _, err := w.Write(src.data); err != nil {
			cleanup()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, out); err != nil {
		cleanup()
		return err
	}
	return nil
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "tplgen: %v\n", err)
	os.Exit(1)
}
