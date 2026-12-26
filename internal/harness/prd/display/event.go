// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package display

import (
	"encoding/json"
	"strings"

	"github.com/onexstack/onexai/pkg/agentcli"
)

// RenderEvent turns one decoded agent event into the line to show for it, or ""
// for an event with nothing to show.
//
// It is the rendering half of the shared agent runtime: pkg/agentcli
// decodes the stream, and every harness surface that shows an agent run — `prd
// run`, `code --stream` — shows it the same way through here, so a tool call
// looks the same wherever it appears.
//
// The drop tokens are removed from text before it is rendered and the block is
// skipped if nothing is left: they are signals a prompt asked the agent for, and
// an internal token is not something to put in front of an operator.
func RenderEvent(ev agentcli.Event, drop ...string) string {
	for _, b := range ev.Blocks() {
		switch b.Type {
		case "text":
			text := b.Text
			for _, token := range drop {
				if token != "" {
					text = strings.ReplaceAll(text, token, "")
				}
			}
			// harness:ignore code-quality-r04: blank-line detection in rendering
			if strings.TrimSpace(text) == "" {
				continue
			}
			return FormatTextStyled(text) + "\n"
		case "tool_use":
			// The decoded event carries the tool input as raw JSON and the
			// formatters want it as a map. An input that will not decode leaves the
			// map nil, and the formatters render the call from its name alone —
			// which is the same thing they do for a field they do not recognise.
			var input map[string]any
			if len(b.Input) > 0 {
				_ = json.Unmarshal(b.Input, &input)
			}
			return FormatToolUse(b.Name, input)
		case "tool_result":
			return FormatToolResult(b.Text)
		}
	}
	return ""
}
