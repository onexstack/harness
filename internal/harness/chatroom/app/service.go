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

// Package app implements the chatroom use cases. It depends on ports only: a
// Store and a Broker. Authorisation lives here, next to the commands it guards,
// rather than in the transport.
package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/broker"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// Options are the application-level bounds.
type Options struct {
	SyncLimit    int
	HistoryLimit int
	MaxMembers   int
	MaxTextBytes int
	TypingTTL    time.Duration
	DefaultTail  int
}

// DefaultOptions returns the bounds used by a local deployment.
func DefaultOptions() Options {
	return Options{
		SyncLimit:    200,
		HistoryLimit: 200,
		MaxMembers:   500,
		MaxTextBytes: 32 << 10,
		TypingTTL:    6 * time.Second,
		DefaultTail:  50,
	}
}

func (o *Options) normalize() {
	d := DefaultOptions()
	if o.SyncLimit <= 0 {
		o.SyncLimit = d.SyncLimit
	}
	if o.HistoryLimit <= 0 {
		o.HistoryLimit = d.HistoryLimit
	}
	if o.MaxMembers <= 0 {
		o.MaxMembers = d.MaxMembers
	}
	if o.MaxTextBytes <= 0 {
		o.MaxTextBytes = d.MaxTextBytes
	}
	if o.TypingTTL <= 0 {
		o.TypingTTL = d.TypingTTL
	}
	if o.DefaultTail <= 0 {
		o.DefaultTail = d.DefaultTail
	}
}

// Service is the chatroom application service.
type Service struct {
	store  Store
	broker broker.Broker
	opts   Options
}

// New builds a Service.
func New(store Store, br broker.Broker, opts Options) *Service {
	opts.normalize()
	return &Service{store: store, broker: br, opts: opts}
}

// CreateRoom creates a room and its initial members. A repeated
// (owner, client_room_id) returns the original room, so a retried request
// cannot create a duplicate.
func (s *Service) CreateRoom(ctx context.Context, actor Actor, req CreateRoomRequest) (*core.Room, error) {
	if actor.ID == "" {
		return nil, core.ErrInvalidArgument
	}
	name := req.Name
	if isBlank(name) || len(name) > 256 {
		return nil, core.ErrInvalidArgument
	}
	visibility := req.Visibility
	if visibility == "" {
		visibility = core.VisibilityPrivate
	}
	if visibility != core.VisibilityPrivate && visibility != core.VisibilityPublic {
		return nil, core.ErrInvalidArgument
	}
	joinPolicy := req.JoinPolicy
	if joinPolicy == "" {
		joinPolicy = core.JoinPolicyInvite
	}
	if joinPolicy != core.JoinPolicyInvite && joinPolicy != core.JoinPolicyOpen {
		return nil, core.ErrInvalidArgument
	}

	if req.ClientRoomID != "" {
		existing, err := s.store.GetRoomByClientID(ctx, actor.ID, req.ClientRoomID)
		switch {
		case err == nil:
			return existing, nil
		case errors.Is(err, core.ErrRoomNotFound):
			// fall through and create
		default:
			return nil, err
		}
	}

	now := time.Now().UTC()
	room := core.Room{
		RoomID:       core.NewID(),
		Name:         name,
		Topic:        req.Topic,
		Visibility:   visibility,
		JoinPolicy:   joinPolicy,
		OwnerID:      actor.ID,
		AIPolicy:     req.AIPolicy,
		ClientRoomID: req.ClientRoomID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	members := []core.Member{{
		RoomID:      room.RoomID,
		MemberID:    actor.ID,
		MemberType:  actorKind(actor),
		DisplayName: displayName(actor),
		Role:        core.RoleOwner,
		NotifyLevel: core.NotifyAll,
		JoinedAt:    now,
	}}
	seen := map[string]struct{}{actor.ID: {}}
	for _, agentID := range req.AgentIDs {
		memberID := "agent:" + agentID
		if _, ok := seen[memberID]; ok {
			continue
		}
		seen[memberID] = struct{}{}
		members = append(members, core.Member{
			RoomID:      room.RoomID,
			MemberID:    memberID,
			MemberType:  core.MemberAgent,
			DisplayName: agentID,
			Role:        core.RoleMember,
			NotifyLevel: core.NotifyMention,
			JoinedAt:    now,
		})
	}

	if err := s.store.CreateRoom(ctx, room, members); err != nil {
		// A concurrent retry may have won the unique (owner, client_room_id)
		// race after our pre-check. Returning its room is the idempotent result.
		if req.ClientRoomID != "" {
			if existing, getErr := s.store.GetRoomByClientID(ctx, actor.ID, req.ClientRoomID); getErr == nil {
				return existing, nil
			}
		}
		return nil, err
	}
	return &room, nil
}

// Rooms lists the caller's rooms.
func (s *Service) Rooms(ctx context.Context, actor Actor) ([]core.RoomSummary, error) {
	if actor.ID == "" {
		return nil, core.ErrInvalidArgument
	}
	return s.store.ListRooms(ctx, actor.ID)
}

// Room returns one room the caller belongs to.
func (s *Service) Room(ctx context.Context, actor Actor, roomID string) (*core.Room, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, err
	}
	return s.store.GetRoom(ctx, roomID)
}

