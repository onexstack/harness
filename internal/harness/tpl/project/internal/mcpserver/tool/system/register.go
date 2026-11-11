// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

package system

import "{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/registry"

func init() {
	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "time.now",
		Description: "Returns the current server time in RFC3339 and Unix formats.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		Handler:     TimeNow,
	})

	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "env.get",
		Description: "Returns the value of a named environment variable on the {{.MCP.BinaryName}} host.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":        "string",
					"description": "Environment variable name to look up.",
				},
			},
			"required": []string{"name"},
		},
		Handler: EnvGet,
	})
}
