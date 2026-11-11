// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	chatpkg "code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/core"
	"code.feizaonet.com/ai/harness/internal/harness/chatroom/wire"
)

// newCmdRoom returns the "room" command group. It speaks the REST surface of
// the /v2 chatroom, so a user can create a room, send and read without the TUI.
func newCmdRoom(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "room",
		Aliases: []string{"rooms"},
		Short:   "Create, join and use real-time chat rooms",
		Long: `Create, join and use real-time chat rooms.

The chatroom is served by oai-chat-apiserver on /v2 and requires a PostgreSQL
database. Run "harness chat login" once; the server is then read from the client
config.`,
	}
	cmd.PersistentFlags().StringVar(serverURL, "server", *serverURL, "oai-chat-apiserver URL")

	cmd.AddCommand(
		newCmdRoomList(ioStreams, serverURL),
		newCmdRoomCreate(ioStreams, serverURL),
		newCmdRoomChat(ioStreams, serverURL),
		newCmdRoomJoin(ioStreams, serverURL),
		newCmdRoomSend(ioStreams, serverURL),
		newCmdRoomHistory(ioStreams, serverURL),
		newCmdRoomSearch(ioStreams, serverURL),
		newCmdRoomInvite(ioStreams, serverURL),
		newCmdRoomLeave(ioStreams, serverURL),
	)
	return cmd
}

func roomClient(serverURL string) (*chatpkg.RoomClient, error) {
	if serverURL == "" {
		return nil, fmt.Errorf("no server configured — run: harness chat login --server <url>")
	}
	token, err := chatpkg.LoadToken(serverURL)
	if err != nil {
		return nil, fmt.Errorf("not logged in — run: harness chat login --server %s", serverURL)
	}
	return chatpkg.NewRoomClient(serverURL, token.Token), nil
}

func roomContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func newCmdRoomList(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List your rooms",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			rooms, err := client.ListRooms(ctx)
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(ioStreams.Out, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ROOM\tNAME\tUNREAD\tONLINE")
			for _, r := range rooms {
				fmt.Fprintf(tw, "%s\t%s\t%d\t%d\n", r.Room.RoomID, r.Room.Name, r.Unread, r.Online)
			}
			return tw.Flush()
		},
	}
}

func newCmdRoomCreate(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	var (
		name     string
		topic    string
		open     bool
		agents   []string
		clientID string
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a room",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			policy := core.JoinPolicyInvite
			if open {
				policy = core.JoinPolicyOpen
			}
			ctx, cancel := roomContext()
			defer cancel()
			room, err := client.CreateRoom(ctx, chatpkg.CreateRoomRequest{
				Name: name, Topic: topic, JoinPolicy: policy,
				AgentIDs: agents, ClientRoomID: clientID,
			})
			if err != nil {
				return err
			}
			fmt.Fprintln(ioStreams.Out, room.RoomID)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Room name (required)")
	cmd.Flags().StringVar(&topic, "topic", "", "Room topic")
	cmd.Flags().BoolVar(&open, "open", false, "Allow anyone to join")
	cmd.Flags().StringSliceVar(&agents, "agent", nil, "Agent names to add as members")
	cmd.Flags().StringVar(&clientID, "client-id", "", "Idempotency key for a retried create")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newCmdRoomJoin(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "join <room-id>",
		Short: "Join a room and print its latest messages",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			res, err := client.JoinRoom(ctx, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(ioStreams.Out, "%s (%s)\n", res.Room.Name, res.Room.RoomID)
			fmt.Fprintf(ioStreams.Out, "members=%d messages=%d high_watermark=%d\n",
				len(res.Members), len(res.Messages), res.HighWatermark)
			for _, message := range res.Messages {
				printRoomMessage(ioStreams, message)
			}
			return nil
		},
	}
}

func newCmdRoomSend(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "send <room-id> <text>...",
		Short: "Send a message",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			ev, err := client.Send(ctx, args[0], strings.Join(args[1:], " "), core.NewID())
			if err != nil {
				return err
			}
			fmt.Fprintf(ioStreams.Out, "seq=%d\n", ev.Seq)
			return nil
		},
	}
}

