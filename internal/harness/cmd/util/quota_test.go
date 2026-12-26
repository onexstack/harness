// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package util_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	clioptions "code.feizaonet.com/ai/harness/internal/harness/util/options"
)

// gateFactory is the smallest Factory the gate needs: a session pointed at the
// fake platform with a credential that answers without a network round trip.
type gateFactory struct {
	session *cmdutil.Session
}

func (f gateFactory) GetOptions() *clioptions.Options { return nil }
func (f gateFactory) Session() *cmdutil.Session       { return f.session }

type fakeCredential struct {
	mode auth.Mode
	tok  auth.Token
	err  error
}

func (c fakeCredential) Mode() auth.Mode                           { return c.mode }
func (c fakeCredential) Token(context.Context) (auth.Token, error) { return c.tok, c.err }
func (c fakeCredential) Invalidate()                               {}
func (c fakeCredential) Prover() auth.Prover                       { return nil }

func machineCredential() fakeCredential {
	return fakeCredential{
		mode: auth.ModeMachine,
		tok:  auth.Token{Access: "machine-token", Scheme: "DPoP", Mode: auth.ModeMachine},
	}
}

// consumeServer stands in for the agent service. Every request is recorded so a
// test can assert the gate actually asked before it allowed the command.
type consumeServer struct {
	status  int
	body    string
	calls   atomic.Int32
	lastReq map[string]any
	lastUri string
}

func newConsumeServer(t *testing.T, status int, body string) (*httptest.Server, *consumeServer) {
	t.Helper()
	rec := &consumeServer{status: status, body: body}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.calls.Add(1)
		rec.lastUri = r.Method + " " + r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		rec.lastReq = nil
		_ = json.Unmarshal(raw, &rec.lastReq)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rec.status)
		fmt.Fprint(w, rec.body)
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func sessionFor(t *testing.T, addr string, cred auth.Credential) *cmdutil.Session {
	t.Helper()
	gw, err := auth.NewGateway(auth.GatewayOptions{Base: addr})
	if err != nil {
		t.Fatalf("gateway: %v", err)
	}
	return &cmdutil.Session{Gateway: gw, Cred: cred}
}

func summaryBody(used, limit int64) string {
	return fmt.Sprintf(`{"summary":{"metric":"agent","used":%d,"limit":%d,"remaining":%d}}`,
		used, limit, limit-used)
}

