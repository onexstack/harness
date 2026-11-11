// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

// Package echo registers the "echo" namespace: trivial tools with no
// external dependencies, useful for smoke-testing the MCP server itself.
package echo

import (
	"context"
	"encoding/json"
	"fmt"
)

// Namespace is the tool namespace this package registers under.
const Namespace = "echo"

// PingArgs is the input schema for the "ping" tool.
type PingArgs struct {
	Message string `json:"message"`
}

// Ping returns its input message unchanged, prefixed with "pong: ". It is
// used by tests and examples to verify the server round-trips requests
// correctly without depending on any other subsystem.
func Ping(_ context.Context, args json.RawMessage) (any, error) {
	var in PingArgs
	if len(args) > 0 {
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, fmt.Errorf("echo_ping: invalid arguments: %w", err)
		}
	}

	if in.Message == "" {
		in.Message = "pong"
	}

	return fmt.Sprintf("pong: %s", in.Message), nil
}
