// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package agent

import "testing"

func TestAssistantBlocks(t *testing.T) {
	evt := Event{
		Type: "assistant",
		Message: []byte(`{"content":[
			{"type":"text","text":"hello "},
			{"type":"tool_use","name":"Read","input":{"file_path":"/a/b.go"}},
			{"type":"text","text":"world"}
		]}`),
	}
	blocks := evt.AssistantBlocks()
	if len(blocks) != 3 {
		t.Fatalf("want 3 blocks, got %d", len(blocks))
	}
	if blocks[0].Type != "text" || blocks[0].Text != "hello " {
		t.Errorf("block 0 = %+v", blocks[0])
	}
	if blocks[1].Type != "tool_use" || blocks[1].Name != "Read" {
		t.Errorf("block 1 = %+v", blocks[1])
	}
	if blocks[1].Input != `{"file_path":"/a/b.go"}` {
		t.Errorf("block 1 input = %q", blocks[1].Input)
	}
	if blocks[2].Type != "text" || blocks[2].Text != "world" {
		t.Errorf("block 2 = %+v", blocks[2])
	}
}

func TestAssistantBlocksNonAssistant(t *testing.T) {
	if got := (Event{Type: "user"}).AssistantBlocks(); got != nil {
		t.Fatalf("non-assistant event should return nil, got %v", got)
	}
}
