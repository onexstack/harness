// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"syscall"
)

// RequestError describes a request that never produced a response: the network
// refused, the clock ran out, or the credential could not be obtained.
//
// # Why the deployment's address is not part of the message
//
// net/http wraps every failure in a *url.Error, whose text begins
// `Post "https://host/test/onex/agent/v1/usage/consume": `. That address belongs
// to the deployment, not to the failure: the reader configured it, it is long
// enough to push the sentence that matters off the line, and in a ticket it
// reads as though the endpoint were the problem. It is dropped here, at the one
// place every platform request passes through — see [NewRequestError].
//
// # Why the cause is kept
//
// Callers branch on it — errors.Is(err, ErrAKSKRejected), errors.Is(err,
// context.DeadlineExceeded) — so [RequestError.Unwrap] exposes it unchanged.
// Only the wording is replaced, and only where a better wording exists: an
// unrecognised failure is repeated as it came rather than flattened into a
// generic sentence that would hide where the search starts.
type RequestError struct {
	// Path is the operation's upstream path — `/v1/usage`, the one the service
	// registers, never the gateway-prefixed one. Empty when the caller has none.
	Path string
	// Cause is the error net/http returned, with its *url.Error wrapper removed.
	Cause error
}

// Error implements error.
func (e *RequestError) Error() string {
	reason := describeCause(e.Cause)
	if e.Path == "" {
		return "请求 OneX 失败：" + reason
	}
	return fmt.Sprintf("请求 %s 失败：%s", e.Path, reason)
}

// Unwrap exposes the cause, so errors.Is and errors.As keep working through a
// request that failed before it produced a response.
func (e *RequestError) Unwrap() error { return e.Cause }

// NewRequestError converts the error from http.Client.Do into what the CLI
// prints.
//
// The *url.Error wrapper is removed here rather than at each call site because
// this is the only shape net/http produces for a request that did not complete;
// a second copy of the unwrapping elsewhere would drift the first time one of
// them learned a new case. The loop handles the nested wrapper net/http builds
// for a redirect that fails, where each hop quotes its own URL.
func NewRequestError(path string, err error) *RequestError {
	if err == nil {
		return &RequestError{Path: path}
	}
	for {
		var uerr *url.Error
		if !errors.As(err, &uerr) || uerr.Err == nil {
			break
		}
		err = uerr.Err
	}
	return &RequestError{Path: path, Cause: err}
}

// describeCause turns a transport failure into one clause in the reader's
// language that names no address.
//
// The cases are the ones a user can act on. Everything else falls through to the
// original text: an error this package has not seen is worth reading verbatim,
// and guessing at it would replace a lead with a shrug.
func describeCause(err error) string {
	switch {
	case err == nil:
		return "未知原因"
	case errors.Is(err, context.DeadlineExceeded):
		return "请求超时：平台没有在约定时间内响应"
	case errors.Is(err, context.Canceled):
		return "请求已取消"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "无法连接平台：目标拒绝连接（请确认服务已启动、端口可达）"
	case errors.Is(err, syscall.ECONNRESET):
		return "连接被平台重置，请重试"
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return "无法连接平台：网络不可达"
	}

	// Checked before the generic net.Error probe: a dial failure that could not
	// resolve the name is worth saying as such, and the DNS error carries the
	// host it tried in its own text — which is exactly what must not be printed.
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "无法解析平台域名（请检查网络或网关地址）"
	}

	// A self-signed gateway is the common cause here, and the certificate error's
	// own text names the host, so it is translated rather than repeated.
	var verifyErr *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &verifyErr) || errors.As(err, &unknownAuthority) {
		return "平台 TLS 证书未通过校验（自签名证书可配置 gateway.certificate-authority " +
			"或 gateway.insecure-skip-tls-verify）"
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "请求超时：平台没有在约定时间内响应"
	}

	if message := strings.TrimSpace(err.Error()); message != "" {
		return message
	}
	return "未知原因"
}
