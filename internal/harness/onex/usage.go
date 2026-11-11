// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package onex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/onexstack/onexstack/pkg/ptr"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// Paths this client calls, as the services register them.
//
// The paths are the services' upstream paths. The gateway prefix is added by
// auth.Gateway.URL and stripped by the gateway itself, so a path written here in
// its prefixed form would be a route that does not exist.
const (
	// UsagePath is the agent service's quota report: how much of this period's
	// allowance is spent, and what is left.
	UsagePath = "/v1/usage"

	// AKSKPath is iam's access-key list. It carries the account's device limit
	// and the total number of keys it holds.
	AKSKPath = "/v1/aksk"
)

// MetricAgent and MetricRAG are the two metrics any tier sells.
//
// They are the keys in `content.tiers.included_quota` and in every usage row, so
// a caller that spells one wrong asks about a metric no tier grants and reads
// the answer — zero allowance — as "you have used it all".
const (
	MetricAgent = "agent"
	MetricRAG   = "rag"
)

// UsageSummary is one metric's position in the current period.
//
// The field names are the contract's, checked against agent.proto rather than
// inferred; the JSON keys are protojson's, so a wrong one decodes to a zero and
// looks exactly like a metric with no usage.
type UsageSummary struct {
	// Metric is the quota key, e.g. "agent".
	Metric string `json:"metric"`
	// Used is how much of the allowance this period has already spent.
	Used int64 `json:"used"`
	// Limit is the total granted for the period. **-1 means unlimited**, which is
	// a value and not an absence: comparing it as a number is the mistake that
	// makes a paid tier look exhausted. See Unlimited.
	Limit int64 `json:"limit"`
	// Remaining is Limit minus Used, or Unlimited.
	Remaining int64 `json:"remaining"`
	// PeriodTotal is the total accumulated this period.
	PeriodTotal int64 `json:"periodTotal"`
	// Series is the per-day breakdown.
	Series []UsagePoint `json:"series"`
}

// UsagePoint is one day of one metric.
type UsagePoint struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// Unlimited is the contract's sentinel for an uncapped allowance.
const Unlimited int64 = -1

// IsUnlimited reports whether the allowance is uncapped.
//
// It is a method rather than a comparison at each call site for the reason the
// platform's own quota package gives: -1 read as a number makes a paid tier look
// already over budget, and that is a one-character mistake at every place it is
// written.
func (u UsageSummary) IsUnlimited() bool { return u.Limit == Unlimited }

// Exhausted reports whether the allowance is spent.
//
// An unlimited allowance is never exhausted, and that check comes first and on
// its own because it is the one case where comparing the numbers gives the wrong
// answer.
func (u UsageSummary) Exhausted() bool {
	if u.IsUnlimited() {
		return false
	}
	return u.Remaining <= 0
}

// usageResponse is the envelope the contract returns.
type usageResponse struct {
	UsageSummaries []UsageSummary `json:"usageSummaries"`
}

// Usage returns the caller's usage for one metric, and whether the tier grants
// that metric at all.
//
// # Why there are a read and no write
//
// The platform has no endpoint a client may call to *record* usage, and that is a
// decision rather than a gap: the ledger is `agent.usage_record`, its only writers
// are the platform's own services, and the usage centre and the run-time quota
// gate read the same rows. A CLI that kept a second count would create a third
// answer to a question that already has two readers agreeing on one.
//
// So this is a *report*, not an enforcement point. The enforcement is the
// platform's, applied when a run starts; what this gives the CLI is the ability
// to warn before a command that will certainly fail.
//
// # Why the second return value exists
//
// "This tier does not include that metric" and "this metric is used up" are
// different facts with different remedies — upgrade, versus wait — and a summary
// alone cannot tell them apart: a tier without an allowance reports a limit of
// zero, which is indistinguishable from an allowance of zero. Callers that treat
// one as the other either refuse work that was never metered, or let through work
// that has no allowance at all. So the question is answered here, where the
// response is still in hand, rather than guessed at from the numbers.
//
// granted is false only when a metric was asked about and the response did not
// carry it. Asking with an empty metric means "anything", and the first summary
// is returned with granted reporting whether there was one.
func (c *Client) Usage(ctx context.Context, metric string) (summary UsageSummary, granted bool, err error) {
	query := url.Values{}
	if metric != "" {
		query.Set("metric", metric)
	}

	var resp usageResponse
	if err := c.get(ctx, auth.ServiceAgent, UsagePath, query, &resp); err != nil {
		return UsageSummary{}, false, err
	}

	for _, s := range resp.UsageSummaries {
		if metric == "" || s.Metric == metric {
			return s, true, nil
		}
	}
	return UsageSummary{Metric: metric}, false, nil
}

