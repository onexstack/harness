// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

// this file contains factories with no other dependencies

package util

import (
	"sync"

	"k8s.io/klog/v2"

	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

type factoryImpl struct {
	opts *clioptions.Options

	// The OneX session, resolved on first use rather than at construction.
	//
	// Lazily because resolving it installs a credential transport on
	// http.DefaultTransport for the rest of the process, and doing that during
	// command construction would put it in place before the flags are parsed —
	// when an access key passed on the command line is still unread.
	sessionOnce sync.Once
	session     *Session
}

var _ Factory = (*factoryImpl)(nil)

func NewFactory(opts *clioptions.Options) Factory {
	if opts == nil {
		klog.Fatal("attempt to instantiate client_access_factory with nil clientGetter")
	}

	return &factoryImpl{opts: opts}
}

func (f *factoryImpl) GetOptions() *clioptions.Options {
	return f.opts
}

func (f *factoryImpl) Session() *Session {
	f.sessionOnce.Do(func() {
		f.session = NewSession(f.opts)
	})
	return f.session
}
