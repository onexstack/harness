// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package chat provides the interactive chat shell / TUI command for harness.
package chat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/onexstack/onexstack/pkg/ptr"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	chatpkg "code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chat/commands"
	"code.feizaonet.com/ai/harness/internal/harness/chat/tui"
	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/shell"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

var chatExample = templates.Examples(`
		# Enter interactive shell mode with command auto-completion (no server)
		harness chat

		# Connect to oai-chat-apiserver and launch the TUI chat client
		harness chat --server http://localhost:9180

		# Login to oai-chat-apiserver first (the port is the server's
		# insecure.addr, not the MCP server's 8081)
		harness chat login --server http://localhost:9180 --user admin --password admin123`)

// NewCmdChat returns a cobra command that launches the interactive chat shell or TUI.
func NewCmdChat(f cmdutil.Factory, ioStreams genericiooptions.IOStreams, cmdFactory func() *cobra.Command) *cobra.Command {
	var serverURL string

	// Seed serverURL from the persisted client config so users don't need to
	// pass --server on every invocation after running "harness chat login".
	if cfg, err := chatpkg.LoadConfig(); err == nil && cfg.Server != "" {
		serverURL = cfg.Server
	}

	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Enter interactive chat mode (TUI if --server configured, shell otherwise)",
		Long: `Enter interactive chat mode.

Without --server, opens the local harness command shell with "/" completion.
With --server (or after running "harness chat login"), connects to oai-chat-apiserver
and launches the full-screen TUI chat client with conversation list, message view,
and command invocation.
`,
		Example: chatExample,
		RunE: func(cmd *cobra.Command, args []string) error {
			if serverURL == "" {
				// Fall back to the legacy interactive shell.
				shell.RunInteractiveShell(cmdFactory)
				return nil
			}
			return runTUI(serverURL)
		},
		DisableFlagsInUseLine: true,
	}

	cmd.Flags().StringVar(&serverURL, "server", serverURL, "oai-chat-apiserver URL (e.g. http://localhost:9180)")

	// Sub-commands
	cmd.AddCommand(newCmdLogin(ioStreams))
	cmd.AddCommand(newCmdLogout(ioStreams, &serverURL))
	cmd.AddCommand(newCmdRoom(ioStreams, &serverURL))

	return cmd
}

// runTUI loads the stored token and launches the Bubble Tea TUI.
func runTUI(serverURL string) error {
	ts, err := chatpkg.LoadToken(serverURL)
	if err != nil {
		return fmt.Errorf("not logged in — run: harness chat login --server %s", serverURL)
	}
	// A stored token that has already expired would otherwise fail as a 401 on
	// the WebSocket handshake, which reads like a server problem rather than
	// "log in again". Say the actionable thing instead.
	if ts.ExpiresAt > 0 && time.Now().Unix() >= ts.ExpiresAt {
		return fmt.Errorf("session for %s expired at %s — run: harness chat login --server %s",
			serverURL, time.Unix(ts.ExpiresAt, 0).Format(time.RFC3339), serverURL)
	}

	// Open the local SQLite store once and share it with the TUI (chat cache,
	// code sessions, drafts, input history).
	dbPath, err := store.DefaultPath()
	if err != nil {
		return fmt.Errorf("resolve local store path: %w", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open local store: %w", err)
	}
	defer st.Close()

	convs, convErr := chatpkg.FetchConversations(serverURL, ts.Token)
	// convErr is non-fatal; TUI still starts but will show the error in the status bar.
	if convErr != nil {
		// Fall back to the locally cached conversation list (offline snapshot).
		if cached, cerr := st.ListConversations(); cerr == nil && len(cached) > 0 {
			convs = make([]chatpkg.Conversation, 0, len(cached))
			for _, c := range cached {
				convs = append(convs, chatpkg.Conversation{
					ID:          c.ID,
					Type:        c.Type,
					Name:        c.Name,
					Backend:     c.Backend,
					UnreadCount: c.UnreadCount,
				})
			}
		}
	} else if len(convs) > 0 {
		// Persist the fresh list (and unread counts) into the cache.
		cached := make([]store.Conversation, 0, len(convs))
		for _, c := range convs {
			cached = append(cached, store.Conversation{
				ID:          c.ID,
				Type:        c.Type,
				Name:        c.Name,
				Backend:     c.Backend,
				UnreadCount: c.UnreadCount,
			})
		}
		_ = st.UpsertConversations(cached)
	}

	client, err := chatpkg.Dial(serverURL, ts.Token)
	if err != nil {
		return fmt.Errorf("failed to connect to %s: %w", serverURL, err)
	}
	defer client.Close()

	// Fetch available commands from the server for tab completion.
	// Fall back to a minimal built-in list if the server endpoint is unavailable.
	reg := commands.New()
	if err := reg.Load(serverURL, ts.Token); err != nil {
		_ = err // non-fatal: tab completion uses whatever we have
		reg.Register(commands.CommandInfo{Name: "help", Short: "Show help", Group: "Core"})
		reg.Register(commands.CommandInfo{Name: "version", Short: "Show version", Group: "Core"})
		reg.Register(commands.CommandInfo{Name: "askai", Short: "Ask the AI assistant", Group: "AI"})
		reg.Register(commands.CommandInfo{Name: "clear", Short: "Clear messages", Group: "AI"})
	}
	// Load the full command tree for "/" popup + subcommand/flag TAB completion
	// (non-fatal: falls back to the flat command names above).
	_ = reg.LoadTree(serverURL, ts.Token)

	m := tui.New(client, ts.UserID, ts.Name, reg, st)

	// Fetch agents (robots + platforms) from the server and merge them into the
	// conversation list as virtual conversations. Non-fatal: if the agent
	// endpoint is unavailable, only the Lark conversations show.
	agents, agentErr := client.FetchAgents()
	agentConvs := chatpkg.AgentsToConversations(agents)
	allConvs := append(convs, agentConvs...)
	m.SetConversations(allConvs)

	if convErr != nil {
		m.SetStatus(fmt.Sprintf("failed to load conversations: %v", convErr))
	} else if len(convs) == 0 {
		m.SetStatus("No conversations found — check that the IM backend is connected")
	}
	if agentErr != nil {
		m.SetStatus(fmt.Sprintf("failed to load agents: %v", agentErr))
	}

	p := tea.NewProgram(m)
	_, err = p.Run()
	// Release the embedded Claude Code process (if the 编码 (coding) tab opened one); a
	// child that outlived the TUI would keep running with no terminal to show.
	m.Close()
	return err
}

// --- login subcommand ---

type loginOptions struct {
	serverURL string
	username  string
	password  string
	apiKey    string
	provider  string
	ioStreams genericiooptions.IOStreams
}

func newCmdLogin(ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &loginOptions{ioStreams: ioStreams, provider: "local"}

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with oai-chat-apiserver and store a session token",
		RunE: func(cmd *cobra.Command, args []string) error {
			if o.serverURL == "" {
				return fmt.Errorf("--server is required")
			}
			return o.run()
		},
	}

	cmd.Flags().StringVar(&o.serverURL, "server", "", "oai-chat-apiserver URL")
	cmd.Flags().StringVar(&o.username, "user", "", "username (local provider)")
	cmd.Flags().StringVar(&o.password, "password", "", "password (local provider)")
	cmd.Flags().StringVar(&o.apiKey, "api-key", "", "API key (apikey provider)")
	cmd.Flags().StringVar(&o.provider, "provider", "local", "auth provider: local, apikey")

	return cmd
}

