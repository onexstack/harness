// Copyright 2026 Lingfei Kong <colin404@foxmail.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package httpapi is the chatroom's REST surface. It is deliberately small: the
// WebSocket carries the interactive path, and REST exists for room management,
// initial pages and clients that cannot hold a socket.
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	corehttp "github.com/onexstack/onexstack/pkg/core"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/app"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/gateway"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/identity"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/errno"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// Handler serves the /v2 REST API.
type Handler struct {
	svc *app.Service
	hub *gateway.Hub
}

// New builds a handler. hub may be nil in a read-only deployment; online counts
// then stay at zero.
func New(svc *app.Service, hub *gateway.Hub) *Handler {
	return &Handler{svc: svc, hub: hub}
}

// Register mounts the routes on an authenticated group.
func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.GET("/rooms", h.listRooms)
	rg.POST("/rooms", h.createRoom)
	rg.GET("/rooms/:roomID", h.getRoom)
	rg.PATCH("/rooms/:roomID", h.updateRoom)
	rg.POST("/rooms/:roomID/join", h.joinRoom)
	rg.POST("/rooms/:roomID/messages", h.sendMessage)
	rg.GET("/rooms/:roomID/members", h.listMembers)
	rg.POST("/rooms/:roomID/members", h.addMember)
	rg.DELETE("/rooms/:roomID/members/:memberID", h.removeMember)
	rg.POST("/rooms/:roomID/leave", h.leave)
	rg.GET("/rooms/:roomID/messages", h.listMessages)
	rg.GET("/rooms/:roomID/events", h.listEvents)
	rg.GET("/rooms/:roomID/search", h.search)
	rg.POST("/rooms/:roomID/read", h.read)
}

type createRoomBody struct {
	Name         string          `json:"name"`
	Topic        string          `json:"topic"`
	Visibility   string          `json:"visibility"`
	JoinPolicy   string          `json:"join_policy"`
	ClientRoomID string          `json:"client_room_id"`
	AgentIDs     []string        `json:"agent_ids"`
	AIPolicy     json.RawMessage `json:"ai_policy"`
}

type updateRoomBody struct {
	Name       *string         `json:"name"`
	Topic      *string         `json:"topic"`
	JoinPolicy *string         `json:"join_policy"`
	AIPolicy   json.RawMessage `json:"ai_policy"`
}

