// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/onexstack/onexai/pkg/media"
	"github.com/onexstack/onexai/pkg/wshub"
)

// Client manages the WebSocket connection to oai-chat-apiserver.
type Client struct {
	serverURL string
	token     string

	conn   *websocket.Conn
	mu     sync.Mutex
	closed bool // guarded by mu; set only in Close()

	// OnFrame is called for every ServerFrame received from the server.
	OnFrame func(frame wshub.ServerFrame)
	// OnDisconnect is called when the connection drops (before reconnect).
	OnDisconnect func(err error)
	// OnReconnect is called after a successful reconnection.
	OnReconnect func()
}

// Dial connects to the server and starts the read loop.
func Dial(serverURL, token string) (*Client, error) {
	c := &Client{serverURL: serverURL, token: token}
	conn, err := c.dialConn()
	if err != nil {
		return nil, fmt.Errorf("WebSocket dial failed: %w", err)
	}
	c.conn = conn
	go c.readLoop()
	return c, nil
}

// dialConn builds the WebSocket URL and opens a new connection.
func (c *Client) dialConn() (*websocket.Conn, error) {
	u, err := url.Parse(c.serverURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server URL: %w", err)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = "/v1/ws"
	q := u.Query()
	q.Set("token", c.token)
	u.RawQuery = q.Encode()
	hdr := http.Header{"Authorization": {"Bearer " + c.token}}
	conn, resp, err := websocket.DefaultDialer.Dial(u.String(), hdr)
	if err != nil {
		// A 401 means the handshake got as far as this server and the token was
		// refused — an expired or re-keyed token, not a wrong address. Say so,
		// because "bad handshake" sends people looking for a dead server.
		if resp != nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return nil, fmt.Errorf("server rejected the token (%s) — run: harness chat login --server %s",
					resp.Status, c.serverURL)
			}
		}
		return nil, err
	}
	return conn, nil
}

func (c *Client) readLoop() {
	const maxBackoff = 30 * time.Second
	backoff := time.Second

	for {
		c.mu.Lock()
		conn := c.conn
		c.mu.Unlock()

		err := c.runRead(conn)
		conn.Close()

		c.mu.Lock()
		done := c.closed
		c.mu.Unlock()
		if done {
			return
		}

		if c.OnDisconnect != nil {
			c.OnDisconnect(err)
		}

		// Reconnect with exponential backoff.
		for {
			c.mu.Lock()
			done = c.closed
			c.mu.Unlock()
			if done {
				return
			}

			time.Sleep(backoff)
			if backoff < maxBackoff {
				backoff *= 2
			}

			newConn, dialErr := c.dialConn()
			if dialErr != nil {
				continue
			}

			c.mu.Lock()
			c.conn = newConn
			c.mu.Unlock()

			backoff = time.Second
			if c.OnReconnect != nil {
				c.OnReconnect()
			}
			break
		}
	}
}

// runRead runs the read loop for a single connection until it errors.
func (c *Client) runRead(conn *websocket.Conn) error {
	const readWait = 70 * time.Second
	conn.SetReadDeadline(time.Now().Add(readWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(readWait))
		return nil
	})
	// The server pings every ~54s to keep the connection alive. Reset the read
	// deadline on each ping and reply with a pong so the server's read deadline
	// stays alive too. Without this, the deadline set once above expires after
	// ~70s and the client silently drops a healthy connection (losing any message
	// that arrives during the reconnect gap).
	conn.SetPingHandler(func(appData string) error {
		conn.SetReadDeadline(time.Now().Add(readWait))
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
	})
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		var frame wshub.ServerFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			continue
		}
		if c.OnFrame != nil {
			c.OnFrame(frame)
		}
	}
}

// SendMessage sends a chat message to the given conversation. It returns a
// client-generated message id used to correlate the optimistic local message
// with the server ack / echo.
func (c *Client) SendMessage(convID, content string) (string, error) {
	return c.SendMessageWithImages(convID, content, nil)
}