func TestRequireQuotaConsumesOnceAndAllows(t *testing.T) {
	srv, rec := newConsumeServer(t, http.StatusOK, summaryBody(11, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	if err := cmdutil.RequireQuota(context.Background(), f, "harness create webserver", nil); err != nil {
		t.Fatalf("RequireQuota: %v", err)
	}

	if got, want := rec.lastUri, "POST /onex/agent/v1/usage/consume"; got != want {
		t.Fatalf("request = %q, want %q", got, want)
	}
	if rec.lastReq["metric"] != "agent" || rec.lastReq["amount"] != float64(1) {
		t.Fatalf("body = %v, want metric=agent amount=1", rec.lastReq)
	}
	if rec.lastReq["note"] != "harness create webserver" {
		t.Fatalf("note = %v, want the command path", rec.lastReq["note"])
	}
	if rec.calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", rec.calls.Load())
	}
}

func TestRequireQuotaDeniesWhenQuotaIsExhausted(t *testing.T) {
	body := `{"code":"ResourceExhausted.TierRateLimited","message":"quota spent"}`
	srv, _ := newConsumeServer(t, http.StatusTooManyRequests, body)
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	err := cmdutil.RequireQuota(context.Background(), f, "harness standard lint", nil)
	if err == nil || !strings.Contains(err.Error(), "AI 调用额度已用尽") {
		t.Fatalf("err = %v, want the quota message", err)
	}
}

func TestRequireQuotaDeniesMachineScopeWithItsOwnMessage(t *testing.T) {
	body := `{"code":"Forbidden.MachineScope","message":"not opened"}`
	srv, _ := newConsumeServer(t, http.StatusForbidden, body)
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	err := cmdutil.RequireQuota(context.Background(), f, "harness create webserver", nil)
	if err == nil || !strings.Contains(err.Error(), "machine-paths") {
		t.Fatalf("err = %v, want the deployment hint", err)
	}
}

func TestRequireQuotaWarnsWhenTheAllowanceIsNearlySpent(t *testing.T) {
	srv, _ := newConsumeServer(t, http.StatusOK, summaryBody(97, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	var warn bytes.Buffer
	err := cmdutil.RequireQuota(context.Background(), f, "harness standard lint", &warn)
	if err != nil {
		t.Fatalf("RequireQuota: %v", err)
	}
	if !strings.Contains(warn.String(), "AI 调用额度仅剩 3 次") {
		t.Fatalf("warning = %q, want the remaining-calls hint", warn.String())
	}
}

func TestRequireQuotaStaysQuietWhenTheAllowanceIsHealthy(t *testing.T) {
	srv, _ := newConsumeServer(t, http.StatusOK, summaryBody(1, 200))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	var warn bytes.Buffer
	if err := cmdutil.RequireQuota(context.Background(), f, "harness standard lint", &warn); err != nil {
		t.Fatalf("RequireQuota: %v", err)
	}
	if warn.Len() != 0 {
		t.Fatalf("warning = %q, want silence with 199 calls left", warn.String())
	}
}

func TestRequireQuotaDeniesWhenCredentialIsRejected(t *testing.T) {
	body := `{"code":"Unauthenticated.TokenInvalid","message":"bad token"}`
	srv, _ := newConsumeServer(t, http.StatusUnauthorized, body)
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	err := cmdutil.RequireQuota(context.Background(), f, "harness convention coding", nil)
	if err == nil || !strings.Contains(err.Error(), "凭据被平台拒绝") {
		t.Fatalf("err = %v, want the credential message", err)
	}
}

// A key the exchange refuses is reported with its own remedy, once, and without
// the gateway address.
//
// The address used to arrive through net/http's *url.Error, which quoted the
// whole consume URL ahead of the sentence that mattered; the failure here goes
// through the same two hops — credential, then client.Do — as a real run.
func TestRequireQuotaReportsARejectedKeyWithoutTheAddress(t *testing.T) {
	srv, _ := newConsumeServer(t, http.StatusOK, summaryBody(1, 200))
	cred := fakeCredential{mode: auth.ModeMachine, err: auth.ErrAKSKRejected}
	f := gateFactory{session: sessionFor(t, srv.URL, cred)}

	err := cmdutil.RequireQuota(context.Background(), f, "harness create webserver", nil)
	if err == nil {
		t.Fatal("RequireQuota allowed a command whose key the platform refused")
	}

	message := err.Error()
	if !strings.Contains(message, "AK/SK 被拒绝") || !strings.Contains(message, "secret-key") {
		t.Fatalf("err = %q, want the key message and its remedy", message)
	}
	if strings.Contains(message, srv.URL) || strings.Contains(message, strings.TrimPrefix(srv.URL, "http://")) {
		t.Fatalf("err = %q, must not print the gateway address", message)
	}
	if strings.Contains(message, "被平台拒绝") {
		t.Fatalf("err = %q, the key's own sentence already says it was rejected", message)
	}
}

func TestRequireQuotaFailsClosedWhenThePlatformIsUnreachable(t *testing.T) {
	cases := []struct {
		name string
		addr string
	}{
		{name: "connection refused", addr: "http://127.0.0.1:1"},
		{name: "server error", addr: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr := tc.addr
			if addr == "" {
				srv, _ := newConsumeServer(t, http.StatusInternalServerError, `{"code":"Internal","message":"boom"}`)
				addr = srv.URL
			}
			f := gateFactory{session: sessionFor(t, addr, machineCredential())}

			err := cmdutil.RequireQuota(context.Background(), f, "harness create webserver", nil)
			if err == nil || !strings.Contains(err.Error(), "fail-closed") {
				t.Fatalf("err = %v, want a fail-closed refusal", err)
			}
		})
	}
}

func TestRequireQuotaRefusesWithoutCallingThePlatform(t *testing.T) {
	srv, rec := newConsumeServer(t, http.StatusOK, summaryBody(0, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, auth.NewAnonymous())}

	err := cmdutil.RequireQuota(context.Background(), f, "harness standard formula", nil)
	if !errors.Is(err, auth.ErrLoginRequired) {
		t.Fatalf("err = %v, want ErrLoginRequired", err)
	}
	if rec.calls.Load() != 0 {
		t.Fatalf("platform was called %d times for an anonymous session", rec.calls.Load())
	}
}

// TestGatePreRunESkipsParents is the counting rule: browsing a command group
// must not cost an allowance unit.
func TestGatePreRunESkipsParents(t *testing.T) {
	srv, rec := newConsumeServer(t, http.StatusOK, summaryBody(0, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	parent := &cobra.Command{Use: "parent"}
	parent.AddCommand(&cobra.Command{Use: "leaf", Run: func(*cobra.Command, []string) {}})
	hook := cmdutil.GatePreRunE(parent, f)

	for range 3 {
		if err := hook(parent, nil); err != nil {
			t.Fatalf("parent invocation: %v", err)
		}
	}
	if rec.calls.Load() != 0 {
		t.Fatalf("platform was called %d times for a parent", rec.calls.Load())
	}
}

func TestGatePreRunEChainsAncestorFirst(t *testing.T) {
	srv, rec := newConsumeServer(t, http.StatusOK, summaryBody(0, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	var order []string
	root := &cobra.Command{Use: "root"}
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		order = append(order, "root")
		return nil
	}
	parent := &cobra.Command{Use: "parent"}
	root.AddCommand(parent)
	leaf := &cobra.Command{Use: "leaf", Run: func(*cobra.Command, []string) {}}
	parent.AddCommand(leaf)
	parent.PersistentPreRunE = cmdutil.GatePreRunE(parent, f)

	if err := parent.PersistentPreRunE(leaf, nil); err != nil {
		t.Fatalf("leaf: %v", err)
	}
	if rec.calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", rec.calls.Load())
	}
	if len(order) != 1 || order[0] != "root" {
		t.Fatalf("ancestor hook did not run: %v", order)
	}

	// A failing ancestor must prevent the platform call entirely.
	root.PersistentPreRunE = func(*cobra.Command, []string) error { return errors.New("stop") }
	if err := parent.PersistentPreRunE(leaf, nil); err == nil {
		t.Fatal("ancestor error was swallowed")
	}
	if rec.calls.Load() != 1 {
		t.Fatalf("calls = %d after a failed ancestor, want 1", rec.calls.Load())
	}
}

// TestGatePreRunESkipsAnnotatedLeaf keeps purely local commands usable
// offline: the ancestor hook still runs, but no platform call is made.
func TestGatePreRunESkipsAnnotatedLeaf(t *testing.T) {
	srv, rec := newConsumeServer(t, http.StatusOK, summaryBody(0, 100))
	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}

	var order []string
	root := &cobra.Command{Use: "root"}
	root.PersistentPreRunE = func(*cobra.Command, []string) error {
		order = append(order, "root")
		return nil
	}
	parent := &cobra.Command{Use: "parent"}
	root.AddCommand(parent)
	leaf := &cobra.Command{
		Use:         "leaf",
		Run:         func(*cobra.Command, []string) {},
		Annotations: map[string]string{cmdutil.AnnotationNoQuota: "true"},
	}
	parent.AddCommand(leaf)
	parent.PersistentPreRunE = cmdutil.GatePreRunE(parent, f)

	if err := parent.PersistentPreRunE(leaf, nil); err != nil {
		t.Fatalf("annotated leaf: %v", err)
	}
	if rec.calls.Load() != 0 {
		t.Fatalf("platform was called %d times for an annotated leaf", rec.calls.Load())
	}
	if len(order) != 1 || order[0] != "root" {
		t.Fatalf("ancestor hook did not run: %v", order)
	}
}

func TestRequireQuotaToleratesNilFactory(t *testing.T) {
	if err := cmdutil.RequireQuota(context.Background(), nil, "harness standard formula", nil); err != nil {
		t.Fatalf("nil factory: %v", err)
	}
}

// TestRequireQuotaUsesAShortTimeout pins that an unresponsive platform is a
// refusal rather than a hang.
func TestRequireQuotaUsesAShortTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-block
	}))
	t.Cleanup(func() { close(block); srv.Close() })

	f := gateFactory{session: sessionFor(t, srv.URL, machineCredential())}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := cmdutil.RequireQuota(ctx, f, "harness create webserver", nil)
	if err == nil {
		t.Fatal("a blocked platform was allowed")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("took %s, want the caller's context to bound it", elapsed)
	}
}
