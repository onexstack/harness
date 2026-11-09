-- The chatroom's own schema. It deliberately does not reuse chat.session:
-- a room is a first-class entity, not a mirror of a Lark conversation.

CREATE SCHEMA IF NOT EXISTS chatroom;

CREATE TABLE IF NOT EXISTS chatroom.room (
    room_id        uuid        PRIMARY KEY,
    client_room_id text        NULL,
    name           text        NOT NULL,
    topic          text        NOT NULL DEFAULT '',
    visibility     text        NOT NULL DEFAULT 'private',
    join_policy    text        NOT NULL DEFAULT 'invite',
    owner_id       text        NOT NULL,
    ai_policy      jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    archived_at    timestamptz NULL
);

-- A retried create with the same client_room_id returns the original room.
CREATE UNIQUE INDEX IF NOT EXISTS ux_room_client
    ON chatroom.room (owner_id, client_room_id)
    WHERE client_room_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS chatroom.room_seq (
    room_id          uuid        PRIMARY KEY,
    last_seq         bigint      NOT NULL DEFAULT 0,
    last_message_seq bigint      NOT NULL DEFAULT 0,
    last_message_at  timestamptz NULL,
    last_preview     text        NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS chatroom.room_member (
    room_id          uuid        NOT NULL,
    member_id        text        NOT NULL,
    member_type      text        NOT NULL,
    display_name     text        NOT NULL DEFAULT '',
    role             text        NOT NULL DEFAULT 'member',
    notify_level     text        NOT NULL DEFAULT 'all',
    last_read_seq    bigint      NOT NULL DEFAULT 0,
    last_mention_seq bigint      NOT NULL DEFAULT 0,
    joined_at        timestamptz NOT NULL DEFAULT now(),
    left_at          timestamptz NULL,
    banned_at        timestamptz NULL,
    PRIMARY KEY (room_id, member_id)
);

CREATE INDEX IF NOT EXISTS ix_member_rooms
    ON chatroom.room_member (member_id, left_at);

CREATE TABLE IF NOT EXISTS chatroom.room_event (
    room_id         uuid        NOT NULL,
    seq             bigint      NOT NULL,
    type            text        NOT NULL,
    actor_id        text        NOT NULL,
    client_event_id text        NULL,
    payload         jsonb       NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, seq)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_client_event
    ON chatroom.room_event (room_id, actor_id, client_event_id)
    WHERE client_event_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ix_event_type
    ON chatroom.room_event (room_id, type, seq);

CREATE TABLE IF NOT EXISTS chatroom.room_message (
    room_id      uuid        NOT NULL,
    seq          bigint      NOT NULL,
    message_id   uuid        NOT NULL,
    sender_id    text        NOT NULL,
    sender_type  text        NOT NULL,
    sender_name  text        NOT NULL DEFAULT '',
    content_type text        NOT NULL DEFAULT 'text',
    content      text        NOT NULL DEFAULT '',
    attachments  jsonb       NOT NULL DEFAULT '[]'::jsonb,
    mentions     jsonb       NOT NULL DEFAULT '[]'::jsonb,
    reply_to     uuid        NULL,
    revision     int         NOT NULL DEFAULT 1,
    ai_run_id    uuid        NULL,
    edited_at     timestamptz NULL,
    deleted_at    timestamptz NULL,
    created_at    timestamptz NOT NULL,
    PRIMARY KEY (room_id, seq)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_message_id
    ON chatroom.room_message (message_id);

CREATE INDEX IF NOT EXISTS ix_message_created
    ON chatroom.room_message (room_id, created_at);

CREATE TABLE IF NOT EXISTS chatroom.room_reaction (
    room_id    uuid        NOT NULL,
    message_id uuid        NOT NULL,
    member_id  text        NOT NULL,
    emoji      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (message_id, member_id, emoji)
);

CREATE TABLE IF NOT EXISTS chatroom.room_ai_run (
    run_id             uuid        PRIMARY KEY,
    room_id            uuid        NOT NULL,
    trigger_seq        bigint      NOT NULL,
    trigger_message_id uuid        NOT NULL,
    agent_name         text        NOT NULL,
    stream_id          uuid        NOT NULL,
    status             text        NOT NULL,
    owner_instance     text        NOT NULL DEFAULT '',
    pending            jsonb       NULL,
    error              text        NULL,
    started_at         timestamptz NULL,
    ended_at           timestamptz NULL,
    UNIQUE (room_id, trigger_message_id, agent_name)
);
