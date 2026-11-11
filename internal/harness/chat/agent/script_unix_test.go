// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build unix

package agent

import (
	"os/exec"
	"strings"
	"testing"
)

func TestMaterializeScriptPassesThroughAnUnlinkedDescriptor(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}

	path, files, cleanup, err := materializeScript(`console.log("script-ok")`)
	if err != nil {
		t.Fatalf("materializeScript: %v", err)
	}
	defer cleanup()

	cmd := exec.Command("node", path)
	cmd.ExtraFiles = files
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v: %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "script-ok" {
		t.Fatalf("node output = %q", out)
	}
}