type addMemberBody struct {
	MemberID    string `json:"member_id"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	MemberType  string `json:"member_type"`
}

type sendMessageBody struct {
	ClientEventID string            `json:"client_event_id"`
	ContentType   string            `json:"content_type"`
	Content       string            `json:"content"`
	Attachments   []core.Attachment `json:"attachments"`
	Mentions      []string          `json:"mentions"`
	ReplyTo       string            `json:"reply_to"`
}

func (h *Handler) listRooms(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	rooms, err := h.svc.Rooms(c.Request.Context(), actor)
	if err != nil {
		fail(c, err)
		return
	}
	if h.hub != nil {
		for i := range rooms {
			rooms[i].Online = len(h.hub.Online(rooms[i].Room.RoomID))
		}
	}
	corehttp.WriteResponse(c, gin.H{"rooms": rooms}, nil)
}

func (h *Handler) createRoom(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	var body createRoomBody
	if err := c.ShouldBindJSON(&body); err != nil {
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
		return
	}
	room, err := h.svc.CreateRoom(c.Request.Context(), actor, app.CreateRoomRequest{
		Name:         body.Name,
		Topic:        body.Topic,
		Visibility:   body.Visibility,
		JoinPolicy:   body.JoinPolicy,
		ClientRoomID: body.ClientRoomID,
		AgentIDs:     body.AgentIDs,
		AIPolicy:     body.AIPolicy,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"room": room})
}

func (h *Handler) getRoom(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	room, err := h.svc.Room(c.Request.Context(), actor, c.Param("roomID"))
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{"room": room}, nil)
}

func (h *Handler) updateRoom(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	var body updateRoomBody
	if err := c.ShouldBindJSON(&body); err != nil {
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
		return
	}
	if _, err := h.svc.UpdateRoom(c.Request.Context(), actor, c.Param("roomID"), body.Name, body.Topic, body.JoinPolicy, body.AIPolicy); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// joinRoom is the REST equivalent of the room.join frame. It exists for clients
// that cannot hold a WebSocket; the interactive path still joins over /v2/ws.
func (h *Handler) joinRoom(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	res, err := h.svc.Join(c.Request.Context(), actor, c.Param("roomID"), 0, 0)
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{
		"room":           res.Room,
		"viewer":         res.Viewer,
		"members":        res.Members,
		"messages":       res.Messages,
		"high_watermark": res.HighWatermark,
	}, nil)
}

// sendMessage is the REST equivalent of message.send.
func (h *Handler) sendMessage(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	var body sendMessageBody
	if err := c.ShouldBindJSON(&body); err != nil {
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
		return
	}
	ev, err := h.svc.Send(c.Request.Context(), actor, app.SendRequest{
		RoomID:        c.Param("roomID"),
		ClientEventID: body.ClientEventID,
		ContentType:   body.ContentType,
		Content:       body.Content,
		Attachments:   body.Attachments,
		Mentions:      body.Mentions,
		ReplyTo:       body.ReplyTo,
	})
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{"event": ev}, nil)
}

func (h *Handler) listMembers(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	members, err := h.svc.Members(c.Request.Context(), actor, c.Param("roomID"))
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{"members": members}, nil)
}

func (h *Handler) addMember(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	var body addMemberBody
	if err := c.ShouldBindJSON(&body); err != nil {
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
		return
	}
	if err := h.svc.AddMember(c.Request.Context(), actor, c.Param("roomID"), body.MemberID, body.DisplayName, body.Role, body.MemberType); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) removeMember(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	banned := c.Query("ban") == "true"
	if err := h.svc.RemoveMember(c.Request.Context(), actor, c.Param("roomID"), c.Param("memberID"), banned); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) leave(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	if err := h.svc.Leave(c.Request.Context(), actor, c.Param("roomID")); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) listMessages(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	before, _ := strconv.ParseInt(c.Query("before_seq"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	msgs, high, err := h.svc.History(c.Request.Context(), actor, c.Param("roomID"), before, limit)
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{"messages": msgs, "high_watermark": high}, nil)
}

func (h *Handler) listEvents(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	after, _ := strconv.ParseInt(c.Query("after_seq"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit"))
	res, err := h.svc.Sync(c.Request.Context(), actor, c.Param("roomID"), after, limit)
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{
		"events":         res.Events,
		"next_seq":       res.NextSeq,
		"high_watermark": res.HighWatermark,
		"has_more":       res.HasMore,
	}, nil)
}

func (h *Handler) search(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	msgs, err := h.svc.Search(c.Request.Context(), actor, c.Param("roomID"), c.Query("q"), limit)
	if err != nil {
		fail(c, err)
		return
	}
	corehttp.WriteResponse(c, gin.H{"messages": msgs}, nil)
}

func (h *Handler) read(c *gin.Context) {
	actor, ok := identity.Actor(c)
	if !ok {
		corehttp.WriteResponse(c, nil, errno.ErrUnauthenticated)
		return
	}
	var body struct {
		Seq int64 `json:"seq"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
		return
	}
	if err := h.svc.Read(c.Request.Context(), actor, c.Param("roomID"), body.Seq); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, core.ErrRoomNotFound), errors.Is(err, core.ErrMessageNotFound), errors.Is(err, core.ErrMemberNotFound):
		corehttp.WriteResponse(c, nil, errno.ErrNotFound.WithMessage("%s", err.Error()))
	case errors.Is(err, core.ErrNotMember), errors.Is(err, core.ErrForbidden):
		corehttp.WriteResponse(c, nil, errno.ErrPermissionDenied.WithMessage("%s", err.Error()))
	case errors.Is(err, core.ErrInvalidArgument), errors.Is(err, core.ErrRevisionConflict),
		errors.Is(err, core.ErrConflict), errors.Is(err, core.ErrLimitExceeded):
		corehttp.WriteResponse(c, nil, errno.ErrInvalidArgument.WithMessage("%s", err.Error()))
	default:
		corehttp.WriteResponse(c, nil, errno.ErrInternal.WithMessage("%s", err.Error()))
	}
}
