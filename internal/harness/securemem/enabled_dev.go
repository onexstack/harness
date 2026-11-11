// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !release

package securemem

// Enabled reports whether runtime protection is compiled in. Development
// builds keep it off so tests and local debugging are unaffected.
const Enabled = false
