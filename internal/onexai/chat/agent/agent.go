// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package agent bridges @anthropic-ai/claude-agent-sdk to Go over stdio. It
// owns the transport (spawn the embedded Node helper, exchange newline-delimited
// JSON) and the wire types; presentation (a Bubble Tea TUI) lives elsewhere.
package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	_ "embed"
)

//go:embed sdk_agent.mjs
var script string

// Event is one newline-delimited JSON message emitted by the helper. SDK
// messages (type "system"|"assistant"|"user"|"result") carry their own payload
// in Message; the helper's synthetic "turn_done"/"fatal" events use the other
// fields.
type Event struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	SessionID string          `json:"session_id"`
	Message   json.RawMessage `json:"message"`
	Error     string          `json:"error"`
	Detail    string          `json:"detail"`
}

// Block is one content block inside an "assistant" message.
type Block struct {
	Type  string // "text" | "tool_use" | ...
	Text  string
	Name  string
	Input string // raw JSON of the tool input
}

// AssistantBlocks decodes the message payload of an "assistant" event. It
// returns nil for non-assistant events or undecodable payloads.
func (e Event) AssistantBlocks() []Block {
	if e.Type != "assistant" || len(e.Message) == 0 {
		return nil
	}
	var m struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(e.Message, &m); err != nil {
		return nil
	}
	blocks := make([]Block, 0, len(m.Content))
	for _, c := range m.Content {
		blocks = append(blocks, Block{Type: c.Type, Text: c.Text, Name: c.Name, Input: string(c.Input)})
	}
	return blocks
}

// Bridge drives a single helper process. The helper serializes requests, so the
// bridge is safe to drive from one goroutine at a time.
type Bridge struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stdout     *bufio.Scanner
	scriptPath string
}

// StartBridge launches the embedded Node helper and returns a ready bridge.
func StartBridge() (*Bridge, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return nil, fmt.Errorf("node is required by the Agent SDK backend (install node, or use --native): %w", err)
	}

	f, err := os.CreateTemp("", "onexai-agent-*.mjs")
	if err != nil {
		return nil, err
	}
	scriptPath := f.Name()
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		_ = os.Remove(scriptPath)
		return nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return nil, err
	}

	cmd := exec.Command(node, scriptPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = os.Remove(scriptPath)
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.Remove(scriptPath)
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return nil, err
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	return &Bridge{cmd: cmd, stdin: stdin, stdout: sc, scriptPath: scriptPath}, nil
}

// Send submits a prompt, resuming a session when resume is non-empty.
func (b *Bridge) Send(prompt, resume string) error {
	req, _ := json.Marshal(struct {
		Prompt string `json:"prompt"`
		Resume string `json:"resume"`
	}{Prompt: prompt, Resume: resume})
	if _, err := b.stdin.Write(append(req, '\n')); err != nil {
		return err
	}
	return nil
}

// Next returns the next event, blocking until one arrives or the stream ends.
// It is not safe for concurrent use.
func (b *Bridge) Next() (Event, error) {
	for b.stdout.Scan() {
		line := strings.TrimSpace(b.stdout.Text())
		if line == "" {
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		return e, nil
	}
	if err := b.stdout.Err(); err != nil {
		return Event{}, err
	}
	return Event{}, io.EOF
}

// Close terminates the helper process and removes its temp script.
func (b *Bridge) Close() error {
	_ = b.stdin.Close()
	if b.cmd.Process != nil {
		_ = b.cmd.Process.Kill()
	}
	if b.scriptPath != "" {
		_ = os.Remove(b.scriptPath)
	}
	return b.cmd.Wait()
}