// ConsumePath is the agent service's consumption route: check the caller's
// allowance and, if there is one, record this call against it.
//
// The check and the write are the *same* request on purpose. A client that read
// the position and then reported would be two calls with a window between them,
// and a command that a person runs twice would be two chances to pass a check
// that was only true once.
const ConsumePath = "/v1/usage/consume"

// consumeRequest is the body of a consumption.
//
// `amount` is a count rather than the token fields a run reports, because a local
// command has no tokens: the metric is measured in calls, and one command is one.
type consumeRequest struct {
	Metric string `json:"metric"`
	Amount int64  `json:"amount,omitempty"`
	Note   string `json:"note,omitempty"`
}

// consumeResponse is what the platform answers with.
type consumeResponse struct {
	Summary *UsageSummary `json:"summary"`
}

// Consume records one unit of a metric against the credential's account, and
// returns the position afterwards.
//
// # Why the caller's own number is not checked here
//
// The platform decides: it reads the same ledger the run gate reads, refuses past
// the tier's allowance with the gate's own code, and writes the row. A client that
// checked first would be a second opinion about the same allowance, and the two
// would drift — the failure the platform's own quota package warns about.
//
// This is what makes the count impossible to reset from the calling machine: the
// row lives in `agent.usage_record`, and deleting every file the CLI owns does not
// touch it. A local counter could only ever be a suggestion.
//
// # What a refusal means
//
// A 429 means the allowance is spent, and the caller must not run the command —
// that is the whole point of asking before doing the work, rather than after.
func (c *Client) Consume(ctx context.Context, metric string, amount int64, note string) (UsageSummary, error) {
	if metric == "" {
		metric = MetricAgent
	}

	body, err := json.Marshal(consumeRequest{Metric: metric, Amount: amount, Note: note})
	if err != nil {
		return UsageSummary{}, fmt.Errorf("编码请求失败: %w", err)
	}

	resp, err := c.send(ctx, c.http, http.MethodPost, auth.ServiceAgent, ConsumePath, body)
	if err != nil {
		return UsageSummary{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return UsageSummary{}, fmt.Errorf("读取 %s 的响应失败: %w", ConsumePath, err)
	}

	var decoded consumeResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return UsageSummary{}, fmt.Errorf("解析 %s 的响应失败: %w", ConsumePath, err)
	}
	// The contract makes the summary optional, so an absent one decodes to nil
	// rather than failing. Reporting the metric with a zero limit would read as
	// "your tier grants nothing", which is a different and alarming fact.
	return ptr.FromOr(decoded.Summary, UsageSummary{Metric: metric}), nil
}

// AKSKDevices is the account's device position: how many access keys it holds
// and how many its membership tier allows.
type AKSKDevices struct {
	Used        int64 `json:"used"`
	DeviceLimit int32 `json:"deviceLimit"`
}

// AKSKDevices reads the account's device position.
//
// # Why the list can be read over the cap
//
// iam's list is deliberately open to any authenticated caller — a lapsed member
// must still be able to revoke a key — so this read is not gated by the device
// cap. That is what makes it usable from `auth status` on a machine that is
// already over the limit.
//
// `pageSize=1` is enough: the response's `total` is the whole count, and the
// command only prints the number.
func (c *Client) AKSKDevices(ctx context.Context) (AKSKDevices, error) {
	var resp struct {
		Total       int64 `json:"total"`
		DeviceLimit int32 `json:"deviceLimit"`
	}
	query := url.Values{}
	query.Set("page", "1")
	query.Set("pageSize", "1")
	if err := c.get(ctx, auth.ServiceIAM, AKSKPath, query, &resp); err != nil {
		return AKSKDevices{}, err
	}
	return AKSKDevices{Used: resp.Total, DeviceLimit: resp.DeviceLimit}, nil
}
