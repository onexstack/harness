// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

// Package protocol defines the JSON-RPC 2.0 envelope and MCP-specific
// message payloads used by {{.MCP.BinaryName}}'s stdio transport.
package protocol

import "encoding/json"

// JSONRPCVersion is the JSON-RPC protocol version required by the MCP spec.
const JSONRPCVersion = "2.0"

// Standard JSON-RPC 2.0 error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// Request represents an incoming JSON-RPC 2.0 request or notification.
// A notification is a Request whose ID is nil/empty and MUST NOT receive a Response.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// IsNotification reports whether the request carries no ID and therefore
// expects no response, per the JSON-RPC 2.0 specification.
func (r *Request) IsNotification() bool {
	return len(r.ID) == 0
}

// Response represents an outgoing JSON-RPC 2.0 response.
// Result and Error are mutually exclusive.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error represents a JSON-RPC 2.0 error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// NewResultResponse builds a successful JSON-RPC response for the given request ID.
func NewResultResponse(id json.RawMessage, result any) *Response {
	return &Response{JSONRPC: JSONRPCVersion, ID: id, Result: result}
}

// NewErrorResponse builds a failed JSON-RPC response for the given request ID.
func NewErrorResponse(id json.RawMessage, code int, message string, data any) *Response {
	return &Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error:   &Error{Code: code, Message: message, Data: data},
	}
}

// Encode marshals resp to JSON. Every transport needs this same
// marshal-or-log-and-report-nothing-useful step, so it lives here once
// instead of being duplicated per transport.
func Encode(resp *Response) ([]byte, error) {
	return json.Marshal(resp)
}