// Members lists a room's members. Membership is required even to read the
// roster: a private room's member list is not public metadata.
func (s *Service) Members(ctx context.Context, actor Actor, roomID string) ([]core.Member, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, err
	}
	return s.store.ListMembers(ctx, roomID)
}

// Join returns a bounded snapshot or a page of events, depending on the cursor.
//
// tail > 0 (or after_seq == 0) reads the recent messages from the read model.
// That is what keeps a first open cheap: replaying a room's entire event log to
// render its last fifty messages is work with no reader.
func (s *Service) Join(ctx context.Context, actor Actor, roomID string, afterSeq int64, tail int) (*JoinResult, error) {
	room, err := s.store.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	member, err := s.store.GetMember(ctx, roomID, actor.ID)
	if err != nil && !errors.Is(err, core.ErrMemberNotFound) {
		return nil, err
	}
	if err != nil || !member.Active() {
		if room.JoinPolicy != core.JoinPolicyOpen {
			return nil, core.ErrNotMember
		}
		if member != nil && member.BannedAt != nil {
			return nil, core.ErrForbidden
		}
		ev, appendErr := s.appendMember(ctx, roomID, actor, core.EventMemberJoined, core.MemberPayload{
			V:           core.PayloadVersion,
			MemberID:    actor.ID,
			MemberType:  actorKind(actor),
			DisplayName: displayName(actor),
			Role:        core.RoleMember,
			NotifyLevel: core.NotifyAll,
		})
		if appendErr != nil {
			return nil, appendErr
		}
		s.publish(ctx, *ev)
		member, err = s.store.GetMember(ctx, roomID, actor.ID)
		if err != nil {
			return nil, err
		}
	}
	if member.BannedAt != nil {
		return nil, core.ErrForbidden
	}

	high, err := s.store.LastSeq(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if afterSeq < 0 {
		afterSeq = 0
	}
	if tail <= 0 && afterSeq == 0 {
		tail = s.opts.DefaultTail
	}
	if tail > s.opts.HistoryLimit {
		tail = s.opts.HistoryLimit
	}

	result := &JoinResult{
		Room:          *room,
		Viewer:        *member,
		HighWatermark: high,
	}
	if tail > 0 {
		msgs, err := s.store.ListMessagesBefore(ctx, roomID, high+1, high, tail)
		if err != nil {
			return nil, err
		}
		result.Messages = msgs
		result.Snapshot = true
		result.NextSeq = high + 1
	} else {
		synced, err := s.sync(ctx, roomID, afterSeq, s.opts.SyncLimit)
		if err != nil {
			return nil, err
		}
		result.Events = synced.Events
		result.NextSeq = synced.NextSeq
		result.HasMore = synced.HasMore
	}
	members, err := s.store.ListMembers(ctx, roomID)
	if err != nil {
		return nil, err
	}
	result.Members = members
	return result, nil
}

// Sync returns durable events after a cursor.
func (s *Service) Sync(ctx context.Context, actor Actor, roomID string, afterSeq int64, limit int) (*SyncResult, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, err
	}
	if afterSeq < 0 {
		afterSeq = 0
	}
	if limit <= 0 || limit > s.opts.SyncLimit {
		limit = s.opts.SyncLimit
	}
	return s.sync(ctx, roomID, afterSeq, limit)
}

