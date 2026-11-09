# PRD: Lark Bot Session Lifecycle Events

## Introduction
`internal/botserver/handler/bot.go` currently handles only `im.message.receive_v1` and `card.action.trigger`. This PRD adds handlers for Lark chat-membership lifecycle events so the `SessionM` (`chat.session`) records stay in sync with the bot's actual presence: a session is created when the bot joins a group or a user opens a P2P chat, and removed when the bot leaves a group or the group is disbanded. Implementation should follow the existing lean handler style — register the event, parse it, and delegate to the session store — without defensive programming that bloats the code.

### US-001: Create session record when the bot is added to a group
**Status:** done
**Priority:** 1
**Description:** As a group member, I want the bot to persist a session when it is added to a group chat, so that subsequent group interactions have a stable session context.

**Acceptance Criteria:**
- [x] Register the `im.chat.member.bot.added_v1` event in both the webhook handler map (`webhookEventHandlers`) and the WebSocket dispatcher (`OnP2ChatMemberBotAddedV1`).
- [x] On the event, create a `SessionM` record with `SessionID` = the group `chat_id` and `SessionType` = `normal_group`.
- [x] Reuse the existing dispatch style (parse → log → delegate) so a duplicate event does not create a duplicate session.

### US-002: Delete the session record when the bot is removed or the group is disbanded
**Status:** done
**Commit:** 2dfa962
**Completed:** 2026-08-24 20:17
**Priority:** 2
**Description:** As an operator, I want the bot to remove the session record when it is removed from a group or the group is disbanded, so that stale sessions do not linger.

**Acceptance Criteria:**
- [x] Register the `im.chat.member.bot.deleted_v1` event in the webhook handler map and the WebSocket dispatcher (`OnP2ChatMemberBotDeletedV1`).
- [x] Register the `im.chat.disbanded_v1` event in the webhook handler map and the WebSocket dispatcher (`OnP2ChatDisbandedV1`).
- [x] On either event, delete the `SessionM` record whose `SessionID` equals the event `chat_id`.
- [x] Deletion is idempotent: no error is surfaced when no matching session exists.

### US-003: Upsert a session record when a user enters a P2P chat with the bot
**Status:** done
**Commit:** 2dfa962
**Completed:** 2026-08-24 20:17
**Priority:** 1
**Description:** As a user, I want the bot to create or reuse my P2P session when I open a conversation with it, so that my direct-chat context is available from the first interaction.

**Acceptance Criteria:**
- [x] Register the `im.chat.access_event.bot_p2p_chat_entered_v1` event in the webhook handler map and the WebSocket dispatcher (`OnP2ChatAccessEventBotP2pChatEnteredV1`).
- [x] Upsert a `SessionM` record keyed by the operator's open_id (consistent with how P2P sessions are keyed by `session_id` = user open_id elsewhere), with `SessionType` = `private_chat`.
- [x] If a session for that user already exists, the upsert does not create a duplicate and does not fail.