// SendMessageWithImages sends a message carrying the images already uploaded
// through UploadAsset.
//
// The frame carries references, not bytes — see the note on UploadAsset for
// why an attachment is two steps. An empty content is allowed when there is at
// least one image: a picture sent on its own is a message, not an error.
func (c *Client) SendMessageWithImages(convID, content string, images []media.Ref) (string, error) {
	clientMsgID := uuid.NewString()
	payload, _ := json.Marshal(wshub.SendPayload{Content: content, Images: images, ClientMsgID: clientMsgID})
	return clientMsgID, c.send(wshub.ClientFrame{
		Type:    wshub.FrameTypeSend,
		ConvID:  convID,
		Payload: payload,
	})
}

// Subscribe tells the server to push new messages for the given conversation.
func (c *Client) Subscribe(convID string) error {
	payload, _ := json.Marshal(wshub.SubscribePayload{ConvID: convID})
	return c.send(wshub.ClientFrame{
		Type:    wshub.FrameTypeSubscribe,
		ConvID:  convID,
		Payload: payload,
	})
}

func (c *Client) send(frame wshub.ClientFrame) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.WriteMessage(websocket.TextMessage, raw)
}

// Close permanently closes the WebSocket connection (no reconnect).
func (c *Client) Close() error {
	c.mu.Lock()
	c.closed = true
	conn := c.conn
	c.mu.Unlock()
	return conn.Close()
}