func newCmdRoomHistory(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	var limit int
	var before int64
	cmd := &cobra.Command{
		Use:   "history <room-id>",
		Short: "Print recent messages",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			msgs, err := client.History(ctx, args[0], before, limit)
			if err != nil {
				return err
			}
			for _, message := range msgs {
				printRoomMessage(ioStreams, message)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum messages")
	cmd.Flags().Int64Var(&before, "before", 0, "Only messages before this sequence")
	return cmd
}

func newCmdRoomSearch(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "search <room-id> <query>...",
		Short: "Search messages in a room",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			msgs, err := client.Search(ctx, args[0], strings.Join(args[1:], " "), limit)
			if err != nil {
				return err
			}
			for _, message := range msgs {
				printRoomMessage(ioStreams, message)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum matches")
	return cmd
}

func newCmdRoomInvite(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	var displayName, role, memberType string
	cmd := &cobra.Command{
		Use:   "invite <room-id> <member-id>",
		Short: "Add a human or agent to a room",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			if err := client.AddMember(ctx, args[0], args[1], displayName, role, memberType); err != nil {
				return err
			}
			fmt.Fprintf(ioStreams.Out, "added %s\n", args[1])
			return nil
		},
	}
	cmd.Flags().StringVar(&displayName, "name", "", "Display name")
	cmd.Flags().StringVar(&role, "role", core.RoleMember, "Role: member|admin")
	cmd.Flags().StringVar(&memberType, "type", core.MemberHuman, "Member type: human|agent")
	return cmd
}

func newCmdRoomLeave(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "leave <room-id>",
		Short: "Leave a room",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, cancel := roomContext()
			defer cancel()
			if err := client.Leave(ctx, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(ioStreams.Out, "left %s\n", args[0])
			return nil
		},
	}
}

func printRoomMessage(ioStreams genericiooptions.IOStreams, message core.Message) {
	content := message.Content
	if message.Deleted() {
		content = "[deleted]"
	}
	fmt.Fprintf(ioStreams.Out, "%6d %s: %s\n", message.Seq, message.SenderName, content)
}

// newCmdRoomChat is the interactive path: one WebSocket, lines from stdin
// become messages, and events are printed as they arrive.
func newCmdRoomChat(ioStreams genericiooptions.IOStreams, serverURL *string) *cobra.Command {
	var after int64
	cmd := &cobra.Command{
		Use:   "chat <room-id>",
		Short: "Enter a room and chat in real time",
		Long: `Enter a room and chat in real time.

Type a line and press Enter to send it. Incoming messages, edits, reactions,
typing and presence are printed as they arrive. /quit, /exit, Ctrl+C or Ctrl+D
leaves the room.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := roomClient(*serverURL)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()

			stream, err := client.OpenRoom(ctx, args[0], after)
			if err != nil {
				return err
			}
			defer stream.Close()

			frames := make(chan chatpkg.RoomFrame)
			go func() {
				defer close(frames)
				for {
					frame, err := stream.Read()
					if err != nil {
						return
					}
					select {
					case frames <- frame:
					case <-ctx.Done():
						return
					}
				}
			}()

			if ioStreams.In != nil {
				go readRoomInput(ctx, stop, ioStreams, stream)
			}

			for {
				select {
				case <-ctx.Done():
					return nil
				case frame, ok := <-frames:
					if !ok {
						if ctx.Err() != nil {
							return nil
						}
						return fmt.Errorf("connection closed")
					}
					printRoomFrame(ioStreams, frame)
				}
			}
		},
	}
	cmd.Flags().Int64Var(&after, "after", 0, "Only replay events after this sequence")
	return cmd
}

func readRoomInput(ctx context.Context, stop context.CancelFunc, ioStreams genericiooptions.IOStreams, stream *chatpkg.RoomStream) {
	scanner := bufio.NewScanner(ioStreams.In)
	fmt.Fprint(ioStreams.Out, "> ")
	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			fmt.Fprint(ioStreams.Out, "> ")
			continue
		}
		if line == "/quit" || line == "/exit" {
			stop()
			return
		}
		if err := stream.Send(line, core.NewID()); err != nil {
			fmt.Fprintln(ioStreams.ErrOut, "send:", err)
			stop()
			return
		}
		fmt.Fprint(ioStreams.Out, "> ")
	}
	stop()
}

func printRoomFrame(ioStreams genericiooptions.IOStreams, frame chatpkg.RoomFrame) {
	switch frame.Type {
	case wire.TypeSnapshot:
		var p wire.SnapshotPayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		fmt.Fprintf(ioStreams.Out, "--- %s (%s) ---\n", p.Room.Name, p.Room.RoomID)
		for _, message := range p.Messages {
			printRoomMessage(ioStreams, message)
		}
		fmt.Fprintf(ioStreams.Out, "--- %d members, watermark %d ---\n", len(p.Members), p.HighWatermark)
	case wire.TypeSyncBatch:
		var p wire.SyncBatchPayload
		if err := json.Unmarshal(frame.Payload, &p); err != nil {
			return
		}
		for _, ev := range p.Events {
			printRoomEvent(ioStreams, ev)
		}
	case wire.TypeEvent:
		var ev core.Event
		if err := json.Unmarshal(frame.Payload, &ev); err != nil {
			return
		}
		printRoomEvent(ioStreams, ev)
	case wire.TypeSignal:
		printRoomSignal(ioStreams, frame.Payload)
	case wire.TypeAck:
		var p wire.AckPayload
		if err := json.Unmarshal(frame.Payload, &p); err == nil {
			fmt.Fprintf(ioStreams.Out, "sent seq=%d\n", p.Seq)
		}
	case wire.TypeError:
		var p wire.ErrorPayload
		if err := json.Unmarshal(frame.Payload, &p); err == nil {
			fmt.Fprintf(ioStreams.ErrOut, "error: %s (%s)\n", p.Message, p.Code)
		}
	}
}

func printRoomEvent(ioStreams genericiooptions.IOStreams, ev core.Event) {
	switch ev.Type {
	case core.EventMessageCreated:
		var p core.MessageCreatedPayload
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return
		}
		content := p.Content
		if content == "" && len(p.Attachments) > 0 {
			content = "[image]"
		}
		fmt.Fprintf(ioStreams.Out, "%6d %s: %s\n", ev.Seq, p.SenderName, content)
	case core.EventMessageEdited:
		var p core.MessageEditedPayload
		if err := json.Unmarshal(ev.Payload, &p); err == nil {
			fmt.Fprintf(ioStreams.Out, "%6d [edited] %s\n", ev.Seq, p.Content)
		}
	case core.EventMessageDeleted:
		var p core.MessageDeletedPayload
		if err := json.Unmarshal(ev.Payload, &p); err == nil {
			fmt.Fprintf(ioStreams.Out, "%6d [deleted] %s\n", ev.Seq, p.MessageID)
		}
	case core.EventReactionAdded, core.EventReactionRemove:
		var p core.ReactionPayload
		if err := json.Unmarshal(ev.Payload, &p); err == nil {
			verb := "removed"
			if p.On {
				verb = "added"
			}
			fmt.Fprintf(ioStreams.Out, "%6d [reaction] %s %s\n", ev.Seq, p.Emoji, verb)
		}
	case core.EventMemberJoined, core.EventMemberLeft:
		var p core.MemberPayload
		if err := json.Unmarshal(ev.Payload, &p); err == nil {
			fmt.Fprintf(ioStreams.Out, "%6d [member] %s %s\n", ev.Seq, p.DisplayName, strings.TrimPrefix(string(ev.Type), "member."))
		}
	}
}

func printRoomSignal(ioStreams genericiooptions.IOStreams, raw json.RawMessage) {
	var sig wire.Signal
	if err := json.Unmarshal(raw, &sig); err != nil {
		return
	}
	payload, _ := json.Marshal(sig.Payload)
	switch sig.Kind {
	case wire.SignalTyping:
		var p wire.TypingSignal
		if json.Unmarshal(payload, &p) == nil && p.ExpiresAt > time.Now().UnixMilli() {
			fmt.Fprintf(ioStreams.Out, "\u2026 %s is typing\n", p.DisplayName)
		}
	case wire.SignalPresenceDelta:
		var p wire.PresenceDelta
		if json.Unmarshal(payload, &p) == nil {
			fmt.Fprintf(ioStreams.Out, "\u00b7 %s is %s\n", p.MemberID, p.Status)
		}
	case wire.SignalRead:
		var p wire.ReadSignal
		if json.Unmarshal(payload, &p) == nil {
			fmt.Fprintf(ioStreams.Out, "\u00b7 %s read to %d\n", p.MemberID, p.Seq)
		}
	}
}