func (s *Service) sync(ctx context.Context, roomID string, afterSeq int64, limit int) (*SyncResult, error) {
	high, err := s.store.LastSeq(ctx, roomID)
	if err != nil {
		return nil, err
	}
	events, err := s.store.ListEventsAfter(ctx, roomID, afterSeq, high, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(events) > limit
	if hasMore {
		events = events[:limit]
	}
	next := high + 1
	if hasMore && len(events) > 0 {
		next = events[len(events)-1].Seq + 1
	}
	return &SyncResult{
		Events:        events,
		NextSeq:       next,
		HighWatermark: high,
		HasMore:       hasMore,
	}, nil
}

// History returns an upward page of messages.
func (s *Service) History(ctx context.Context, actor Actor, roomID string, beforeSeq int64, limit int) ([]core.Message, int64, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, 0, err
	}
	high, err := s.store.LastSeq(ctx, roomID)
	if err != nil {
		return nil, 0, err
	}
	if beforeSeq <= 0 || beforeSeq > high+1 {
		beforeSeq = high + 1
	}
	if limit <= 0 {
		limit = s.opts.DefaultTail
	}
	if limit > s.opts.HistoryLimit {
		limit = s.opts.HistoryLimit
	}
	msgs, err := s.store.ListMessagesBefore(ctx, roomID, beforeSeq, high, limit)
	return msgs, high, err
}

// Send appends a message. The client event id makes a retry idempotent.
func (s *Service) Send(ctx context.Context, actor Actor, req SendRequest) (*core.Event, error) {
	if _, err := s.requireMember(ctx, actor, req.RoomID); err != nil {
		return nil, err
	}
	content := req.Content
	if isBlank(content) && len(req.Attachments) == 0 {
		return nil, core.ErrInvalidArgument
	}
	if len(content) > s.opts.MaxTextBytes {
		return nil, core.ErrLimitExceeded
	}
	contentType := req.ContentType
	if contentType == "" {
		if content == "" {
			contentType = "image"
		} else {
			contentType = "text"
		}
	}

	if req.ReplyTo != "" {
		parent, err := s.store.GetMessage(ctx, req.RoomID, req.ReplyTo)
		if err != nil {
			return nil, err
		}
		if parent.Deleted() {
			return nil, core.ErrInvalidArgument
		}
	}

	payload := core.MessageCreatedPayload{
		V:           core.PayloadVersion,
		MessageID:   core.NewID(),
		SenderID:    actor.ID,
		SenderType:  actorKind(actor),
		SenderName:  displayName(actor),
		ContentType: contentType,
		Content:     content,
		Attachments: req.Attachments,
		Mentions:    dedupe(req.Mentions),
		ReplyTo:     req.ReplyTo,
	}
	ev, err := s.store.Append(ctx, core.AppendCommand{
		RoomID:        req.RoomID,
		ActorID:       actor.ID,
		ClientEventID: req.ClientEventID,
		Type:          core.EventMessageCreated,
		Payload:       payload,
	})
	if err != nil {
		return nil, err
	}
	s.publish(ctx, *ev)
	return ev, nil
}

