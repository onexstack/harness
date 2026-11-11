// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build release

package securemem

import "testing"

func TestReleaseBuildIsEnabled(t *testing.T) {
	if !Enabled {
		t.Fatal("Enabled must be true with -tags release")
	}
}
