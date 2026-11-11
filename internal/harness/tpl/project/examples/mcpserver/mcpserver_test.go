// Copyright 2024 孔令飞 <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package main_test exercises {{.MCP.BinaryName}}'s MCP server core components:
// the namespace-aware tool registry, request handler, tool implementations,
// and stdio transport — all from an external test package.
package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mcpserver "{{.M.ModuleName}}/internal/{{.MCP.Name}}"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/handler"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/protocol"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/pkg/registry"
	_ "{{.M.ModuleName}}/internal/{{.MCP.Name}}/tool/all"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/tool/blog"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/tool/echo"
	"{{.M.ModuleName}}/internal/{{.MCP.Name}}/tool/system"
)

// newTestHandler creates a *handler.Handler backed by registry.Default(),
// which at test startup has already been populated by each namespace
// package's init() function via the import of tool/all above.
func newTestHandler() *handler.Handler {
	return handler.NewHandler(registry.Default())
}

// ---------------------------------------------------------------------------
// Registry tests
// ---------------------------------------------------------------------------

func TestRegistry(t *testing.T) {
	t.Run("register and get", func(t *testing.T) {
		reg := registry.New()
		reg.Register(registry.Tool{
			Namespace: "testns",
			Name:      "greet",
			Handler: func(_ context.Context, _ json.RawMessage) (any, error) {
				return "hello", nil
			},
		})

		tool, ok := reg.Get("testns", "greet")
		require.True(t, ok)
		assert.Equal(t, "testns", tool.Namespace)
		assert.Equal(t, "greet", tool.Name)
		assert.Equal(t, "testns_greet", tool.QualifiedName())
	})

	t.Run("get returns false for missing tool", func(t *testing.T) {
		reg := registry.New()
		_, ok := reg.Get("nowhere", "nope")
		assert.False(t, ok)
	})

	t.Run("list all", func(t *testing.T) {
		reg := registry.New()
		reg.Register(registry.Tool{Namespace: "a", Name: "x", Handler: nopHandler})
		reg.Register(registry.Tool{Namespace: "b", Name: "y", Handler: nopHandler})

		tools := reg.List("")
		require.Len(t, tools, 2)
		// Order is alphabetical by qualified name.
		assert.Equal(t, "a_x", tools[0].QualifiedName())
		assert.Equal(t, "b_y", tools[1].QualifiedName())
	})

	t.Run("list with namespace filter", func(t *testing.T) {
		reg := registry.New()
		reg.Register(registry.Tool{Namespace: "a", Name: "x", Handler: nopHandler})
		reg.Register(registry.Tool{Namespace: "b", Name: "y", Handler: nopHandler})

		tools := reg.List("a")
		require.Len(t, tools, 1)
		assert.Equal(t, "a_x", tools[0].QualifiedName())
	})

	t.Run("list with unknown namespace returns empty", func(t *testing.T) {
		reg := registry.New()
		reg.Register(registry.Tool{Namespace: "a", Name: "x", Handler: nopHandler})

		tools := reg.List("nonexistent")
		assert.Empty(t, tools)
	})

	t.Run("namespaces returns sorted distinct names", func(t *testing.T) {
		reg := registry.New()
		reg.Register(registry.Tool{Namespace: "zoo", Name: "a", Handler: nopHandler})
		reg.Register(registry.Tool{Namespace: "bar", Name: "b", Handler: nopHandler})
		reg.Register(registry.Tool{Namespace: "bar", Name: "c", Handler: nopHandler}) // same ns

		assert.Equal(t, []string{"bar", "zoo"}, reg.Namespaces())
	})
}

