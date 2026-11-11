// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import "testing"

func TestLooksLikeMarkdown(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{
			name: "cobra help output is not markdown",
			in: `OneX 是 AI 原生实战营提供的机器人，旨在通过 ChatOps 的方式提高问题处理效率和效果。

基础命令:

师生服务工单:
  oncall          Create a ticket for a duty group, or list duty groups
  duty            Manage duty shifts

Use "/ <command> --help" for more information about a given command.`,
			want: false,
		},
		{"plain text", "hello world, how are you?", false},
		{"heading", "# Title", true},
		{"bold", "some **bold** text", true},
		{"inline code", "run `go build` now", true},
		{"fenced code", "```go\nfunc main() {}\n```", true},
		{"blockquote", "> quoted line", true},
		{"bullet list", "- item one\n- item two", true},
		{"ordered list", "1. first\n2. second", true},
		{"table", "| a | b |\n|---|---|", true},
		{"link", "see [text](https://example.com)", true},
		// A bare ">" that is not a blockquote must not count as markdown.
		{"angle bracket not markdown", "Use \"/ <command> --help\"", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := looksLikeMarkdown(tt.in); got != tt.want {
				t.Fatalf("looksLikeMarkdown(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
