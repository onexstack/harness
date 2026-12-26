// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package util

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
	"code.feizaonet.com/ai/harness/internal/harness/store"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// Session is the CLI's connection to OneX: which gateway, which credential, and
// where tokens are cached.
//
// # Why this is one object rather than four parameters
//
// Every command that talks to the platform needs the same four things resolved
// the same way, and each of them has an "absent" state that is legitimate — a CLI
// that has never logged in, on a machine with no OneX address — so resolving them
// at each call site would mean each call site getting one of those states wrong.
// Here the resolution happens once and the states are named fields.
//
// # The transport is installed by resolution, not after it
//
// Building a Session replaces http.DefaultTransport so that every HTTP call the
// command makes — including ones inside libraries and code written later —
// carries the credential. That is deliberate and it is the reason a command
// cannot forget to authenticate. See auth.InstallAuthenticated.
type Session struct {
	Options *clioptions.Options

	// Store is the local token cache. It is nil when the database could not be
	// opened, which is not fatal: a command can work with a credential it
	// obtained in this process, and refusing to run over an unwritable cache
	// would make a read-only home directory an authentication failure.
	Store *store.Store

	// Gateway is nil when no address is configured. Commands that need it say so
	// when they use it; commands that do not — `auth status` — work offline.
	Gateway *auth.Gateway

	// Cred is never nil. With nothing configured it is the anonymous credential,
	// which is what lets the local-only commands run on a machine that has never
	// heard of OneX.
	Cred auth.Credential

	// CredErr records a credential that was configured but could not be built —
	// a half-supplied key pair, an unreadable key file. It is held rather than
	// returned because most commands do not need a credential, and failing them
	// all over a mistake in configuration they do not use would be worse than
	// failing the one command that does.
	CredErr error
}

// NewSession resolves the options into a usable connection and installs the
// credential transport for the rest of the process.
func NewSession(opts *clioptions.Options) *Session {
	s := &Session{Options: opts}

	// Best effort. An unavailable cache costs one extra exchange or login; it
	// does not stop a command.
	if path, err := store.DefaultPath(); err == nil {
		if st, err := store.Open(path); err == nil {
			s.Store = st
		}
	}

	var cache auth.TokenStore
	if s.Store != nil {
		cache = s.Store
	}

	// The address has a default, so a gateway exists for every run. A rejected
	// address (a missing scheme, a query string) leaves Gateway nil and is
	// recorded as the credential error, because every command that reports the
	// second would otherwise send the reader to look at an address they set.
	if addr := opts.GatewayOptions.Addr; addr != "" {
		gw, err := auth.NewGateway(auth.GatewayOptions{
			Base:                  addr,
			InsecureSkipTLSVerify: opts.GatewayOptions.Insecure,
			CAFile:                opts.GatewayOptions.CAFile,
			Timeout:               opts.GatewayOptions.Timeout,
		})
		if err != nil {
			s.CredErr = err
			s.Cred = auth.NewAnonymous()
			return s
		}
		s.Gateway = gw
	}

	// Configuration this CLI no longer accepts is reported before anything is
	// resolved: silently ignoring it would authenticate as nobody.
	if err := RemovedCredentialError(); err != nil {
		s.CredErr = err
		s.Cred = auth.NewAnonymous()
		return s
	}

	cred, err := auth.Resolve(resolveOptions(opts, s.Gateway, cache))
	if err != nil {
		// A configured-but-broken credential is remembered, and the anonymous
		// credential stands in so that the local-only commands still run.
		s.CredErr = err
		s.Cred = auth.NewAnonymous()
		return s
	}
	s.Cred = cred

	// Best effort: a transport that cannot be built leaves the process
	// unauthenticated, which onex.Client reports per call rather than here.
	if s.Gateway != nil {
		_, _ = auth.InstallAuthenticated(s.Gateway, cred)
	}
	return s
}

// resolveOptions maps the CLI's flag values onto the credential resolver.
func resolveOptions(opts *clioptions.Options, gw *auth.Gateway, cache auth.TokenStore) auth.ResolveOptions {
	user := opts.UserOptions
	if user == nil {
		user = &clioptions.UserOptions{}
	}
	return auth.ResolveOptions{
		Gateway:   gw,
		AccessKey: user.AccessKey,
		SecretKey: user.SecretKey,
		Label:     user.Label,
		Store:     cache,
	}
}