func nopHandler(_ context.Context, _ json.RawMessage) (any, error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Handler dispatch tests
// ---------------------------------------------------------------------------

func TestHandler(t *testing.T) {
	h := newTestHandler()
	ctx := context.Background()

	t.Run("initialize", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(1),
			Method: protocol.MethodInitialize,
		})
		require.NotNil(t, resp)
		assert.Nil(t, resp.Error)
		require.NotNil(t, resp.Result)

		initResult, ok := resp.Result.(protocol.InitializeResult)
		require.True(t, ok, "expected InitializeResult, got %T", resp.Result)
		assert.Equal(t, protocol.ProtocolVersion, initResult.ProtocolVersion)
		assert.NotEmpty(t, initResult.ServerInfo.Name)
		assert.NotNil(t, initResult.Capabilities.Tools)
	})

	t.Run("tools/list returns all registered tools", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(2),
			Method: protocol.MethodToolsList,
		})
		require.NotNil(t, resp)
		assert.Nil(t, resp.Error)
		require.NotNil(t, resp.Result)

		result, ok := resp.Result.(protocol.ListToolsResult)
		require.True(t, ok)

		// Should contain built-in tools (echo, system, blog).
		names := toolNames(result.Tools)
		assert.Contains(t, names, "echo_ping")
		assert.Contains(t, names, "system_time.now")
		assert.Contains(t, names, "blog_post.search")
	})

	t.Run("tools/list filters by namespace", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(3),
			Method: protocol.MethodToolsList,
			Params: mustJSON(t, map[string]any{"namespace": "echo"}),
		})
		require.NotNil(t, resp)
		assert.Nil(t, resp.Error)
		require.NotNil(t, resp.Result)

		result, ok := resp.Result.(protocol.ListToolsResult)
		require.True(t, ok)
		assert.Len(t, result.Tools, 1)
		assert.Equal(t, "echo_ping", result.Tools[0].Name)
	})

	t.Run("tools/call echo_ping", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(4),
			Method: protocol.MethodToolsCall,
			Params: mustJSON(t, map[string]any{"name": "echo_ping", "arguments": map[string]any{"message": "hello"}}),
		})
		require.NotNil(t, resp)
		assert.Nil(t, resp.Error)
		require.NotNil(t, resp.Result)

		callResult, ok := resp.Result.(protocol.CallToolResult)
		require.True(t, ok)
		require.Len(t, callResult.Content, 1)
		assert.Equal(t, "pong: hello", callResult.Content[0].Text)
	})

	t.Run("tools/call unknown tool returns error", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(5),
			Method: protocol.MethodToolsCall,
			Params: mustJSON(t, map[string]any{"name": "echo_does-not-exist", "arguments": map[string]any{}}),
		})
		require.NotNil(t, resp)
		require.NotNil(t, resp.Error)
		assert.Equal(t, protocol.CodeInvalidParams, resp.Error.Code)
		assert.Contains(t, resp.Error.Message, "tool was not found")
	})

	t.Run("x-namespaces/list returns all namespaces", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(6),
			Method: protocol.MethodNamespacesList,
		})
		require.NotNil(t, resp)
		assert.Nil(t, resp.Error)
		require.NotNil(t, resp.Result)

		result, ok := resp.Result.(protocol.ListNamespacesResult)
		require.True(t, ok)
		assert.Contains(t, result.Namespaces, "echo")
		assert.Contains(t, result.Namespaces, "system")
		assert.Contains(t, result.Namespaces, "blog")
	})

	t.Run("unknown method returns error", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			ID:     rawID(7),
			Method: "unknown/method",
		})
		require.NotNil(t, resp)
		require.NotNil(t, resp.Error)
		assert.Equal(t, protocol.CodeMethodNotFound, resp.Error.Code)
	})

	t.Run("notification receives no response", func(t *testing.T) {
		resp := h.Handle(ctx, &protocol.Request{
			Method: protocol.MethodNotificationsInit,
		})
		assert.Nil(t, resp)
	})
}

// ---------------------------------------------------------------------------
// Stdio transport tests
// ---------------------------------------------------------------------------

func TestStdioTransport(t *testing.T) {
	h := newTestHandler()

	var in bytes.Buffer
	var out bytes.Buffer

	srv := mcpserver.NewStdioServer(h, &in, &out)

	// Pre-fill the input buffer with one request before starting the server.
	req, err := json.Marshal(protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      rawID(1),
		Method:  protocol.MethodToolsList,
	})
	require.NoError(t, err)
	in.Write(append(req, '\n'))

	// The server processes the single line and then exits on EOF.
	_ = srv.Run(context.Background())

	// Decode and verify the response.
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 1, "expected exactly one response line")

	var resp protocol.Response
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &resp))
	assert.Equal(t, protocol.JSONRPCVersion, resp.JSONRPC)
	assert.Nil(t, resp.Error)
	require.NotNil(t, resp.Result)
}