func (o *loginOptions) run() error {
	body, _ := json.Marshal(map[string]string{
		"provider": o.provider,
		"username": o.username,
		"password": o.password,
		"api_key":  o.apiKey,
	})

	req, err := http.NewRequest(http.MethodPost, o.serverURL+"/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// The server explains refusals (a disabled provider, a bad request) in
		// its JSON body; throwing that away leaves "HTTP 403" with nothing to act
		// on. Fall back to the raw body, then to the bare status.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		var er struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &er) == nil && er.Message != "" {
			return fmt.Errorf("login failed: HTTP %d: %s", resp.StatusCode, er.Message)
		}
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return fmt.Errorf("login failed: HTTP %d: %s", resp.StatusCode, msg)
		}
		return fmt.Errorf("login failed: HTTP %d", resp.StatusCode)
	}

	var lr chatpkg.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&lr); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	ts := &chatpkg.TokenStore{
		Token:     lr.Token,
		UserID:    lr.UserID,
		Name:      lr.Name,
		ExpiresAt: lr.ExpiresAt,
	}
	if err := chatpkg.SaveToken(o.serverURL, ts); err != nil {
		return fmt.Errorf("failed to save token: %w", err)
	}

	// Persist the server URL so future "harness chat" invocations don't need --server.
	cfg, _ := chatpkg.LoadConfig()
	if cfg == nil {
		cfg = &chatpkg.Config{}
	}
	cfg.Server = o.serverURL
	_ = chatpkg.SaveConfig(cfg)

	fmt.Fprintf(o.ioStreams.Out, "Logged in as %s (%s)\n", lr.Name, lr.UserID)
	return nil
}

// --- logout subcommand ---

func newCmdLogout(ioStreams genericiooptions.IOStreams, defaultServer *string) *cobra.Command {
	server := ptr.From(defaultServer)

	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Remove the stored chat session token",
		Long: `Remove the stored chat session token for one oai-chat-apiserver.

The local token table is shared with the OneX machine credential, so this
deletes only the row for --server (default: the server remembered by
"harness chat login") rather than clearing the table.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if server == "" {
				return fmt.Errorf("no chat server configured: pass --server")
			}
			path, err := store.DefaultPath()
			if err != nil {
				return err
			}
			st, err := store.Open(path)
			if err != nil {
				return err
			}
			defer st.Close()
			if err := st.DeleteToken(server); err != nil {
				return err
			}
			fmt.Fprintf(ioStreams.Out, "Logged out of %s.\n", server)
			return nil
		},
	}

	cmd.Flags().StringVar(&server, "server", server, "oai-chat-apiserver URL")
	return cmd
}