// Edit replaces a message's content. Only its sender may edit it, and the
// revision must match the one the client saw.
func (s *Service) Edit(ctx context.Context, actor Actor, req EditRequest) (*core.Event, error) {
	if _, err := s.requireMember(ctx, actor, req.RoomID); err != nil {
		return nil, err
	}
	message, err := s.store.GetMessage(ctx, req.RoomID, req.MessageID)
	if err != nil {
		return nil, err
	}
	if message.Deleted() {
		return nil, core.ErrInvalidArgument
	}
	if message.SenderID != actor.ID {
		return nil, core.ErrForbidden
	}
	if req.Revision != message.Revision {
		return nil, core.ErrRevisionConflict
	}
	if isBlank(req.Content) && len(req.Attachments) == 0 {
		return nil, core.ErrInvalidArgument
	}
	now := time.Now().UTC()
	payload := core.MessageEditedPayload{
		V:           core.PayloadVersion,
		MessageID:   req.MessageID,
		Revision:    message.Revision + 1,
		Content:     req.Content,
		Attachments: req.Attachments,
		EditedAt:    now,
	}
	ev, err := s.store.Append(ctx, core.AppendCommand{
		RoomID:  req.RoomID,
		ActorID: actor.ID,
		Type:    core.EventMessageEdited,
		Payload: payload,
	})
	if err != nil {
		return nil, err
	}
	s.publish(ctx, *ev)
	return ev, nil
}

// Delete retracts a message. The sender, a room admin or a platform admin may
// do it; the revision guards against deleting a message that changed shape
// since the client last saw it.
func (s *Service) Delete(ctx context.Context, actor Actor, roomID, messageID string, revision int) (*core.Event, error) {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return nil, err
	}
	message, err := s.store.GetMessage(ctx, roomID, messageID)
	if err != nil {
		return nil, err
	}
	if !canAdmin(actor, member) && message.SenderID != actor.ID {
		return nil, core.ErrForbidden
	}
	if revision != 0 && revision != message.Revision {
		return nil, core.ErrRevisionConflict
	}
	now := time.Now().UTC()
	payload := core.MessageDeletedPayload{
		V:         core.PayloadVersion,
		MessageID: messageID,
		Revision:  message.Revision + 1,
		DeletedAt: now,
	}
	ev, err := s.store.Append(ctx, core.AppendCommand{
		RoomID:  roomID,
		ActorID: actor.ID,
		Type:    core.EventMessageDeleted,
		Payload: payload,
	})
	if err != nil {
		return nil, err
	}
	s.publish(ctx, *ev)
	return ev, nil
}

// React toggles one emoji reaction.
func (s *Service) React(ctx context.Context, actor Actor, roomID, messageID, emoji string, on bool) (*core.Event, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, err
	}
	if isBlank(emoji) || len(emoji) > 64 {
		return nil, core.ErrInvalidArgument
	}
	message, err := s.store.GetMessage(ctx, roomID, messageID)
	if err != nil {
		return nil, err
	}
	if message.Deleted() {
		return nil, core.ErrInvalidArgument
	}
	eventType := core.EventReactionRemove
	if on {
		eventType = core.EventReactionAdded
	}
	ev, err := s.store.Append(ctx, core.AppendCommand{
		RoomID:  roomID,
		ActorID: actor.ID,
		Type:    eventType,
		Payload: core.ReactionPayload{V: core.PayloadVersion, MessageID: messageID, Emoji: emoji, On: on},
	})
	if err != nil {
		return nil, err
	}
	s.publish(ctx, *ev)
	return ev, nil
}

// Search finds messages in one room. The room scope is enforced here rather
// than by the caller, so a search can never cross a membership boundary.
func (s *Service) Search(ctx context.Context, actor Actor, roomID, query string, limit int) ([]core.Message, error) {
	if _, err := s.requireMember(ctx, actor, roomID); err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, core.ErrInvalidArgument
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	return s.store.SearchMessages(ctx, roomID, query, limit)
}

