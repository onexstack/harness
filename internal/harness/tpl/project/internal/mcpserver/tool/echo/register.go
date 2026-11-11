// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

package echo

import "{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/registry"

func init() {
	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "ping",
		Description: "Echoes back the given message, prefixed with 'pong: '. Useful for smoke-testing the server.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message": map[string]any{
					"type":        "string",
					"description": "Message to echo back. Defaults to \"pong\" if omitted.",
				},
			},
		},
		Handler: Ping,
	})
}
