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

package pg_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/onexstack/onexstack/pkg/store/where"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"code.feizaonet.com/ai/harness/internal/harness/chatroom/store/pg"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
)

// TestConcurrentAppendIsOrderedAndIdempotent runs against a real PostgreSQL.
// It is skipped unless CHATROOM_TEST_PG_DSN is set, so the default test run
// needs no database.
func TestConcurrentAppendIsOrderedAndIdempotent(t *testing.T) {
	dsn := os.Getenv("CHATROOM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set CHATROOM_TEST_PG_DSN to run the PostgreSQL integration test")
	}
	ctx := context.Background()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	store, err := pg.New(db)
	require.NoError(t, err)
	require.NoError(t, store.Migrate(ctx))

	now := time.Now().UTC()
	room := core.Room{
		RoomID: core.NewID(), Name: "concurrency", Visibility: core.VisibilityPrivate,
		JoinPolicy: core.JoinPolicyInvite, OwnerID: "u1", CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, store.CreateRoom(ctx, room, []core.Member{{
		RoomID: room.RoomID, MemberID: "u1", MemberType: core.MemberHuman,
		DisplayName: "Colin", Role: core.RoleOwner, NotifyLevel: core.NotifyAll, JoinedAt: now,
	}}))
	rooms, err := store.ListRooms(ctx, "u1")
	require.NoError(t, err)
	require.Len(t, rooms, 1)
	require.Equal(t, room.RoomID, rooms[0].Room.RoomID)
	require.Equal(t, "concurrency", rooms[0].Room.Name)

	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM chatroom.room_reaction WHERE room_id = ?`,
			`DELETE FROM chatroom.room_message WHERE room_id = ?`,
			`DELETE FROM chatroom.room_event WHERE room_id = ?`,
			`DELETE FROM chatroom.room_member WHERE room_id = ?`,
			`DELETE FROM chatroom.room_seq WHERE room_id = ?`,
			`DELETE FROM chatroom.room WHERE room_id = ?`,
		} {
			db.Exec(q, room.RoomID)
		}
	})

	start, err := store.LastSeq(ctx, room.RoomID)
	require.NoError(t, err)
	require.EqualValues(t, 0, start, "a new room must start at sequence zero")

	const writers = 40
	seqs := make([]int64, writers)
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ev, err := store.Append(ctx, core.AppendCommand{
				RoomID: room.RoomID, ActorID: "u1", ClientEventID: fmt.Sprintf("c-%d", i),
				Type: core.EventMessageCreated,
				Payload: core.MessageCreatedPayload{
					V: 1, MessageID: core.NewID(), SenderID: "u1", SenderType: core.MemberHuman,
					SenderName: "Colin", ContentType: "text", Content: fmt.Sprintf("m-%d", i),
				},
			})
			if err != nil {
				errs[i] = err
				return
			}
			seqs[i] = ev.Seq
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	seqForC0 := seqs[0]
	slices.Sort(seqs)
	for i := 1; i < len(seqs); i++ {
		require.NotEqual(t, seqs[i-1], seqs[i], "sequence numbers must be unique")
	}
	require.EqualValues(t, seqs[0], 1)
	require.EqualValues(t, seqs[len(seqs)-1], writers)

	// A retry returns the original sequence and consumes no new one.
	dup, err := store.Append(ctx, core.AppendCommand{
		RoomID: room.RoomID, ActorID: "u1", ClientEventID: "c-0",
		Type: core.EventMessageCreated,
		Payload: core.MessageCreatedPayload{
			V: 1, MessageID: core.NewID(), SenderID: "u1", SenderType: core.MemberHuman,
			SenderName: "Colin", ContentType: "text", Content: "retry",
		},
	})
	require.NoError(t, err)
	require.Equal(t, seqForC0, dup.Seq)
	last, err := store.LastSeq(ctx, room.RoomID)
	require.NoError(t, err)
	require.EqualValues(t, writers, last)

	events, err := store.ListEventsAfter(ctx, room.RoomID, 0, last, 100)
	require.NoError(t, err)
	require.Len(t, events, writers)
	for i, ev := range events {
		require.EqualValues(t, i+1, ev.Seq, "events must come back in sequence order")
	}

	hits, err := store.SearchMessages(ctx, room.RoomID, "m-1", 100)
	require.NoError(t, err)
	require.NotEmpty(t, hits)
	for _, message := range hits {
		require.Contains(t, message.Content, "m-1")
	}
}

// TestStandardTableSurface exercises the per-table standard surface against a
// real PostgreSQL. It shares the CHATROOM_TEST_PG_DSN gate with the concurrency
// test: the SQL is PG-specific (uuid/jsonb and ::text casts), so SQLite cannot
// stand in for it.
func TestStandardTableSurface(t *testing.T) {
	dsn := os.Getenv("CHATROOM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("set CHATROOM_TEST_PG_DSN to run the PostgreSQL integration test")
	}
	ctx := context.Background()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	store, err := pg.New(db)
	require.NoError(t, err)
	require.NoError(t, store.Migrate(ctx))

	now := time.Now().UTC()
	room := core.Room{
		RoomID: core.NewID(), Name: "std-surface", Visibility: core.VisibilityPrivate,
		JoinPolicy: core.JoinPolicyInvite, OwnerID: "u1", CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, store.Rooms().Create(ctx, &room))
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM chatroom.room_seq WHERE room_id = ?`,
			`DELETE FROM chatroom.room WHERE room_id = ?`,
		} {
			db.Exec(q, room.RoomID)
		}
	})

	got, err := store.Rooms().Get(ctx, where.F("room_id", room.RoomID))
	require.NoError(t, err)
	require.Equal(t, "std-surface", got.Name)

	total, rooms, err := store.Rooms().List(ctx, where.F("owner_id", "u1"))
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))
	require.NotEmpty(t, rooms)

	got.Name = "std-surface-edited"
	require.NoError(t, store.Rooms().Update(ctx, got))
	got, err = store.Rooms().Get(ctx, where.F("room_id", room.RoomID))
	require.NoError(t, err)
	require.Equal(t, "std-surface-edited", got.Name)

	require.NoError(t, store.Members().Create(ctx, &core.Member{
		RoomID: room.RoomID, MemberID: "u1", MemberType: core.MemberHuman,
		Role: core.RoleOwner, JoinedAt: now,
	}))
	_, err = store.Events().Append(ctx, core.AppendCommand{
		RoomID: room.RoomID, ActorID: "u1", Type: core.EventMessageCreated,
		Payload: core.MessageCreatedPayload{
			V: core.PayloadVersion, MessageID: core.NewID(), SenderID: "u1",
			SenderType: core.MemberHuman, ContentType: "text", Content: "hello",
		},
	})
	require.NoError(t, err)

	seq, err := store.RoomSeqs().LastSeq(ctx, room.RoomID)
	require.NoError(t, err)
	require.EqualValues(t, 1, seq)

	// The room delete must take its child rows with it: the schema has no
	// foreign keys, so an orphaned member/event/message would otherwise persist.
	require.NoError(t, store.Rooms().Delete(ctx, where.F("room_id", room.RoomID)))
	_, err = store.Rooms().Get(ctx, where.F("room_id", room.RoomID))
	require.Error(t, err)
	for _, table := range []string{
		"chatroom.room", "chatroom.room_seq", "chatroom.room_member",
		"chatroom.room_event", "chatroom.room_message", "chatroom.room_reaction",
		"chatroom.room_ai_run",
	} {
		var count int64
		require.NoError(t, db.Table(table).Where("room_id = ?", room.RoomID).Count(&count).Error)
		require.Zero(t, count, "%s still has rows for the deleted room", table)
	}
}