// Read advances the caller's read watermark. It is monotonic: a stale report
// from a background tab cannot unread messages.
func (s *Service) Read(ctx context.Context, actor Actor, roomID string, seq int64) error {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return err
	}
	high, err := s.store.LastSeq(ctx, roomID)
	if err != nil {
		return err
	}
	if seq > high {
		seq = high
	}
	if seq <= 0 || seq <= member.LastReadSeq {
		return nil
	}
	if err := s.store.AdvanceRead(ctx, roomID, actor.ID, seq); err != nil {
		return err
	}
	s.signal(ctx, wire.Signal{Kind: wire.SignalRead, RoomID: roomID, Payload: wire.ReadSignal{MemberID: actor.ID, Seq: seq}})
	return nil
}

// Typing broadcasts an ephemeral typing indicator.
func (s *Service) Typing(ctx context.Context, actor Actor, roomID string, on bool) error {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return err
	}
	expires := time.Now().Add(s.opts.TypingTTL)
	if !on {
		// An explicit stop expires immediately; clients remove the indicator.
		expires = time.Now()
	}
	s.signal(ctx, wire.Signal{Kind: wire.SignalTyping, RoomID: roomID, Payload: wire.TypingSignal{
		MemberID:    actor.ID,
		DisplayName: member.DisplayName,
		ExpiresAt:   expires.UnixMilli(),
	}})
	return nil
}

// Leave removes the caller from a room. The owner cannot leave: a room with no
// owner has no one who can manage it, and ownership transfer is not part of v1.
func (s *Service) Leave(ctx context.Context, actor Actor, roomID string) error {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return err
	}
	if member.Role == core.RoleOwner {
		return core.ErrForbidden
	}
	ev, err := s.appendMember(ctx, roomID, actor, core.EventMemberLeft, core.MemberPayload{
		V:           core.PayloadVersion,
		MemberID:    actor.ID,
		MemberType:  actorKind(actor),
		DisplayName: displayName(actor),
		Role:        core.RoleMember,
	})
	if err != nil {
		return err
	}
	s.publish(ctx, *ev)
	return nil
}

// AddMember invites a human or agent. A platform admin may invite into any room.
func (s *Service) AddMember(ctx context.Context, actor Actor, roomID, memberID, displayName, role string, memberType string) error {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return err
	}
	if !canAdmin(actor, member) {
		return core.ErrForbidden
	}
	if isBlank(memberID) {
		return core.ErrInvalidArgument
	}
	if memberType == "" {
		memberType = core.MemberHuman
	}
	if memberType != core.MemberHuman && memberType != core.MemberAgent {
		return core.ErrInvalidArgument
	}
	if role == "" {
		role = core.RoleMember
	}
	if role != core.RoleMember && role != core.RoleAdmin {
		return core.ErrInvalidArgument
	}
	members, err := s.store.ListMembers(ctx, roomID)
	if err != nil {
		return err
	}
	if len(members) >= s.opts.MaxMembers {
		return core.ErrLimitExceeded
	}
	if existing, err := s.store.GetMember(ctx, roomID, memberID); err == nil && existing.Active() {
		return core.ErrConflict
	}
	if displayName == "" {
		displayName = memberID
	}
	ev, err := s.appendMember(ctx, roomID, actor, core.EventMemberJoined, core.MemberPayload{
		V:           core.PayloadVersion,
		MemberID:    memberID,
		MemberType:  memberType,
		DisplayName: displayName,
		Role:        role,
		NotifyLevel: core.NotifyAll,
	})
	if err != nil {
		return err
	}
	s.publish(ctx, *ev)
	return nil
}

// RemoveMember removes or bans a member. The owner cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, roomID, memberID string, banned bool) error {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return err
	}
	if !canAdmin(actor, member) {
		return core.ErrForbidden
	}
	room, err := s.store.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if memberID == room.OwnerID {
		return core.ErrForbidden
	}
	target, err := s.store.GetMember(ctx, roomID, memberID)
	if err != nil {
		return err
	}
	if !target.Active() {
		return nil
	}
	ev, err := s.appendMember(ctx, roomID, actor, core.EventMemberLeft, core.MemberPayload{
		V:           core.PayloadVersion,
		MemberID:    memberID,
		MemberType:  target.MemberType,
		DisplayName: target.DisplayName,
		Role:        target.Role,
		Banned:      banned,
	})
	if err != nil {
		return err
	}
	s.publish(ctx, *ev)
	return nil
}

