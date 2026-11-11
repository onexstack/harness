// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package asset_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

// TestDumpTemplateFS writes a stable inventory of the embedded template
// filesystem when HARNESS_FSDUMP names an output file. It lives here, not in
// the tpl package, so the test file itself is not embedded in the container.
func TestDumpTemplateFS(t *testing.T) {
	out := os.Getenv("HARNESS_FSDUMP")
	if out == "" {
		t.Skip("set HARNESS_FSDUMP to an output path")
	}

	file, err := os.Create(out)
	if err != nil {
		t.Fatalf("create %s: %v", out, err)
	}
	defer file.Close()

	err = fs.WalkDir(tpl.FS, "/", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			_, err := fmt.Fprintf(file, "D\t%s\n", path)
			return err
		}
		data, err := fs.ReadFile(tpl.FS, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(file, "F\t%s\t%o\t%d\t%x\n", path, info.Mode(), len(data), sha256.Sum256(data))
		return err
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}
