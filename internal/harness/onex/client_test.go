// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package onex_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
	"code.feizaonet.com/ai/harness/internal/harness/onex"
)

// clientFor builds a client against a test server, with no credential.
//
// Anonymous because none of these tests are about authentication: what is under
// test is the decoding of the platform's answers, and a credential would only add
// a second thing that could be wrong.
func clientFor(t *testing.T, handler http.HandlerFunc) *onex.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: srv.URL})
	require.NoError(t, err)

	client, err := onex.New(gw, auth.NewAnonymous())
	require.NoError(t, err)
	return client
}

// jsonReply answers with a body and a status.
func jsonReply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

func TestUsageReadsTheMetricItAskedFor(t *testing.T) {
	client := clientFor(t, jsonReply(http.StatusOK, `{"usageSummaries":[
		{"metric":"rag","used":5,"limit":50,"remaining":45},
		{"metric":"agent","used":137,"limit":1000,"remaining":863,"periodTotal":137}
	]}`))

	summary, granted, err := client.Usage(t.Context(), onex.MetricAgent)
	require.NoError(t, err)

	assert.True(t, granted)
	assert.Equal(t, "agent", summary.Metric)
	assert.Equal(t, int64(137), summary.Used)
	assert.Equal(t, int64(1000), summary.Limit)
	assert.Equal(t, int64(863), summary.Remaining)
}

// A metric the tier does not grant is reported as not granted, and is not an
// error.
//
// # Why this needs its own answer and not just a zero
//
// The contract answers a list, and a metric that is not in it means "this plan
// does not include that" — a different fact from "none used", with a different
// remedy. A tier with no allowance at all reports a limit of zero, which is
// indistinguishable from an allowance of zero: a caller reading only the numbers
// either refuses work that was never metered, or lets through work that has no
// allowance. The distinction has to be made here, where the response is still in
// hand.
func TestUsageReportsAMetricTheTierDoesNotGrant(t *testing.T) {
	client := clientFor(t, jsonReply(http.StatusOK, `{"usageSummaries":[{"metric":"agent","used":1,"limit":10,"remaining":9}]}`))

	summary, granted, err := client.Usage(t.Context(), onex.MetricRAG)
	require.NoError(t, err)

	assert.False(t, granted, "the tier does not grant rag")
	assert.Equal(t, "rag", summary.Metric, "the answer still names what was asked about")
	assert.Zero(t, summary.Limit)
	assert.Zero(t, summary.Remaining)
}

// A tier that grants the metric reports it and its limit, even at zero.
//
// This is the pair to the test above: both produce a summary with a zero limit,
// and only the flag tells them apart.
func TestUsageReportsAGrantedMetricWithNoAllowanceLeft(t *testing.T) {
	client := clientFor(t, jsonReply(http.StatusOK, `{"usageSummaries":[{"metric":"agent","used":200,"limit":200,"remaining":0}]}`))

	summary, granted, err := client.Usage(t.Context(), onex.MetricAgent)
	require.NoError(t, err)

	assert.True(t, granted)
	assert.True(t, summary.Exhausted())
}

// Unlimited is a value, not an absence, and it is never exhausted.
//
// This is the one case where comparing the numbers gives the wrong answer: -1
// read as a quantity looks like a budget of minus one. Every top tier is here,
// and a client that got it backwards would refuse to work for exactly the
// customers who paid the most.
func TestAnUnlimitedAllowanceIsNeverExhausted(t *testing.T) {
	unlimited := onex.UsageSummary{Metric: "agent", Used: 999_999, Limit: onex.Unlimited, Remaining: onex.Unlimited}

	assert.True(t, unlimited.IsUnlimited())
	assert.False(t, unlimited.Exhausted(), "an uncapped allowance cannot be spent")

	// And the ordinary case, so the assertion above is not passing because
	// Exhausted always answers false.
	assert.True(t, onex.UsageSummary{Limit: 10, Remaining: 0}.Exhausted())
	assert.True(t, onex.UsageSummary{Limit: 10, Remaining: -1}.Exhausted())
	assert.False(t, onex.UsageSummary{Limit: 10, Remaining: 1}.Exhausted())
}