// UpdateRoom changes room metadata. Only the owner or a platform admin may do
// it.
func (s *Service) UpdateRoom(ctx context.Context, actor Actor, roomID string, name, topic, joinPolicy *string, aiPolicy []byte) (*core.Event, error) {
	member, err := s.requireMember(ctx, actor, roomID)
	if err != nil {
		return nil, err
	}
	if member.Role != core.RoleOwner && !actor.IsAdmin {
		return nil, core.ErrForbidden
	}
	if joinPolicy != nil && *joinPolicy != core.JoinPolicyInvite && *joinPolicy != core.JoinPolicyOpen {
		return nil, core.ErrInvalidArgument
	}
	if name != nil && isBlank(*name) {
		return nil, core.ErrInvalidArgument
	}
	payload := core.RoomUpdatedPayload{V: core.PayloadVersion, Name: name, Topic: topic, JoinPolicy: joinPolicy, AIPolicy: aiPolicy}
	ev, err := s.store.Append(ctx, core.AppendCommand{
		RoomID:  roomID,
		ActorID: actor.ID,
		Type:    core.EventRoomUpdated,
		Payload: payload,
	})
	if err != nil {
		return nil, err
	}
	s.publish(ctx, *ev)
	return ev, nil
}

func (s *Service) requireMember(ctx context.Context, actor Actor, roomID string) (*core.Member, error) {
	if actor.ID == "" || roomID == "" {
		return nil, core.ErrInvalidArgument
	}
	member, err := s.store.GetMember(ctx, roomID, actor.ID)
	if errors.Is(err, core.ErrMemberNotFound) {
		return nil, core.ErrNotMember
	}
	if err != nil {
		return nil, err
	}
	if member.BannedAt != nil {
		return nil, core.ErrForbidden
	}
	if !member.Active() {
		return nil, core.ErrNotMember
	}
	return member, nil
}

func (s *Service) appendMember(ctx context.Context, roomID string, actor Actor, eventType core.EventType, payload core.MemberPayload) (*core.Event, error) {
	return s.store.Append(ctx, core.AppendCommand{
		RoomID:  roomID,
		ActorID: actor.ID,
		Type:    eventType,
		Payload: payload,
	})
}

func (s *Service) publish(ctx context.Context, ev core.Event) {
	if err := s.broker.Publish(ctx, ev); err != nil {
		// The event is already committed. Broadcast failure is a latency
		// problem, not a data problem: the client's next sync recovers it.
		slog.WarnContext(ctx, "chatroom: broadcast failed", "room_id", ev.RoomID, "seq", ev.Seq, "error", err)
	}
}

func (s *Service) signal(ctx context.Context, sig wire.Signal) {
	if err := s.broker.PublishSignal(ctx, sig); err != nil {
		slog.WarnContext(ctx, "chatroom: signal broadcast failed", "room_id", sig.RoomID, "kind", sig.Kind, "error", err)
	}
}

func canAdmin(actor Actor, member *core.Member) bool {
	return actor.IsAdmin || member.Role == core.RoleOwner || member.Role == core.RoleAdmin
}

func actorKind(actor Actor) string {
	if actor.Kind == core.MemberAgent {
		return core.MemberAgent
	}
	return core.MemberHuman
}

func displayName(actor Actor) string {
	if actor.Name != "" {
		return actor.Name
	}
	return actor.ID
}

// isBlank reports whether s is empty or whitespace-only. User-supplied names
// and message bodies are rejected at the trust boundary when they carry only
// whitespace; this is validation, not normalization.
func isBlank(s string) bool {
	// harness:ignore code-quality-r04: whitespace-only user input is invalid
	return strings.TrimSpace(s) == ""
}

func dedupe(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
