// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth_test

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"code.feizaonet.com/ai/harness/internal/harness/auth"
)

// A failed request names the operation, never the deployment.
//
// net/http's *url.Error is where the address comes from: its text begins
// `Post "https://host/test/onex/agent/v1/usage/consume": `. That is the string a
// user pasted into a bug report, and it pushed "your key was rejected" off the
// end of the line.
func TestRequestErrorDropsTheAddress(t *testing.T) {
	const address = "https://zlink.feizaonet.com/test/onex/agent/v1/usage/consume"

	err := auth.NewRequestError("/v1/usage/consume", &url.Error{
		Op:  "Post",
		URL: address,
		Err: auth.ErrAKSKRejected,
	})

	message := err.Error()
	assert.NotContains(t, message, "zlink.feizaonet.com", "the gateway host is deployment detail")
	assert.NotContains(t, message, "https://", "no scheme survives either")
	assert.NotContains(t, message, "/test/onex", "the mount path is part of the address")
	assert.Contains(t, message, "/v1/usage/consume", "the operation is still named")
	assert.Contains(t, message, "AK/SK 被拒绝", "the cause is still readable")
	assert.ErrorIs(t, err, auth.ErrAKSKRejected, "the cause must stay reachable by errors.Is")
}

// A redirect chain produces one *url.Error per hop, each quoting its own URL.
//
// Unwrapping once would leave the inner one in the message, so the whole chain
// is removed.
func TestRequestErrorUnwrapsNestedURLErrors(t *testing.T) {
	inner := &url.Error{Op: "Get", URL: "https://zlink.feizaonet.com/test/onex/agent/v1/redirected", Err: context.DeadlineExceeded}
	outer := &url.Error{Op: "Post", URL: "https://zlink.feizaonet.com/test/onex/agent/v1/usage/consume", Err: inner}

	err := auth.NewRequestError("/v1/usage/consume", outer)

	assert.NotContains(t, err.Error(), "zlink.feizaonet.com")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// The transport failures a user can act on are said in their own words; the rest
// is repeated verbatim, because a failure this package has not seen is the lead.
func TestRequestErrorDescribesTransportFailures(t *testing.T) {
	tests := []struct {
		name    string
		cause   error
		want    string
		notWant string
	}{
		{
			name:  "a deadline",
			cause: context.DeadlineExceeded,
			want:  "超时",
		},
		{
			name:  "a cancellation",
			cause: context.Canceled,
			want:  "取消",
		},
		{
			name: "a refused connection",
			cause: &net.OpError{
				Op:  "dial",
				Net: "tcp",
				Err: os.NewSyscallError("connect", syscall.ECONNREFUSED),
			},
			want:    "拒绝连接",
			notWant: "dial tcp",
		},
		{
			name:    "a name that does not resolve",
			cause:   &net.DNSError{Err: "no such host", Name: "zlink.feizaonet.com"},
			want:    "无法解析",
			notWant: "zlink.feizaonet.com",
		},
		{
			name:  "an unrecognised failure is repeated",
			cause: errors.New("net/http: HTTP/1.x transport connection broken"),
			want:  "transport connection broken",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := auth.NewRequestError("/v1/usage", &url.Error{
				Op:  "Post",
				URL: "https://zlink.feizaonet.com/test/onex/agent/v1/usage",
				Err: tc.cause,
			})

			assert.Contains(t, err.Error(), tc.want)
			if tc.notWant != "" {
				assert.NotContains(t, err.Error(), tc.notWant)
			}
			assert.NotContains(t, err.Error(), "https://")
		})
	}
}

// With no operation to name, the message still does not invent one.
func TestRequestErrorWithoutAPath(t *testing.T) {
	err := auth.NewRequestError("", errors.New("boom"))
	assert.Equal(t, "请求 OneX 失败：boom", err.Error())
}