// The stage really is /v1/usage on the agent service, reached through the gateway.
//
// It is asserted rather than assumed because the path is written by hand: a
// service that renamed its route, or a client that prefixed the path twice, would
// both answer 404, and the message would name the URL rather than the mistake.
func TestUsageCallsTheAgentsRouteThroughTheGateway(t *testing.T) {
	var gotPath string
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"usageSummaries":[]}`)
	})

	_, _, err := client.Usage(t.Context(), "")
	require.NoError(t, err)

	assert.Equal(t, "/onex/agent/v1/usage", gotPath)
}

// The error predicates are the only thing that distinguishes failures a caller
// can act on from the ones it can only report. They are matched on the platform's
// code strings, where a typo produces a branch that silently never fires — so
// each one is asserted against the code the platform actually sends.
func TestTheErrorPredicatesMatchThePlatformsCodes(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		code     string
		naughty  func(error) bool
		wantTrue bool
	}{
		{"an invalid token", http.StatusUnauthorized, auth.CodeTokenInvalid, onex.IsUnauthenticated, true},
		{"a machine outside its scope", http.StatusForbidden, auth.CodeMachineScope, onex.IsMachineScope, true},
		{"a spent allowance", http.StatusTooManyRequests, auth.CodeTierRateLimited, onex.IsQuotaExhausted, true},
		{"a lapsed membership", http.StatusForbidden, auth.CodeMembershipRequired, onex.IsMembershipRequired, true},
		{
			"a device beyond the tier's cap",
			http.StatusPreconditionFailed,
			auth.CodeAKSKDeviceLimitReached,
			onex.IsDeviceLimitReached,
			true,
		},
		{
			"a device cap is not a lapsed membership",
			http.StatusPreconditionFailed,
			auth.CodeAKSKDeviceLimitReached,
			onex.IsMembershipRequired,
			false,
		},
		{"a token problem is not a scope problem", http.StatusUnauthorized, auth.CodeTokenInvalid, onex.IsMachineScope, false},
		{"a scope problem is not a quota problem", http.StatusForbidden, auth.CodeMachineScope, onex.IsQuotaExhausted, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := clientFor(t, jsonReply(tc.status,
				fmt.Sprintf(`{"code":%q,"message":"nope"}`, tc.code)))

			_, _, err := client.Usage(t.Context(), onex.MetricAgent)
			require.Error(t, err)

			assert.Equal(t, tc.wantTrue, tc.naughty(err))
		})
	}
}

// A refusal that is not one of the platform's codes is still an error with the
// status in it — a gateway 502 is HTML, and "unexpected status 502" with the
// first bytes of what came back is a far shorter search than the message alone.
func TestANonPlatformFailureKeepsItsStatusAndBody(t *testing.T) {
	client := clientFor(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "<html>bad gateway</html>", http.StatusBadGateway)
	})

	_, _, err := client.Usage(t.Context(), onex.MetricAgent)

	require.Error(t, err)
	assert.False(t, onex.IsUnauthenticated(err))
	assert.Contains(t, err.Error(), "502")
	assert.Contains(t, err.Error(), "bad gateway", "a proxy's answer must survive into the message")
}

// A request that never reaches the platform reports the operation, not the
// address it was sent to.
//
// Both request helpers are covered because they build their errors in different
// places — the GET half through auth.Do, the POST half through send — and a
// message fixed in one of them would still leak from the other.
func TestAnUnreachablePlatformIsReportedWithoutItsAddress(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close() // nothing listens on the port any more

	gw, err := auth.NewGateway(auth.GatewayOptions{Base: addr})
	require.NoError(t, err)
	client, err := onex.New(gw, auth.NewAnonymous())
	require.NoError(t, err)

	_, _, usageErr := client.Usage(t.Context(), onex.MetricAgent)
	_, consumeErr := client.Consume(t.Context(), onex.MetricAgent, 1, "test")
	require.Error(t, usageErr)
	require.Error(t, consumeErr)

	for name, err := range map[string]error{"usage": usageErr, "consume": consumeErr} {
		t.Run(name, func(t *testing.T) {
			assert.NotContains(t, err.Error(), gw.Address(), "the gateway address must not be printed")
			assert.NotContains(t, err.Error(), addr, "nor the bare origin")
			assert.Contains(t, err.Error(), "无法连接平台")
		})
	}
}
