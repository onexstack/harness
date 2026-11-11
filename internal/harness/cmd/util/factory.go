// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package util

import clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"

type Factory interface {
	GetOptions() *clioptions.Options
	// Session returns the CLI's connection to the OneX platform, resolving it
	// from the options on first use. It is never nil, and it is never an error:
	// a machine with nothing configured gets the anonymous session, and the
	// command that needed a credential reports that itself.
	Session() *Session
}