// FetchCommands calls GET /v1/commands and returns available command names for
// tab completion in the TUI input box.
func (c *Client) FetchCommands(convID string) ([]string, error) {
	req, err := http.NewRequest(http.MethodGet, c.serverURL+"/v1/commands", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("commands request returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Commands []struct {
			Name string `json:"name"`
		} `json:"commands"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(result.Commands))
	for _, cmd := range result.Commands {
		if cmd.Name != "" {
			names = append(names, cmd.Name)
		}
	}
	return names, nil
}

// Conversation is the client-side representation of an IM conversation.
type Conversation struct {
	ID          string `json:"id"`
	Type        string `json:"type"` // "group" | "p2p" | "robot" | "platform"
	Name        string `json:"name"`
	Backend     string `json:"backend"`
	UnreadCount int    `json:"unread_count,omitempty"`
}

// HistoryMessage is a single historical message returned by GET /v1/history/:convID.
type HistoryMessage struct {
	ID          string `json:"id"`
	ConvID      string `json:"conv_id"`
	SenderID    string `json:"sender_id"`
	SenderName  string `json:"sender_name"`
	Content     string `json:"content"`
	ContentType string `json:"content_type,omitempty"`
	CreateTime  int64  `json:"create_time"`
	IsBot       bool   `json:"is_bot"`
}

// FetchHistory calls GET /v1/history/{convID} and returns recent messages.
func (c *Client) FetchHistory(convID string, limit int) ([]HistoryMessage, error) {
	url := fmt.Sprintf("%s/v1/history/%s?limit=%d", c.serverURL, convID, limit)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("history request returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Messages []HistoryMessage `json:"messages"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Messages, nil
}

// FetchImage calls GET /v1/images/{msgID} and returns the raw image bytes for
// an image message. The server resolves the image_key from its own cache and
// proxies the download from the IM backend.
func (c *Client) FetchImage(msgID string) ([]byte, error) {
	u := fmt.Sprintf("%s/v1/images/%s", c.serverURL, url.PathEscape(msgID))
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image request returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// Asset is an image stored on the backend, as POST /v1/assets returns it.
//
// The URL is the picture's address on the store; a client that already holds the
// bytes may prefer the image it sent, and one rendering a message uses the URL.
type Asset struct {
	AssetID  string `json:"asset_id"`
	URL      string `json:"url"`
	MimeType string `json:"mime_type"`
	Size     int64  `json:"size"`
	Width    int32  `json:"width"`
	Height   int32  `json:"height"`
	Name     string `json:"name"`
}

// UploadAsset calls POST /v1/assets and returns the stored image.
//
// # Why a client uploads before sending
//
// The send frame carries references, not bytes: a picture that travelled with
// every keystroke's socket would cost its size again on every retry, and the
// server resolves a reference once per turn instead of re-sending it. So an
// attachment is two steps — upload here, then send what came back — and this is
// the first of them.
func (c *Client) UploadAsset(filename, mimeType string, data []byte) (*Asset, error) {
	body, err := json.Marshal(map[string]string{
		"kind":     "image",
		"filename": filename,
		"mimeType": mimeType,
		"data":     base64.StdEncoding.EncodeToString(data),
	})
	if err != nil {
		return nil, err
	}

	u := c.serverURL + "/v1/assets"
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("asset upload returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(message)))
	}
	var out struct {
		Asset *Asset `json:"asset"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode asset: %w", err)
	}
	if out.Asset == nil {
		return nil, fmt.Errorf("asset upload returned no asset")
	}
	return out.Asset, nil
}

// FetchAssetContent calls GET /v1/assets/{assetID}/content and returns an
// image's bytes. It is the read half of UploadAsset, for a reference whose
// picture the client does not already hold.
func (c *Client) FetchAssetContent(assetID string) ([]byte, error) {
	u := fmt.Sprintf("%s/v1/assets/%s/content", c.serverURL, url.PathEscape(assetID))
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("asset content request returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// Member is a conversation member returned by GET /v1/members/:convID.
//
// UserID is the member's identity (a Lark user_id, or an app_id for a bot), the
// same field the server keys names by; it is not an open_id.
type Member struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
}

// FetchMembers calls GET /v1/members/{convID} and returns the member list.
// Returns an empty slice (no error) when the backend has no members for it.
func (c *Client) FetchMembers(convID string) ([]Member, error) {
	url := fmt.Sprintf("%s/v1/members/%s", c.serverURL, convID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("members request returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Members []Member `json:"members"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Members, nil
}

// SearchMessages calls GET /v1/search?q= and returns matching cached messages
// across all conversations.
func (c *Client) SearchMessages(query string, limit int) ([]HistoryMessage, error) {
	u := fmt.Sprintf("%s/v1/search?q=%s&limit=%d", c.serverURL, url.QueryEscape(query), limit)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search request returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Messages []HistoryMessage `json:"messages"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Messages, nil
}

// FetchConversations calls GET /v1/conversations and returns the list.
func FetchConversations(serverURL, token string) ([]Conversation, error) {
	req, err := http.NewRequest(http.MethodGet, serverURL+"/v1/conversations", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result []Conversation
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result, nil
}

// FetchConversations calls GET /v1/conversations on the client's server and
// returns the list. Used by the TUI to refresh the conversation list at runtime
// (e.g. after a conversation-changed event).
func (c *Client) FetchConversations() ([]Conversation, error) {
	return FetchConversations(c.serverURL, c.token)
}

// Agent is the client-side representation of an oai-agent-apiserver agent (a "robot"
// or a "platform" persona).
type Agent struct {
	Name        string            `json:"name"`
	DisplayName string            `json:"display_name"`
	Description string            `json:"description"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
}

// hasLabel reports whether the set carries the named label. Existence, not
// value: a Kubernetes label with an empty value is still a label.
func hasLabel(labels map[string]string, target string) bool {
	_, ok := labels[target]
	return ok
}

// AgentsToConversations maps a list of agents to virtual robot/platform
// conversations. An agent labelled "platform" is a platform persona; all others
// are robots. The built-in OneX agent is expected to arrive first (imserver
// sorts it first), so it stays at the top of the robot list.
func AgentsToConversations(agents []Agent) []Conversation {
	out := make([]Conversation, 0, len(agents))
	for _, a := range agents {
		kind := "robot"
		if hasLabel(a.Labels, "platform") {
			kind = "platform"
		}
		name := a.DisplayName
		if name == "" {
			name = a.Name
		}
		if name == "" {
			continue
		}
		out = append(out, Conversation{
			ID:   kind + ":" + a.Name,
			Type: kind,
			Name: name,
		})
	}
	return out
}

// FetchAgents calls GET /v1/agents and returns all agents (robots + platforms).
func (c *Client) FetchAgents() ([]Agent, error) {
	req, err := http.NewRequest(http.MethodGet, c.serverURL+"/v1/agents", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("agents request returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Agents []Agent `json:"agents"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Agents, nil
}