// Client returns a OneX client, or an error naming what is missing.
//
// # Why the configuration error is reported before "no gateway"
//
// A gateway that was configured but rejected — a missing scheme, a query string
// — leaves Gateway nil, exactly like a deployment that configured nothing at
// all. Reporting the second when the first is true sends the reader to look at
// an address they have already set, so the recorded cause wins.
func (s *Session) Client() (*onex.Client, error) {
	if s.CredErr != nil {
		return nil, s.CredErr
	}
	if s.Gateway == nil {
		return nil, fmt.Errorf("未配置 OneX 网关地址：请设置 HARNESS_GATEWAY_ADDRESS 或 --gateway.address")
	}
	return onex.New(s.Gateway, s.Cred)
}

// CredentialOrError returns the credential, or the configuration error that
// stopped one being built.
//
// Commands that must have a credential call this rather than reading Cred, so
// that a misspelled key is reported where it matters instead of surfacing as an
// anonymous 401.
func (s *Session) CredentialOrError() (auth.Credential, error) {
	if s.CredErr != nil {
		return nil, s.CredErr
	}
	return s.Cred, nil
}

// RequireCredential returns a credential the platform will accept, or the reason
// there is none.
//
// The order is the whole point: a configuration error is reported before "not
// logged in". Both end in an anonymous Cred, so a caller that tested only the
// mode would tell somebody who passed --user.access-key that they had not passed
// it — and the actual cause (a rejected gateway, a half-supplied pair, an
// unreadable key) would never be printed.
func (s *Session) RequireCredential() (auth.Credential, error) {
	cred, err := s.CredentialOrError()
	if err != nil {
		return nil, err
	}
	if cred.Mode() == auth.ModeAnonymous {
		return nil, auth.ErrLoginRequired
	}
	return cred, nil
}

// Close releases the local database.
func (s *Session) Close() {
	if s.Store != nil {
		_ = s.Store.Close()
	}
}

// Login runs one credential acquisition, for `harness auth login`.
//
// It reports the token so the command can print what kind of identity was
// established — which is the question a user who just configured an access key
// actually has.
func (s *Session) Login(ctx context.Context) (auth.Token, error) {
	cred, err := s.RequireCredential()
	if err != nil {
		return auth.Token{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, auth.DefaultTimeout)
	defer cancel()

	return cred.Token(ctx)
}

// Logout clears the local cache.
//
// There is no server-side call: a machine token is short-lived and the access
// key that bought it lives in the console, so the only thing this process can
// disown is the cached token. `--purge-key` goes one step further and deletes
// the client key, which is what makes the console's binding list change.
func (s *Session) Logout() error {
	if s.Store != nil && s.Gateway != nil {
		_ = s.Store.DeleteToken(auth.MachineRealm(s.Gateway))
	}
	s.Cred.Invalidate()
	return nil
}

// RemovedCredentialError reports credential configuration this CLI no longer
// accepts, instead of letting it resolve to anonymous.
//
// # Why this exists when the flags are gone
//
// An unknown flag is refused by cobra, but an environment variable or a YAML key
// is not: viper would simply have nowhere to put it. The command would then run
// anonymous and fail as a 401 from a correctly-configured deployment — the
// failure direction this whole package exists to avoid.
func RemovedCredentialError() error {
	removed := []struct {
		env    string
		key    string
		reason string
	}{
		{"HARNESS_USER_TOKEN", "user.token", "静态令牌认证已移除"},
		{"HARNESS_USER_USERNAME", "user.username", "用户名/密码认证已移除"},
		{"HARNESS_USER_PASSWORD", "user.password", "用户名/密码认证已移除"},
		{"HARNESS_USER_SECRET_ID", "user.secret-id", "已更名为 access-key"},
		{"HARNESS_USER_CLIENT_CERTIFICATE", "user.client-certificate", "客户端证书认证未实现，已移除"},
		{"HARNESS_USER_CLIENT_KEY", "user.client-key", "客户端证书认证未实现，已移除"},
	}

	var found []string
	for _, r := range removed {
		// harness:ignore code-quality-r04: presence check for a deprecated env var
		if strings.TrimSpace(os.Getenv(r.env)) != "" {
			found = append(found, r.env+"（"+r.reason+"）")
			continue
		}
		// harness:ignore code-quality-r04: presence check for a deprecated config key
		if strings.TrimSpace(viper.GetString(r.key)) != "" {
			found = append(found, "配置项 "+r.key+"（"+r.reason+"）")
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf(
		"检测到已移除的 OneX 凭据配置：%s。\n"+
			"OneX 平台认证现在只支持 AK/SK：请使用 --user.access-key 与 --user.secret-key"+
			"（或 HARNESS_USER_ACCESS_KEY / HARNESS_USER_SECRET_KEY）",
		strings.Join(found, "；"))
}

// Now is the clock the CLI reports with. It is a variable so a test can freeze
// it; nothing in the CLI sets it.
var Now = time.Now
