// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/miniblog. The professional
// version of this repository is https://github.com/onexstack/onex.

package blog

import "{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/registry"

func init() {
	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "post.search",
		Description: "Searches miniblog posts by a case-insensitive substring match against title and body.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "Substring to search for in post titles and bodies.",
				},
			},
			"required": []string{"query"},
		},
		Handler: PostSearch,
	})

	registry.Register(registry.Tool{
		Namespace:   Namespace,
		Name:        "post.get",
		Description: "Retrieves a single miniblog post by its post ID.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"postID": map[string]any{
					"type":        "string",
					"description": "The post ID to retrieve, e.g. \"post-1\".",
				},
			},
			"required": []string{"postID"},
		},
		Handler: PostGet,
	})
}
