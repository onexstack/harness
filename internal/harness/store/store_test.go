// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"path/filepath"
	"testing"
)

// openTest opens a store at a temp path and returns it plus a cleanup func.
func openTest(t *testing.T) (*Store, func()) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "harness.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return st, func() { _ = st.Close() }
}

func TestOpenIdempotent(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	// Migrations are idempotent; a second Open on the same path must succeed.
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Re-open is covered by openTest for a fresh path; here just ensure Open on
	// the already-migrated DB works.
	path := filepath.Join(t.TempDir(), "harness.db")
	s1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	_ = s2.Close()
}

func TestTokenCRUD(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	if _, err := st.GetToken("srv"); err != ErrNotFound {
		t.Fatalf("GetToken before put = %v, want ErrNotFound", err)
	}

	tok := &Token{Server: "srv", Token: "jwt", UserID: "u1", Name: "alice", ExpiresAt: 100}
	if err := st.PutToken(tok); err != nil {
		t.Fatalf("PutToken: %v", err)
	}
	got, err := st.GetToken("srv")
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}
	if got.Token != "jwt" || got.Name != "alice" || got.UserID != "u1" || got.ExpiresAt != 100 {
		t.Fatalf("got %+v", got)
	}

	if err := st.DeleteToken("srv"); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}
	if _, err := st.GetToken("srv"); err != ErrNotFound {
		t.Fatalf("GetToken after delete = %v, want ErrNotFound", err)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	cfg := &Config{Server: "http://x", Backend: "lark", ChatCmdsDir: "/tmp/cmds"}
	if err := st.PutConfig(cfg); err != nil {
		t.Fatalf("PutConfig: %v", err)
	}
	got, err := st.GetConfig()
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if got.Server != "http://x" || got.Backend != "lark" || got.ChatCmdsDir != "/tmp/cmds" {
		t.Fatalf("got %+v", got)
	}
}

func TestCodeSessions(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	if _, err := st.CreateCodeSession("编程 1", "sess-a", "/tmp/a"); err != nil {
		t.Fatalf("CreateCodeSession: %v", err)
	}
	if _, err := st.CreateCodeSession("编程 2", "", ""); err != nil {
		t.Fatalf("CreateCodeSession: %v", err)
	}
	sessions, err := st.ListCodeSessions()
	if err != nil {
		t.Fatalf("ListCodeSessions: %v", err)
	}
	if len(sessions) != 2 || sessions[0].Name != "编程 1" || sessions[1].Name != "编程 2" {
		t.Fatalf("sessions = %+v", sessions)
	}
	if sessions[0].ID == 0 || sessions[1].ID == 0 {
		t.Fatalf("expected non-zero IDs: %+v", sessions)
	}
	if sessions[0].SessionID != "sess-a" || sessions[0].WorkDir != "/tmp/a" {
		t.Fatalf("session binding not persisted: %+v", sessions[0])
	}

	// Rebinding is how "restart this entry" replaces a session Claude Code no
	// longer has; the entry keeps its name and id.
	if err := st.UpdateCodeSessionSession(sessions[0].ID, "sess-b", "/tmp/b"); err != nil {
		t.Fatalf("UpdateCodeSessionSession: %v", err)
	}
	sessions, err = st.ListCodeSessions()
	if err != nil {
		t.Fatalf("ListCodeSessions: %v", err)
	}
	if sessions[0].SessionID != "sess-b" || sessions[0].WorkDir != "/tmp/b" || sessions[0].Name != "编程 1" {
		t.Fatalf("rebind did not stick: %+v", sessions[0])
	}
}

func TestCodeSessionsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := st.CreateCodeSession("编程 1", "sess-a", "/tmp/a"); err != nil {
		t.Fatalf("CreateCodeSession: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	st2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	sessions, err := st2.ListCodeSessions()
	if err != nil {
		t.Fatalf("ListCodeSessions after reopen: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Name != "编程 1" {
		t.Fatalf("sessions = %+v", sessions)
	}
}

func TestInputHistory(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	for _, c := range []string{"a", "b", "c"} {
		if err := st.AddInputHistory("", c); err != nil {
			t.Fatalf("AddInputHistory(%q): %v", c, err)
		}
	}
	hist, err := st.ListInputHistory("", 2)
	if err != nil {
		t.Fatalf("ListInputHistory: %v", err)
	}
	// Returns the most recent 2, oldest-first within the window.
	if len(hist) != 2 || hist[0] != "b" || hist[1] != "c" {
		t.Fatalf("hist = %v", hist)
	}
}

func TestDraft(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	d, err := st.GetDraft("c1")
	if err != nil || d != "" {
		t.Fatalf("GetDraft empty = (%q, %v)", d, err)
	}
	if err := st.PutDraft("c1", "hello"); err != nil {
		t.Fatalf("PutDraft: %v", err)
	}
	d, err = st.GetDraft("c1")
	if err != nil || d != "hello" {
		t.Fatalf("GetDraft = (%q, %v)", d, err)
	}
	if err := st.DeleteDraft("c1"); err != nil {
		t.Fatalf("DeleteDraft: %v", err)
	}
	d, _ = st.GetDraft("c1")
	if d != "" {
		t.Fatalf("GetDraft after delete = %q", d)
	}
}

func TestShellHistory(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	for _, c := range []string{"cmd1", "cmd2", "cmd3"} {
		if err := st.AddShellCommand(c); err != nil {
			t.Fatalf("AddShellCommand(%q): %v", c, err)
		}
	}
	cmds, err := st.ListShellCommands(2)
	if err != nil {
		t.Fatalf("ListShellCommands: %v", err)
	}
	if len(cmds) != 2 || cmds[0] != "cmd2" || cmds[1] != "cmd3" {
		t.Fatalf("cmds = %v", cmds)
	}
}

func TestConversationsCache(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	convs := []Conversation{
		{ID: "g1", Type: "group", Name: "群", Backend: "lark", UnreadCount: 3},
		{ID: "p1", Type: "p2p", Name: "私聊", Backend: "lark", UnreadCount: 0},
	}
	if err := st.UpsertConversations(convs); err != nil {
		t.Fatalf("UpsertConversations: %v", err)
	}
	got, err := st.ListConversations()
	if err != nil {
		t.Fatalf("ListConversations: %v", err)
	}
	if len(got) != 2 || got[0].ID != "g1" || got[0].UnreadCount != 3 || got[1].ID != "p1" {
		t.Fatalf("got = %+v", got)
	}
}

func TestMessagesCache(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	msgs := []Message{
		{ID: "m1", ConvID: "c1", SenderName: "a", Content: "hi", CreateTime: 1},
		{ID: "m2", ConvID: "c1", SenderName: "b", Content: "yo", CreateTime: 2},
	}
	if err := st.UpsertMessages("c1", msgs); err != nil {
		t.Fatalf("UpsertMessages: %v", err)
	}
	got, err := st.ListMessages("c1", 10)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(got) != 2 || got[0].ID != "m1" || got[1].ID != "m2" {
		t.Fatalf("got = %+v", got)
	}

	// Limit returns the newest only.
	got, err = st.ListMessages("c1", 1)
	if err != nil || len(got) != 1 || got[0].ID != "m2" {
		t.Fatalf("limit got = %+v err=%v", got, err)
	}
}

func TestImageCache(t *testing.T) {
	st, closeFn := openTest(t)
	defer closeFn()

	if _, err := st.GetImage("img1"); err != ErrNotFound {
		t.Fatalf("GetImage before put = %v, want ErrNotFound", err)
	}
	if err := st.PutImage("img1", "c1", "image/png", []byte{1, 2, 3}); err != nil {
		t.Fatalf("PutImage: %v", err)
	}
	img, err := st.GetImage("img1")
	if err != nil {
		t.Fatalf("GetImage: %v", err)
	}
	if img.MsgID != "img1" || img.ConvID != "c1" || len(img.Data) != 3 || img.Size != 3 {
		t.Fatalf("img = %+v", img)
	}
}
