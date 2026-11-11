// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// RoomClient is the REST surface of the chatroom. It deliberately shares the
// server's core types: a field rename cannot make the CLI and the server
// disagree about what a message is.
type RoomClient struct {
	serverURL string
	token     string
	http      *http.Client
}

// NewRoomClient returns a client for the chatroom endpoints under /v2.
func NewRoomClient(serverURL, token string) *RoomClient {
	return &RoomClient{
		serverURL: strings.TrimRight(serverURL, "/"),
		token:     token,
		http:      &http.Client{Timeout: 30 * time.Second},
	}
}

// CreateRoomRequest is the body of POST /v2/rooms.
type CreateRoomRequest struct {
	Name         string          `json:"name"`
	Topic        string          `json:"topic,omitempty"`
	Visibility   string          `json:"visibility,omitempty"`
	JoinPolicy   string          `json:"join_policy,omitempty"`
	ClientRoomID string          `json:"client_room_id,omitempty"`
	AgentIDs     []string        `json:"agent_ids,omitempty"`
	AIPolicy     json.RawMessage `json:"ai_policy,omitempty"`
}

// JoinResult is the response of POST /v2/rooms/{id}/join.
type JoinResult struct {
	Room          core.Room      `json:"room"`
	Viewer        core.Member    `json:"viewer"`
	Members       []core.Member  `json:"members"`
	Messages      []core.Message `json:"messages"`
	HighWatermark int64          `json:"high_watermark"`
}

// ListRooms returns the caller's rooms.
func (c *RoomClient) ListRooms(ctx context.Context) ([]core.RoomSummary, error) {
	var out struct {
		Rooms []core.RoomSummary `json:"rooms"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/rooms", nil, &out); err != nil {
		return nil, err
	}
	return out.Rooms, nil
}

// CreateRoom creates a room; a repeated ClientRoomID returns the original.
func (c *RoomClient) CreateRoom(ctx context.Context, req CreateRoomRequest) (*core.Room, error) {
	var out struct {
		Room core.Room `json:"room"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/rooms", req, &out); err != nil {
		return nil, err
	}
	return &out.Room, nil
}

// JoinRoom joins a room and returns its current snapshot.
func (c *RoomClient) JoinRoom(ctx context.Context, roomID string) (*JoinResult, error) {
	var out JoinResult
	if err := c.do(ctx, http.MethodPost, "/v2/rooms/"+url.PathEscape(roomID)+"/join", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Send posts one message; the client event id makes a retry idempotent.
func (c *RoomClient) Send(ctx context.Context, roomID, content, clientEventID string) (*core.Event, error) {
	body := map[string]any{"content": content, "client_event_id": clientEventID}
	var out struct {
		Event core.Event `json:"event"`
	}
	if err := c.do(ctx, http.MethodPost, "/v2/rooms/"+url.PathEscape(roomID)+"/messages", body, &out); err != nil {
		return nil, err
	}
	return &out.Event, nil
}

// History returns the newest messages, oldest first within the page.
func (c *RoomClient) History(ctx context.Context, roomID string, beforeSeq int64, limit int) ([]core.Message, error) {
	path := fmt.Sprintf("/v2/rooms/%s/messages?limit=%d", url.PathEscape(roomID), limit)
	if beforeSeq > 0 {
		path += fmt.Sprintf("&before_seq=%d", beforeSeq)
	}
	var out struct {
		Messages []core.Message `json:"messages"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Messages, nil
}

// Search finds messages in one room.
func (c *RoomClient) Search(ctx context.Context, roomID, query string, limit int) ([]core.Message, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("limit", fmt.Sprintf("%d", limit))
	var out struct {
		Messages []core.Message `json:"messages"`
	}
	if err := c.do(ctx, http.MethodGet, "/v2/rooms/"+url.PathEscape(roomID)+"/search?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out.Messages, nil
}

// Read advances the read watermark.
func (c *RoomClient) Read(ctx context.Context, roomID string, seq int64) error {
	return c.do(ctx, http.MethodPost, "/v2/rooms/"+url.PathEscape(roomID)+"/read", map[string]any{"seq": seq}, nil)
}

// AddMember invites a member.
func (c *RoomClient) AddMember(ctx context.Context, roomID, memberID, displayName, role, memberType string) error {
	body := map[string]any{
		"member_id": memberID, "display_name": displayName,
		"role": role, "member_type": memberType,
	}
	return c.do(ctx, http.MethodPost, "/v2/rooms/"+url.PathEscape(roomID)+"/members", body, nil)
}

// Leave removes the caller from a room.
func (c *RoomClient) Leave(ctx context.Context, roomID string) error {
	return c.do(ctx, http.MethodPost, "/v2/rooms/"+url.PathEscape(roomID)+"/leave", nil, nil)
}

func (c *RoomClient) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.serverURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