func TestStdioTransportNotification(t *testing.T) {
	h := newTestHandler()

	var in bytes.Buffer
	var out bytes.Buffer

	srv := mcpserver.NewStdioServer(h, &in, &out)

	// notifications/initialized is a notification — it expects no response.
	req, err := json.Marshal(protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		Method:  protocol.MethodNotificationsInit,
	})
	require.NoError(t, err)
	in.Write(append(req, '\n'))

	_ = srv.Run(context.Background())

	// No output for a notification.
	assert.Empty(t, out.String())
}

// ---------------------------------------------------------------------------
// Tool handler unit tests
// ---------------------------------------------------------------------------

func TestToolHandlers(t *testing.T) {
	ctx := context.Background()

	t.Run("echo_ping with message", func(t *testing.T) {
		result, err := echo.Ping(ctx, json.RawMessage(`{"message":"hello"}`))
		require.NoError(t, err)
		assert.Equal(t, "pong: hello", result)
	})

	t.Run("echo_ping without message uses default", func(t *testing.T) {
		result, err := echo.Ping(ctx, nil)
		require.NoError(t, err)
		assert.Equal(t, "pong", result)
	})

	t.Run("echo_ping handles empty args", func(t *testing.T) {
		result, err := echo.Ping(ctx, json.RawMessage(`{}`))
		require.NoError(t, err)
		assert.Equal(t, "pong", result)
	})

	t.Run("system_time.now", func(t *testing.T) {
		before := time.Now()
		result, err := system.TimeNow(ctx, nil)
		after := time.Now()
		require.NoError(t, err)

		tr, ok := result.(system.TimeNowResult)
		require.True(t, ok)
		assert.NotEmpty(t, tr.RFC3339)
		assert.GreaterOrEqual(t, tr.Unix, before.Unix())
		assert.LessOrEqual(t, tr.Unix, after.Unix())
	})

	t.Run("blog_post.search finds matching posts", func(t *testing.T) {
		result, err := blog.PostSearch(ctx, json.RawMessage(`{"query":"MCP"}`))
		require.NoError(t, err)

		posts, ok := result.([]blog.Post)
		require.True(t, ok)
		require.Len(t, posts, 1)
		assert.Equal(t, "post-2", posts[0].PostID)
	})

	t.Run("blog_post.search returns empty for no match", func(t *testing.T) {
		result, err := blog.PostSearch(ctx, json.RawMessage(`{"query":"zzzznotfound"}`))
		require.NoError(t, err)

		posts, ok := result.([]blog.Post)
		require.True(t, ok)
		assert.Empty(t, posts)
	})

	t.Run("blog_post.get existing post", func(t *testing.T) {
		result, err := blog.PostGet(ctx, json.RawMessage(`{"postID":"post-1"}`))
		require.NoError(t, err)

		post, ok := result.(blog.Post)
		require.True(t, ok)
		assert.Equal(t, "post-1", post.PostID)
		assert.Equal(t, "Hello, miniblog", post.Title)
	})

	t.Run("blog_post.get returns error for missing post", func(t *testing.T) {
		_, err := blog.PostGet(ctx, json.RawMessage(`{"postID":"nonexistent"}`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// rawID returns a json.RawMessage encoding of the given integer id.
func rawID(id int) json.RawMessage {
	b, _ := json.Marshal(id)
	return b
}

// mustJSON marshals v to a json.RawMessage, panicking on error.
// Uses require.NoError because the receiver is always a table-test literal.
func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

// toolNames extracts the Name field from a slice of protocol.Tool.
func toolNames(tools []protocol.Tool) []string {
	out := make([]string, len(tools))
	for i, t := range tools {
		out[i] = t.Name
	}
	return out
}
