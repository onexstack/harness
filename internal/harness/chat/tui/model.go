// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	osruntime "runtime"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/mattn/go-runewidth"

	"code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chat/commands"
	"code.feizaonet.com/ai/harness/internal/harness/store"
	"github.com/onexstack/onexai/pkg/media"
	"github.com/onexstack/onexai/pkg/wshub"
)

// focus indicates which panel currently has keyboard focus.
type focus int

const (
	focusTypeList focus = iota
	focusConvList
	focusMessages
	focusInput
	// focusCode is the embedded Claude Code pane in the 编码 (coding) category. It is the
	// one focus where the chat does not interpret keys: they belong to the
	// child terminal, F2 excepted.
	focusCode
)

// selectionPanel identifies which panel a mouse drag-selection started in.
type selectionPanel int

const (
	selSidebar selectionPanel = iota
	selMessages
)

// selection is an in-progress mouse drag-selection. It is panel-scoped so a
// multi-line drag only captures text from the panel where it started (the
// chat window or the left conversation list), never the neighbouring panel.
type selection struct {
	panel  selectionPanel
	sx, sy int // anchor (screen cell)
	cx, cy int // current (screen cell, clamped to the panel)
}

// searchMode indicates which search overlay (if any) is currently active.
type searchMode int

const (
	searchNone       searchMode = iota
	searchConvFilter            // Ctrl+F while conv list is focused
	searchMsgFind               // Ctrl+F while message view is focused
	searchGlobal                // Ctrl+S — unified palette (conv / command / message)
)

// editorFinishedMessage is returned after the external $EDITOR process exits.
type editorFinishedMessage struct {
	path string
	err  error
}

// serverFrameMessage carries a WebSocket frame received from the server.
type serverFrameMessage struct{ frame wshub.ServerFrame }

// historyLoadedMessage carries history messages fetched from the server.
type historyLoadedMessage struct {
	convID   string
	messages []chat.HistoryMessage
}

// errMessage carries an error to display in the status bar.
type errMessage struct{ err error }

// connStatusMessage signals a WebSocket disconnect (connected=false) or reconnect (connected=true).
type connStatusMessage struct{ connected bool }

// statusTickMessage drives auto-dismissal of the ERROR/WARNING status bar.
type statusTickMessage struct{}

// searchApplyMessage is a debounced request to apply the current search query. The
// tag disambiguates rapid keystrokes so only the latest query is applied.
type searchApplyMessage struct{ tag int }

// frameChan is shared between the tea.Cmd listener and client.OnFrame.
type frameChan chan wshub.ServerFrame

// commandsLoadedMessage carries per-conversation commands fetched from the server.
type commandsLoadedMessage struct {
	convID   string
	commands []string
}

// membersLoadedMessage carries the member list for a conversation (for @-mention).
type membersLoadedMessage struct {
	convID  string
	members []string
}

// conversationsRefreshedMessage carries the re-fetched conversation list (Lark
// conversations merged with robot/platform agents) after a conversation-changed
// event.
type conversationsRefreshedMessage struct {
	convs []chat.Conversation
}

// popupKind identifies which input-anchored completion popup is showing.
type popupKind int

const (
	popupNone popupKind = iota
	popupCommand
	popupMention
	popupEmoji
)

// palMode is the unified palette's current routing mode, chosen by the first
// character typed ("#"/"@"/"/"/"?") — that character is consumed, not shown.
type palMode int

const (
	palModeConv    palMode = iota // default: fuzzy-match all conversations
	palModeGroup                  // "#": groups only
	palModeP2P                    // "@": direct messages only
	palModeCommand                // "/": run a command (full sub/flag completion)
	palModeMessage                // "?": search message content
	palModeEmoji                  // ":": pick an emoji to insert into the input
)

// paletteKind identifies what a unified-palette result does when chosen.
type paletteKind int

const (
	palConv    paletteKind = iota // switch to a conversation
	palCommand                    // fill a command into the input
	palMessage                    // jump to the conversation of a matched message
	palEmoji                      // insert an emoji glyph into the input
	palHint                       // non-selectable hint row (e.g. "press Enter to search")
)

// paletteItem is one result row in the unified Ctrl+S palette.
type paletteItem struct {
	kind   paletteKind
	icon   string // leading type glyph (# @ › 🔍)
	label  string // primary text
	desc   string // secondary/help text
	group  string // section header ("Conversations" / "Commands" / "Messages")
	convID string // palConv / palMessage: jump target
	insert string // palCommand: text filled into the input (e.g. "/askai ")
}

// popupItem is one selectable row in a completion popup.
type popupItem struct {
	display string // shown in the popup
	insert  string // text to substitute for the current token
	desc    string // short help
	group   string // group label (command popup)
	danger  bool   // dangerous command (needs confirmation)
}

// Model is the top-level Bubble Tea v2 model for the harness chat TUI.
type Model struct {
	client   *chat.Client
	userID   string // login id (UUID); also used to detect @mentions of me
	userName string // display name for the user's own messages
	reg      *commands.Registry

	convList *ConversationList
	typeSel  *TypeSelector
	msgView  *MessageView
	input    *InputBox
	imgs     *imageRenderer

	focus           focus
	activeType      string // current conversation category ("group"/"p2p"/"robot"/"platform")
	width           int
	height          int
	sidebarExpanded bool // Ctrl+B toggles this

	mouseSelection *selection // in-progress drag-selection, nil when idle

	statusMessage string      // ephemeral status bar message (raw text, no styling)
	statusLevel   statusLevel // severity → how statusMessage renders
	statusSetAt   time.Time   // when an error/warn was shown (for auto-dismiss)
	errorLog      *ErrorLog
	showErrorLog  bool
	errorVP       viewport.Model // scrollable error-log viewer

	streaming bool          // a bot response is streaming (CommandOutput → CommandDone)
	spinner   spinner.Model // "thinking" indicator shown in the status bar

	frames     frameChan
	connStatus chan bool // receives false on disconnect, true on reconnect
	connected  bool      // current connection state (for the status bar)

	// Search state (Ctrl+F panel search and Ctrl+S unified palette).
	search         searchMode
	searchQuery    string    // Ctrl+F filter query (conv filter / message find)
	searchDebounce int       // tag for debounced message-search applies
	paletteInput   *InputBox // palette query buffer (readline editing), WITHOUT the mode prefix
	paletteMode    palMode   // which routing mode the palette is in
	paletteTokenAt int       // command-mode: token start in the "/…" line for completion
	globalResults  []paletteItem
	globalSel      int

	// Input-anchored completion popup (command "/" palette + "@" mention).
	popup          popupKind
	popupItems     []popupItem
	popupSel       int
	popupTokenAt   int  // rune index in input where the current token begins
	popupDismissed bool // user pressed Esc/Enter to dismiss until next edit

	// participants collects sender names seen in the active conversation, and
	// members holds the backend-provided member list; both feed @-autocomplete.
	participants map[string]struct{}
	members      []string

	showHelp      bool              // F1 help overlay
	drafts        map[string]string // convID → unsent input text
	currentConvID string            // conversation whose draft is in the input

	// "编码" (coding) type: local coding sessions persisted in SQLite, plus the one
	// embedded Claude Code pane currently driving one of them.
	store       *store.Store
	codeList    *CodeList
	codePane    *codePane
	codePaneIdx int   // index into codeList.sessions, -1 when no pane is open
	codePaneID  int64 // store id of the entry the pane belongs to

	// Dangerous-command confirmation (Phase 4): when a command marked dangerous
	// is submitted, we hold it here and require y/n confirmation before running.
	awaitingConfirm bool
	pendingCmd      string
}

// ErrorEntry is a single error recorded in the error log.
type ErrorEntry struct {
	Timestamp time.Time
	Source    string
	Message   string
}

// ErrorLog is a fixed-size ring buffer of error entries.
type ErrorLog struct {
	entries []ErrorEntry
	head    int
	size    int
	cap     int
}

const maxErrorEntries = 50

func newErrorLog() *ErrorLog {
	return &ErrorLog{
		entries: make([]ErrorEntry, maxErrorEntries),
		cap:     maxErrorEntries,
	}
}

func (el *ErrorLog) append(e ErrorEntry) {
	el.entries[el.head] = e
	el.head = (el.head + 1) % el.cap
	if el.size < el.cap {
		el.size++
	}
}

// all returns entries from oldest to newest.
func (el *ErrorLog) all() []ErrorEntry {
	if el.size == 0 {
		return nil
	}
	result := make([]ErrorEntry, el.size)
	start := el.head - el.size
	if start < 0 {
		start += el.cap
	}
	for i := 0; i < el.size; i++ {
		idx := (start + i) % el.cap
		result[i] = el.entries[idx]
	}
	return result
}

// statusLevel is the severity of the ephemeral status-bar message.
type statusLevel int

const (
	statusInfo  statusLevel = iota // muted single line
	statusWarn                     // full-width WARNING bar
	statusError                    // full-width ERROR bar
)

// statusTTL is how long an ERROR/WARNING bar stays before auto-dismissing.
const statusTTL = 5 * time.Second

// recordError appends an error to the log and shows it as an ERROR status bar.
func (m *Model) recordError(source, message string) {
	m.errorLog.append(ErrorEntry{Timestamp: time.Now(), Source: source, Message: message})
	m.statusMessage = message
	m.statusLevel = statusError
	m.statusSetAt = time.Now()
}

// recordWarn appends a warning to the log and shows it as a WARNING status bar.
func (m *Model) recordWarn(source, message string) {
	m.errorLog.append(ErrorEntry{Timestamp: time.Now(), Source: source, Message: message})
	m.statusMessage = message
	m.statusLevel = statusWarn
	m.statusSetAt = time.Now()
}

// recordStatus records an informational message (muted single line).
func (m *Model) recordStatus(source, message string) {
	m.errorLog.append(ErrorEntry{Timestamp: time.Now(), Source: source, Message: message})
	m.statusMessage = message
	m.statusLevel = statusInfo
}

// renderStatusMessage renders the ephemeral status message: a full-width ERROR /
// WARNING bar (with a leading badge) for those severities, else a muted line.
func (m *Model) renderStatusMessage() string {
	if m.statusMessage == "" {
		return ""
	}
	switch m.statusLevel {
	case statusError:
		return m.renderStatusBar(errorBadgeStyle.Render(" ERROR "), errorBarStyle, m.statusMessage)
	case statusWarn:
		return m.renderStatusBar(warnBadgeStyle.Render(" WARNING "), warnBarStyle, m.statusMessage)
	default:
		return mutedStyle.Render("  " + m.statusMessage)
	}
}

// renderStatusBar lays a badge next to a message segment that is padded to fill
// the rest of the terminal width, so the entire line carries the bar background
// (each segment styled independently to avoid a mid-line background reset). The
// message is truncated to stay on a single line.
func (m *Model) renderStatusBar(badge string, barStyle lipgloss.Style, msg string) string {
	restW := m.width - lipgloss.Width(badge)
	if restW < 3 {
		restW = 3
	}
	rest := barStyle.Width(restW).Render("  " + truncate(msg, restW-2))
	return lipgloss.JoinHorizontal(lipgloss.Top, badge, rest)
}

// statusBarLines returns the vertical rows the status message occupies (its own
// line when present and not overridden by the message-find inline status).
func (m *Model) statusBarLines() int {
	if m.statusMessage != "" && m.search != searchMsgFind {
		return 1
	}
	return 0
}

var reURL = regexp.MustCompile(`https?://[^\s<>"' )]+`)

// copySelectedMessage copies the selected (or latest) message's content to the
// clipboard.
func (m *Model) copySelectedMessage() {
	c := m.msgView.selectedContent()
	if c == "" {
		return
	}
	copyToClipboard(c)
	m.recordStatus("clipboard", "Copied message")
}

// openSelectedLink opens the first URL found in the selected message.
func (m *Model) openSelectedLink() {
	url := reURL.FindString(m.msgView.selectedContent())
	if url == "" {
		m.recordStatus("open", "No link in selected message")
		return
	}
	m.openURL(url)
}

// openURL opens a URL in the system browser (best-effort).
func (m *Model) openURL(url string) {
	var cmd *exec.Cmd
	switch osruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		m.recordError("open", err.Error())
		return
	}
	m.recordStatus("open", url)
}

// replyToSelected prefills the input with a quote of the selected message and an
// @-mention of its sender, then focuses the input.
func (m *Model) replyToSelected() {
	last, ok := m.msgView.selectedMessage()
	if !ok {
		return
	}
	quote := last.content()
	if i := strings.IndexByte(quote, '\n'); i >= 0 {
		quote = quote[:i] // first line only
	}
	quote = truncate(quote, 60)
	prefix := ""
	if name := senderLabel(last); name != "" && name != "harness" {
		prefix = "@" + name + " "
	}
	m.input.SetText("> " + quote + "\n" + prefix)
	m.focus = focusInput
	m.popupDismissed = false
	m.refreshPopup()
}

// addParticipant records a sender name seen in the active conversation, for
// @-mention autocomplete. Skips the empty name and the bot's own name.
func (m *Model) addParticipant(name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == "harness" {
		return
	}
	if m.participants == nil {
		m.participants = make(map[string]struct{})
	}
	m.participants[name] = struct{}{}
}

// New constructs the TUI Model. client must already be connected. userID is the
// login id (a UUID) and name is the human display name used to label the user's
// own messages (falls back to userID when empty). st is the shared local SQLite
// store (may be nil, in which case persistence features are disabled).
func New(client *chat.Client, userID, name string, reg *commands.Registry, st *store.Store) *Model {
	// Adopt the terminal's actual background (light/dark) up front, before the
	// program enters the alternate screen.
	detectInitialTheme()
	initPlainMode()

	var cmdNames []string
	if reg != nil {
		cmdNames = reg.Names()
	}
	displayName := name
	if displayName == "" {
		displayName = userID
	}
	ch := make(frameChan, 16)
	client.OnFrame = func(frame wshub.ServerFrame) {
		select {
		case ch <- frame:
		default:
		}
	}
	statusCh := make(chan bool, 4)
	client.OnDisconnect = func(err error) {
		select {
		case statusCh <- false:
		default:
		}
	}
	client.OnReconnect = func() {
		select {
		case statusCh <- true:
		default:
		}
	}
	mv := newMessageView()
	mv.setSelf(displayName)
	imgs := newImageRenderer()
	mv.setImageRenderer(imgs)
	codeList := newCodeList()
	if st != nil {
		if sessions, err := st.ListCodeSessions(); err == nil {
			codeList.setSessions(sessions)
		}
	}
	m := &Model{
		client:          client,
		userID:          userID,
		userName:        displayName,
		reg:             reg,
		convList:        newConversationList(),
		typeSel:         newTypeSelector(),
		msgView:         mv,
		input:           newInputBox(cmdNames),
		imgs:            imgs,
		paletteInput:    newInputBox(nil),
		focus:           focusInput, // modeless: the input box is the home base
		activeType:      "group",
		frames:          ch,
		connStatus:      statusCh,
		errorLog:        newErrorLog(),
		errorVP:         viewport.New(),
		spinner:         spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(promptStyle)),
		sidebarExpanded: true,
		participants:    make(map[string]struct{}),
		connected:       true,
		drafts:          make(map[string]string),
		store:           st,
		codeList:        codeList,
		codePaneIdx:     -1,
	}

	// Preload persisted global input history and any known drafts from the store.
	if st != nil {
		if hist, err := st.ListInputHistory("", 1000); err == nil && len(hist) > 0 {
			m.input.loadHistory(hist)
		}
	}

	// Register client-side "global" commands (handled in the TUI, never sent to
	// the server) and their dynamic-argument completers. They live under the
	// same "/" prefix + popup as remote commands, tagged [Global].
	if reg != nil {
		reg.AddLocal(localCommandNodes()...)
		reg.SetArgHook("cd", m.cdArgCandidates)
	}
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.waitForFrame(), m.waitForConnStatus(), m.statusTick(), m.spinner.Tick}
	// Load history for the initially selected conversation.
	if c := m.convList.SelectedConv(); c != nil {
		convID := c.ID
		client := m.client
		cmds = append(cmds, func() tea.Msg {
			msgs, err := client.FetchHistory(convID, 50)
			if err != nil {
				return errMessage{err: err}
			}
			return historyLoadedMessage{convID: convID, messages: msgs}
		})
	}
	return tea.Batch(cmds...)
}

// waitForFrame returns a tea.Cmd that waits for the next server frame.
func (m *Model) waitForFrame() tea.Cmd {
	return func() tea.Msg {
		return serverFrameMessage{frame: <-m.frames}
	}
}

// statusTick fires once per second so the ERROR/WARNING status bar can
// auto-dismiss after statusTTL.
func (m *Model) statusTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return statusTickMessage{} })
}

// waitForConnStatus returns a tea.Cmd that waits for the next connection status change.
func (m *Model) waitForConnStatus() tea.Cmd {
	return func() tea.Msg {
		return connStatusMessage{connected: <-m.connStatus}
	}
}

// SetStatus sets an initial status bar message (called before Run).
func (m *Model) SetStatus(msg string) {
	m.statusMessage = msg
	m.statusLevel = statusInfo
}

// SetConversations injects a pre-fetched list of conversations (called before Run).
func (m *Model) SetConversations(convs []chat.Conversation) {
	m.convList.setItems(convs)
	m.convList.setTypeFilter(m.activeType)
	m.subscribeAll()
	if c := m.convList.SelectedConv(); c != nil {
		m.msgView.setConv(c.Name)
		m.currentConvID = c.ID
	}
}

// subscribeAll subscribes to every known conversation so background
// conversations also receive real-time messages (unread badges) and the
// currently open one echoes immediately.
func (m *Model) subscribeAll() {
	for _, c := range m.convList.allItems() {
		_ = m.client.Subscribe(c.ID)
	}
}

// maybeFetchImage queues an image download for an image message, unless it has
// already been loaded, failed, or queued. Returns nil for non-image messages.
//
// The bytes come from one of two places, decided by assetID: a picture this
// service stored is read by its asset id, and everything else — a message that
// came through the IM backend — by the message id the backend gave it. The two
// are not interchangeable: a generated image has no backend message, and a Lark
// message has no asset until something uploads it.
func (m *Model) maybeFetchImage(msgID, convID, contentType, assetID string) tea.Cmd {
	if msgID == "" || m.imgs == nil {
		return nil
	}
	// An asset id is itself proof there is a picture; the content type is the
	// other way to know, for a message whose bytes come from the IM backend.
	if contentType != "image" && assetID == "" {
		return nil
	}
	if !m.imgs.tryFetch(msgID) {
		return nil
	}
	client := m.client
	if assetID != "" {
		return fetchAssetImageCmd(client, m.store, msgID, convID, assetID)
	}
	return fetchImageCmd(client, m.store, msgID, convID, contentType)
}

// payloadAssetID returns the asset id a message frame's images name, or "".
//
// Only the first image is used: a generated run may draw several, and showing
// the first is more useful than showing none while the rest have nowhere to go
// in a transcript that has one line per message.
func payloadAssetID(refs []media.Ref) string {
	if len(refs) == 0 {
		return ""
	}
	return refs[0].AssetID
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil

	case serverFrameMessage:
		cmd := m.handleServerFrame(msg.frame)
		return m, tea.Batch(cmd, m.waitForFrame())

	case historyLoadedMessage:
		// Only apply if still on the same conversation (user may have switched).
		if sel := m.convList.SelectedConv(); sel != nil && sel.ID == msg.convID {
			// Messages arrive in chronological order (oldest first). Build the
			// slice in that order and prepend as a single batch so the newest
			// message ends up at the bottom of the view (scrollOff = 0).
			history := make([]ChatMessage, 0, len(msg.messages))
			var cmds []tea.Cmd
			for _, hm := range msg.messages {
				history = append(history, ChatMessage{
					ID:          hm.ID,
					SenderID:    hm.SenderID,
					SenderName:  hm.SenderName,
					Content:     hm.Content,
					ContentType: hm.ContentType,
					Time:        time.Unix(hm.CreateTime, 0),
					IsBot:       hm.IsBot,
				})
				m.addParticipant(hm.SenderName)
				if c := m.maybeFetchImage(hm.ID, hm.ConvID, hm.ContentType, ""); c != nil {
					cmds = append(cmds, c)
				}
			}
			m.msgView.prependMessages(history)
			return m, tea.Batch(cmds...)
		}
		return m, nil

	case imageLoadedMessage:
		m.imgs.setLoaded(msg.msgID, msg.img)
		m.msgView.bump() // the placeholder line becomes the rendered image
		return m, nil

	case imageFailedMessage:
		m.imgs.setFailed(msg.msgID)
		m.msgView.bump() // the placeholder line becomes a failure marker
		return m, nil

	case commandsLoadedMessage:
		// Only update commands if still on the same conversation.
		if sel := m.convList.SelectedConv(); sel != nil && sel.ID == msg.convID {
			m.input.setCommands(msg.commands)
		}
		return m, nil

	case connStatusMessage:
		m.connected = msg.connected
		if msg.connected {
			m.subscribeAll()
			// Re-sync the active conversation so messages that arrived while
			// disconnected are recovered (deduped by ID in prependMessages).
			if sel := m.convList.SelectedConv(); sel != nil {
				return m, tea.Batch(m.waitForConnStatus(), m.fetchHistory(sel.ID))
			}
		}
		// The transient reconnect/disconnect state is shown only by the status-bar
		// dot (● online / ○ offline); no status-message bar is raised for it.
		return m, m.waitForConnStatus()

	case statusTickMessage:
		// Auto-dismiss an ERROR/WARNING bar after it has been shown for statusTTL.
		if m.statusMessage != "" && (m.statusLevel == statusError || m.statusLevel == statusWarn) &&
			!m.statusSetAt.IsZero() && time.Since(m.statusSetAt) >= statusTTL {
			m.statusMessage = ""
			m.statusLevel = statusInfo
			m.statusSetAt = time.Time{}
		}
		return m, m.statusTick()

	case searchApplyMessage:
		// Apply the debounced search query only if it is still the latest one.
		if msg.tag == m.searchDebounce {
			m.applySearch()
		}
		return m, nil

	case spinner.TickMsg:
		// Animate the "thinking" spinner only while a bot response is streaming;
		// the tick is re-armed while streaming so it stops when idle.
		if !m.streaming {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case errMessage:
		m.recordError("fetch", msg.err.Error())
		return m, nil

	case editorFinishedMessage:
		if msg.path != "" {
			defer os.Remove(msg.path)
		}
		if msg.err != nil {
			m.recordError("editor", msg.err.Error())
			return m, nil
		}
		data, rerr := os.ReadFile(msg.path)
		if rerr != nil {
			m.recordError("editor", rerr.Error())
			return m, nil
		}
		m.input.SetText(strings.TrimRight(string(data), "\n"))
		m.focus = focusInput
		m.popupDismissed = false
		m.refreshPopup()
		return m, nil

	case codeDirtyMessage:
		// The pane's screen changed; Bubble Tea repaints on every message, so the
		// only work left is to wait for the next one. A message from a pane that
		// has since been replaced is stale and must not re-arm its reader.
		if msg.pane != m.codePane {
			return m, nil
		}
		// A pane on another category is still parsed (the reader owns that) but
		// nobody can see it: stop the repaint stream here and let returning to
		// the category re-arm it, instead of redrawing the chat for every chunk
		// Claude Code writes in the background.
		if m.activeType != "code" {
			return m, nil
		}
		return m, m.codePane.waitEvent()

	case codeExitMessage:
		if msg.pane != m.codePane {
			return m, nil
		}
		// A session id with no transcript behind it is not resumable: Claude Code
		// says so and exits. That is the normal state of an entry opened and left
		// before the first message, so start the same id fresh instead of making
		// the person press F3 over a one-line error they did not cause.
		if msg.err != nil && msg.pane.resume &&
			strings.Contains(msg.pane.screenText(), "No conversation found") {
			idx := m.codePaneIdx
			// A warning, not info: warnings auto-dismiss, and this is a notice
			// about the click that just happened, not a mode to keep displaying.
			m.recordWarn("code", "该编程项还没有可续接的会话，已开始新的会话。")
			m.closeCodePane()
			// Mint a new id rather than reusing this one: the old id belongs to no
			// transcript here, and asking Claude Code to start under an id it may
			// know elsewhere would be an avoidable collision.
			if idx >= 0 && idx < len(m.codeList.sessions) {
				cs := m.codeList.sessions[idx]
				cs.SessionID = ""
				m.codeList.sessions[idx] = cs
			}
			return m, m.openCodeSessionWith(idx, false)
		}
		// A clean exit is the user typing /exit: the pane keeps its last screen
		// and the status bar already offers F3. A failure is worth a line, since
		// the reason is in the exit status and nowhere on screen.
		if msg.err != nil {
			m.recordError("code", "编码进程退出："+msg.err.Error()+"（F3 重新开始）")
		}
		return m, nil

	case tea.KeyPressMsg:
		// Dangerous-command confirmation prompt owns all keys while active.
		if m.awaitingConfirm {
			switch msg.Key().Code {
			case 'y', 'Y':
				cmd := m.pendingCmd
				m.awaitingConfirm = false
				m.pendingCmd = ""
				return m, m.sendMessage(cmd)
			default: // n / Esc / anything else cancels
				m.awaitingConfirm = false
				m.pendingCmd = ""
				m.recordStatus("command", "Cancelled")
			}
			return m, nil
		}
		// The embedded Claude Code pane owns the keyboard while focused. Tab, Esc,
		// Ctrl+C and friends mean what Claude Code says they mean, not what the
		// chat does, so they are forwarded rather than interpreted. F2 is the one
		// chord kept for the chat: without it there would be no way back to the
		// sidebar short of quitting the session.
		if m.focus == focusCode && m.codePane != nil {
			switch {
			case isF2(msg):
				m.leaveCodePane()
				return m, nil
			case isF3(msg) && m.codePane.exited.Load():
				// Restart is only offered for a pane that already ended: doing it
				// to a live session would discard work the person can still see.
				return m, m.restartCodePane()
			case m.codePane.exited.Load():
				// Nothing to type into any more. Let the key fall through so the
				// usual chat bindings (Ctrl+C, F1, ...) work while the pane stays
				// on screen as a transcript.
			default:
				m.codePane.handleKey(msg)
				return m, nil
			}
		}
		// Ctrl+C quits from anywhere (modeless: the input is always typeable, so
		// there is no focus in which a bare key should quit).
		if isQuit(msg) {
			return m, tea.Quit
		}
		// Direct conversation-switch accelerators work from any focus so the user
		// never has to leave the input box.
		if m.search == searchNone {
			if isPrevConv(msg) {
				m.convList.moveUp()
				return m, m.switchToSelectedConv()
			}
			if isNextConv(msg) {
				m.convList.moveDown()
				return m, m.switchToSelectedConv()
			}
		}
		// Ctrl+] jumps to the next conversation with unread messages, from any focus.
		if m.search == searchNone && isNextUnread(msg) {
			if m.convList.selectNextUnread() {
				return m, m.switchToSelectedConv()
			}
			m.recordStatus("unread", "没有未读会话")
			return m, nil
		}
		// Ctrl+S opens the unified command palette (switch conversation, run a
		// command, or search messages — routed by the first character typed).
		if m.search == searchNone && isCtrlS(msg) {
			m.search = searchGlobal
			m.paletteInput.Clear()
			m.paletteMode = palModeConv
			m.globalSel = 0
			m.recomputeGlobal()
			return m, nil
		}
		// While a search overlay is active, it owns all keys.
		if m.search != searchNone {
			return m.handleSearchKey(msg)
		}
		// Ctrl+B toggles sidebar in any mode.
		if isCtrlB(msg) {
			m.sidebarExpanded = !m.sidebarExpanded
			m.resize(m.width, m.height)
			return m, nil
		}
		// Ctrl+T toggles the light/dark theme in any mode.
		if isCtrlT(msg) {
			toggleTheme()
			label := "亮色主题"
			if darkMode {
				label = "暗色主题"
			}
			m.recordStatus("theme", label)
			return m, nil
		}
		// Ctrl+L toggles error log in any mode.
		if isCtrlL(msg) {
			m.showErrorLog = !m.showErrorLog
			m.errorVP.GotoTop()
			return m, nil
		}
		// Help overlay: toggle with F1 from any focus; while open, Esc / Ctrl+C / F1 closes it.
		if m.showHelp {
			if isEsc(msg) || isQuit(msg) || isHelp(msg) {
				m.showHelp = false
			}
			return m, nil
		}
		if isHelp(msg) {
			m.showHelp = true
			return m, nil
		}
		// F2 moves the keyboard between the sidebar and the embedded 编码 (coding) pane.
		// (The reverse direction is handled above, where the pane owns the keys.)
		if isF2(msg) && m.activeType == "code" && m.codePane != nil && !m.showErrorLog {
			m.setCodeFocus(true)
			return m, nil
		}
		// When error log is visible, handle scroll/dismiss keys.
		if m.showErrorLog {
			switch {
			case isEsc(msg), isQuit(msg):
				m.showErrorLog = false
				m.errorVP.GotoTop()
			case isPgUp(msg):
				m.errorVP.PageUp()
			case isPgDown(msg):
				m.errorVP.PageDown()
			case isUp(msg):
				m.errorVP.ScrollUp(1)
			case isDown(msg):
				m.errorVP.ScrollDown(1)
			}
			return m, nil
		}
		// PgUp/PgDn always scroll the message view regardless of focus.
		if isPgUp(msg) {
			m.msgView.scrollUp(m.msgView.visibleLines() / 2)
			return m, nil
		}
		if isPgDown(msg) {
			m.msgView.scrollDown(m.msgView.visibleLines() / 2)
			return m, nil
		}
		return m.handleKey(msg)

	case tea.PasteMsg:
		// While Claude Code has the keyboard, a paste belongs to it — that is the
		// pane people paste paths and diffs into.
		if m.focus == focusCode && m.codePane != nil && !m.codePane.exited.Load() {
			m.codePane.paste(msg.Content)
			return m, nil
		}
		// Bracketed paste (multi-line supported): insert into the input box.
		m.focus = focusInput
		m.input.InsertText(msg.Content)
		m.popupDismissed = false
		m.refreshPopup()
		return m, nil

	case membersLoadedMessage:
		if sel := m.convList.SelectedConv(); sel != nil && sel.ID == msg.convID {
			m.members = msg.members
		}
		return m, nil

	case conversationsRefreshedMessage:
		m.convList.setItems(msg.convs)
		return m, nil

	case imageReadyMessage:
		if msg.err != nil {
			m.recordError("img", msg.err.Error())
			return m, nil
		}
		// The upload finished in another goroutine; sending and showing it
		// happens here, on the loop that owns the view.
		//
		// Text and picture are two messages, which is what the server does when
		// it forwards them to the IM backend: one container cannot hold both, and
		// a picture under the sentence that explains it reads better than a
		// message that is neither.
		cmds := make([]tea.Cmd, 0, 2)
		// harness:ignore code-quality-r04: blank chat input is not sent
		if strings.TrimSpace(msg.text) != "" {
			cmds = append(cmds, m.sendMessage(msg.text))
		}
		cmds = append(cmds, m.sendMessageWithImages("", msg.refs))
		return m, tea.Batch(cmds...)

	case localOutputMessage:
		// Deferred output from a client-side command (e.g. /users after fetch).
		m.showLocalOutput(msg.text)
		return m, nil

	case tea.MouseWheelMsg:
		m.handleMouseWheel(msg)
		return m, nil

	case tea.MouseClickMsg:
		if cmd := m.handleMousePress(msg); cmd != nil {
			return m, cmd
		}
		return m, nil

	case tea.MouseReleaseMsg:
		if cmd := m.handleMouseRelease(msg); cmd != nil {
			return m, cmd
		}
		return m, nil

	case tea.MouseMotionMsg:
		m.handleMouseMotion(msg)
		return m, nil
	}
	return m, nil
}

// handleMouseMotion extends an in-progress drag-selection. Under cell-motion
// mouse mode, motion is only reported while a button is held, so this is purely
// drag tracking (there is no hover-without-button motion here).
func (m *Model) handleMouseMotion(msg tea.MouseMotionMsg) {
	mouse := msg.Mouse()

	// Motion is only reported while a button is held: it is a drag.
	if m.mouseSelection != nil && mouse.Button != tea.MouseNone {
		m.mouseSelection.cx, m.mouseSelection.cy =
			clampSelection(mouse.X, mouse.Y, m.mouseSelection.panel, m.sidebarWidth(), m.contentHeight())
	}

	// A drag that stays inside the 编码 (coding) pane belongs to Claude Code too: its
	// dialogs use the mouse for selection, and the emulator drops the event when
	// the child never asked for mouse tracking.
	if m.codeModeWithPane() && m.mouseSelection != nil && m.mouseSelection.panel == selMessages {
		m.sendCodeMouse(mouse, func(x, y int) uv.MouseEvent {
			return uv.MouseMotionEvent{X: x, Y: y, Button: uv.MouseButton(mouse.Button), Mod: uv.KeyMod(mouse.Mod)}
		})
	}
}

// codeModeWithPane reports whether the 编码 (coding) category is showing an embedded
// Claude Code pane. Mouse and key routing branch on it.
func (m *Model) codeModeWithPane() bool {
	return m.activeType == "code" && m.codePane != nil
}

// sendCodeMouse translates a screen-space mouse event into a pane-relative one
// and hands it to the emulator. Nil means the event was outside the pane.
func (m *Model) sendCodeMouse(mouse tea.Mouse, build func(x, y int) uv.MouseEvent) {
	listW := m.sidebarWidth()
	left := 0
	if listW > 0 {
		left = listW + 1
	}
	x, y := mouse.X-left, mouse.Y
	if x < 0 || x >= m.codePane.width || y < 0 || y >= m.codePane.height {
		return
	}
	m.codePane.sendMouse(build(x, y))
}

// handleMouseWheel scrolls the appropriate panel based on mouse position.
func (m *Model) handleMouseWheel(msg tea.MouseWheelMsg) {
	// When the unified palette is open it owns the wheel: scroll its selection so
	// the windowed list reveals more entries beyond the "+N more" marker.
	if m.search == searchGlobal {
		if n := len(m.globalResults); n > 0 {
			switch msg.Mouse().Button {
			case tea.MouseWheelUp:
				if m.globalSel > 0 {
					m.globalSel--
				}
			case tea.MouseWheelDown:
				if m.globalSel < n-1 {
					m.globalSel++
				}
			}
		}
		return
	}

	mouse := msg.Mouse()
	listW := m.sidebarWidth()
	scrollAmt := 3

	// The wheel over the 编码 (coding) pane scrolls Claude Code's own transcript. The
	// emulator only forwards it when the child enabled mouse reporting; when it
	// did not, the wheel quietly does nothing rather than scrolling the chat
	// view underneath a full-screen child.
	if m.codeModeWithPane() && mouse.X >= listW {
		m.sendCodeMouse(mouse, func(x, y int) uv.MouseEvent {
			return uv.MouseWheelEvent{X: x, Y: y, Button: uv.MouseButton(mouse.Button), Mod: uv.KeyMod(mouse.Mod)}
		})
		return
	}

	if mouse.X < listW {
		// In the sidebar — scroll whichever list it is showing.
		if m.activeType == "code" {
			switch mouse.Button {
			case tea.MouseWheelUp:
				m.codeList.moveUp()
			case tea.MouseWheelDown:
				m.codeList.moveDown()
			}
			return
		}
		// In the conversation list — scroll conversation list.
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.convList.moveUp()
			m.convList.moveUp()
			m.convList.moveUp()
		case tea.MouseWheelDown:
			m.convList.moveDown()
			m.convList.moveDown()
			m.convList.moveDown()
		}
	} else {
		// In the message pane — scroll message view.
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.msgView.scrollUp(scrollAmt)
		case tea.MouseWheelDown:
			m.msgView.scrollDown(scrollAmt)
		}
	}
}

// inputIndent returns the left-pad of the input box, which lines up with the
// chat (message) pane: the sidebar width plus its 1-cell divider, or 0 when the
// sidebar is hidden.
func (m *Model) inputIndent() int {
	if listW := m.sidebarWidth(); listW > 0 {
		return listW + 1
	}
	return 0
}

// handleMousePress begins a mouse interaction. A press in the input area
// positions the cursor and focuses the input immediately; a press in a panel
// starts a potential drag-selection that is resolved on release (so a press +
// release without movement still behaves as a click).
func (m *Model) handleMousePress(msg tea.MouseClickMsg) tea.Cmd {
	mouse := msg.Mouse()
	if mouse.Button != tea.MouseLeft {
		return nil
	}
	contentH := m.contentHeight()

	if mouse.Y >= contentH {
		// The 编码 (coding) category has no chat input; the row below the pane is the
		// divider and status bar.
		if m.activeType == "code" {
			return nil
		}
		// Click in the input area — position the cursor and focus.
		inputY := mouse.Y - contentH - 1 - m.statusBarLines() - m.popupHeight()
		m.input.setCursorAtLineCol(inputY, mouse.X-m.inputIndent()-2)
		m.focus = focusInput
		return nil
	}

	// Panel area: begin a potential selection (resolved on release).
	panel := selMessages
	if listW := m.sidebarWidth(); listW > 0 && mouse.X < listW {
		panel = selSidebar
	}
	if panel == selMessages && m.codeModeWithPane() {
		// Clicking the pane gives Claude Code the keyboard and the click itself:
		// it is the child's terminal, and its caret moves where it was clicked.
		m.setCodeFocus(true)
		m.sendCodeMouse(mouse, func(x, y int) uv.MouseEvent {
			return uv.MouseClickEvent{X: x, Y: y, Button: uv.MouseLeft, Mod: uv.KeyMod(mouse.Mod)}
		})
	} else if panel == selSidebar && m.activeType == "code" {
		// Clicking the session list means "not the terminal any more".
		m.setCodeFocus(false)
	}
	m.mouseSelection = &selection{panel: panel, sx: mouse.X, sy: mouse.Y, cx: mouse.X, cy: mouse.Y}
	return nil
}

// handleMouseRelease finalizes a mouse interaction. A drag (movement beyond a
// couple cells) copies the selected text; otherwise it is a plain click.
func (m *Model) handleMouseRelease(msg tea.MouseReleaseMsg) tea.Cmd {
	if m.mouseSelection == nil {
		return nil
	}
	sel := m.mouseSelection
	m.mouseSelection = nil

	// Claude Code got the press; it needs the matching release for its buttons
	// to fire, wherever the pointer ended up.
	if sel.panel == selMessages && m.codeModeWithPane() {
		mouse := msg.Mouse()
		m.sendCodeMouse(mouse, func(x, y int) uv.MouseEvent {
			return uv.MouseReleaseEvent{X: x, Y: y, Button: uv.MouseLeft, Mod: uv.KeyMod(mouse.Mod)}
		})
	}

	if intAbs(sel.cx-sel.sx) > 2 || intAbs(sel.cy-sel.sy) > 2 {
		m.copySelection(sel)
		return nil
	}
	return m.handlePanelClick(sel.sx, sel.sy)
}

// handlePanelClick runs the click action for a panel coordinate: type-tab
// switch, conversation switch, link open, @-mention, or focus.
func (m *Model) handlePanelClick(x, y int) tea.Cmd {
	listW := m.sidebarWidth()

	if listW > 0 && x < listW {
		// Row 0 is the horizontal tab strip, row 1 is the divider beneath it;
		// rows below are the conversation (or code-session) list.
		if y == 0 {
			if m.typeSel.selectAtX(x) {
				return m.setActiveType(m.typeSel.SelectedType())
			}
			return nil
		}
		if m.activeType == "code" {
			if m.codeList.selectAtY(y - sidebarHeaderRows) {
				if m.codeList.isButtonSelected() {
					return m.newCodeSession()
				}
				return m.openCodeSession(m.codeList.selected)
			}
			return nil
		}
		if m.convList.selectAtY(y - sidebarHeaderRows) {
			return m.switchToSelectedConv()
		}
		return nil
	}

	// Everything at or right of the sidebar (including the divider column) is the
	// message pane — matches the wheel handler's split, so there is no dead column.
	// Message pane rows: 0=title, 1=divider, 2+=content.
	// In the 编码 (coding) category the right-hand column is the child's terminal, not a
	// message transcript: there are no links or senders to resolve, and the
	// click itself was already forwarded to Claude Code on press.
	if m.activeType == "code" {
		return nil
	}

	contentCol := x - listW - 1 // divider is 1 column wide
	if url := m.msgView.linkAtRow(y-2, contentCol); url != "" {
		m.openURL(url)
		return nil
	}
	// If a sender name row was clicked, insert an @-mention; otherwise focus the pane.
	if name := m.msgView.senderAtRow(y - 2); name != "" && name != "harness" {
		m.input.InsertText("@" + name + " ")
		m.focus = focusInput
		m.popupDismissed = false
		m.refreshPopup()
		return nil
	}
	m.focus = focusMessages
	return nil
}

// clampSelection clamps a screen cell to the bounds of the selection's panel so
// a drag cannot spill into the neighbouring panel.
func clampSelection(x, y int, panel selectionPanel, listW, contentH int) (int, int) {
	switch panel {
	case selSidebar:
		if x < 0 {
			x = 0
		}
		if listW > 0 && x >= listW {
			x = listW - 1
		}
	default: // selMessages
		left := 0
		if listW > 0 {
			left = listW + 1
		}
		if x < left {
			x = left
		}
	}
	if y < 0 {
		y = 0
	}
	if y >= contentH {
		y = contentH - 1
	}
	return x, y
}

// intAbs returns the absolute value of n.
func intAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// copySelection extracts the text under the drag-selection from its panel and
// copies it to the system clipboard. Selection is panel-scoped: a drag in the
// chat pane copies only message text; a drag in the sidebar copies only
// conversation rows.
func (m *Model) copySelection(sel *selection) {
	y1, y2 := sel.sy, sel.cy
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	var text string
	switch sel.panel {
	case selSidebar:
		text = m.convList.selectionText(y1, y2)
	default:
		if m.codeModeWithPane() {
			// The right-hand column is a terminal screen in this category; copy
			// what the emulator holds on those rows.
			text = m.codePane.selectionText(y1, y2)
		} else {
			text = m.msgView.selectionText(y1, y2)
		}
	}
	if text == "" {
		return
	}
	copyToClipboard(text)
	m.recordStatus("clipboard", "Copied selection")
}

// Column-width bounds for the left sidebar. Both the type column and the
// conversations column auto-fit their content up to a maximum, and the sidebar
// as a whole never grows so large that the message pane becomes unusable.
const (
	maxConvColWidth = 32
	minConvColWidth = 10
	minMsgWidth     = 24
)

// sidebarVisible reports whether the left sidebar is shown at all. It is hidden
// when collapsed (Ctrl+B) or on very narrow terminals (single-column mode).
func (m *Model) sidebarVisible() bool {
	return m.sidebarExpanded && m.width >= 40
}

func (m *Model) sidebarWidth() int {
	if !m.sidebarVisible() {
		return 0
	}
	w := m.convColWidth()
	// Cap the sidebar so the message pane keeps at least minMsgWidth columns.
	if max := m.width - minMsgWidth; w > max {
		w = max
	}
	if w < 1 {
		w = 1
	}
	return w
}

// convColWidth returns the width of the sidebar column, sized to the widest
// visible conversation (icon + name + padding) or the tab strip, clamped to
// [minConvColWidth, maxConvColWidth]. It is 0 when the sidebar itself is hidden.
func (m *Model) convColWidth() int {
	if !m.sidebarVisible() {
		return 0
	}
	var need int
	if m.activeType == "code" {
		need = m.codeList.maxItemWidth() + 4
	} else {
		need = m.convList.maxItemWidth() + 4
	}
	// Ensure the horizontal tab strip fits (5 tabs ≈ 27 cells).
	if tabW := typeStripWidth() + 2; tabW > need {
		need = tabW
	}
	w := need
	if w < minConvColWidth {
		w = minConvColWidth
	}
	if w > maxConvColWidth {
		w = maxConvColWidth
	}
	return w
}

// typeStripWidth returns the total cell width of the horizontal tab strip.
func typeStripWidth() int {
	w := 0
	for _, t := range typeTabs {
		w += runewidth.StringWidth(tabLabel(t))
	}
	return w
}

// contentHeight is the height available to the top panels (conv list + message
// view). It shrinks as the input box grows (multi-line input). Layout budget:
// contentH + hr(1) + inputLines + divider(1) + inputNewline(1) + gap(1) + 1 slack = height.
func (m *Model) contentHeight() int {
	// The 编码 (coding) category has no chat input (typing goes to the embedded terminal),
	// so the rows the input would occupy belong to the pane instead.
	if m.activeType == "code" {
		// top + status + divider + status bar, with the same one-row slack the
		// chat layout keeps below.
		ch := m.height - 3 - m.statusBarLines()
		if ch < 1 {
			ch = 1
		}
		return ch
	}
	ch := m.height - m.input.displayLines() - 5 - m.popupHeight() - m.statusBarLines()
	if ch < 1 {
		ch = 1
	}
	return ch
}

func (m *Model) resize(w, h int) {
	m.width = w
	m.height = h
	m.applyPanelSizes()
}

// applyPanelSizes re-sizes the sub-panels to the current window + input height.
// Called on resize and every render (input height can change on keystrokes).
func (m *Model) applyPanelSizes() {
	listW := m.sidebarWidth()
	divW := 0
	if listW > 0 {
		divW = 1
	}
	msgW := m.width - listW - divW
	if msgW < 1 {
		msgW = 1
	}
	contentH := m.contentHeight()
	listH := contentH - sidebarHeaderRows // tab strip + divider rows above the list
	if listH < 1 {
		listH = 1
	}
	m.typeSel.setSize(listW, 1)
	m.convList.setSize(listW, listH)
	m.codeList.setSize(listW, listH)
	m.msgView.setSize(msgW, contentH)
	m.input.setSize(m.width)
	// Only size the emulated terminal while it is on screen; a hidden pane keeps
	// the geometry it was last shown at, so switching categories does not make
	// the child redraw for a size it is not visible at.
	if m.codePane != nil && m.activeType == "code" {
		m.codePane.resize(msgW, contentH)
	}
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Ctrl+G opens the external editor from any focus.
	if isCtrlG(msg) {
		return m, m.openEditor()
	}

	switch m.focus {
	case focusTypeList:
		switch {
		case isLeft(msg):
			m.typeSel.moveLeft()
			return m, m.setActiveType(m.typeSel.SelectedType())
		case isRight(msg):
			m.typeSel.moveRight()
			return m, m.setActiveType(m.typeSel.SelectedType())
		case isEnter(msg), isDown(msg), isTab(msg):
			m.focus = focusConvList
		case isEsc(msg):
			m.focus = focusInput
		}

	case focusConvList:
		if m.activeType == "code" {
			switch {
			case isUp(msg):
				m.codeList.moveUp()
			case isDown(msg):
				m.codeList.moveDown()
			case isEnter(msg), isInsert(msg):
				if m.codeList.isButtonSelected() {
					return m, m.newCodeSession()
				}
				return m, m.openCodeSession(m.codeList.selected)
			case isLeft(msg):
				m.focus = focusTypeList
			case isEsc(msg):
				m.focus = focusInput
			}
			return m, nil
		}
		switch {
		case isCtrlF(msg):
			m.search = searchConvFilter
			m.searchQuery = ""
			m.convList.setFilter("")
		case isUp(msg):
			m.convList.moveUp()
		case isDown(msg):
			m.convList.moveDown()
		case isEnter(msg), isInsert(msg):
			return m, m.switchToSelectedConv()
		case isLeft(msg):
			m.focus = focusTypeList
		case isEsc(msg):
			m.focus = focusInput
		}

	case focusMessages:
		switch {
		case isCtrlF(msg):
			m.search = searchMsgFind
			m.searchQuery = ""
			m.msgView.setSearch("")
		case isEnd(msg):
			m.msgView.jumpToBottom()
		case isCopyKey(msg):
			m.copySelectedMessage()
		case isOpenLinkKey(msg):
			m.openSelectedLink()
		case isReplyKey(msg):
			m.replyToSelected()
		case isSelectPrev(msg):
			m.msgView.selectPrevMessage()
		case isSelectNext(msg):
			m.msgView.selectNextMessage()
		case isUp(msg):
			m.msgView.scrollUp(1)
		case isDown(msg):
			m.msgView.scrollDown(1)
		case isEnter(msg), isInsert(msg), isTab(msg):
			m.focus = focusInput
		case isEsc(msg):
			m.focus = focusConvList
		}

	case focusInput:
		// When a completion popup is open, it owns navigation/selection keys.
		if m.popup != popupNone {
			switch {
			case isUp(msg):
				if n := len(m.popupItems); n > 0 {
					m.popupSel = (m.popupSel - 1 + n) % n // wrap to previous
				}
				return m, nil
			case isDown(msg):
				if n := len(m.popupItems); n > 0 {
					m.popupSel = (m.popupSel + 1) % n // wrap to next
				}
				return m, nil
			case isTab(msg):
				// Single match: fill it directly (and keep open for chained
				// subcommand/flag completion). Multiple matches: Tab cycles the
				// selection, like the arrow keys.
				if len(m.popupItems) <= 1 {
					m.applyPopup(false)
				} else if n := len(m.popupItems); n > 0 {
					m.popupSel = (m.popupSel + 1) % n
				}
				return m, nil
			case isEnter(msg):
				// For a command popup, Enter fills the selected candidate (a
				// command/subcommand/flag) into the input. A trailing space
				// (finished token) runs the command, so "/hand -h"↵ is sent.
				if m.popup == popupCommand {
					if lastToken(m.input.Text()) == "" {
						m.popup = popupNone
						m.popupItems = nil
						return m, m.submitInput()
					}
				}
				m.applyPopup(true) // fill the selected item into the input, do NOT send
				return m, nil
			case isEsc(msg):
				m.popupDismissed = true
				m.popup = popupNone
				m.popupItems = nil
				return m, nil
			}
			// Any other key edits the input, then re-open/refresh the popup.
			if isNewlineKey(msg) {
				m.input.InsertRune('\n')
			} else {
				m.input.handleKey(msg)
			}
			m.popupDismissed = false
			m.refreshPopup()
			return m, nil
		}

		switch {
		case isEsc(msg):
			m.focus = focusMessages
		case isNewlineKey(msg):
			// Shift+Enter / Ctrl+J inserts a literal newline (multi-line input).
			m.input.InsertRune('\n')
			m.refreshPopup()
		case isEnter(msg):
			if m.enterAppendsSpace() {
				m.input.InsertRune(' ')
				m.popupDismissed = false
				m.refreshPopup()
				return m, nil
			}
			return m, m.submitInput()
		default:
			m.input.handleKey(msg)
			// Typing may open a popup (e.g. "/" or "@"); reset dismiss on edit.
			m.popupDismissed = false
			m.refreshPopup()
		}
	}
	return m, nil
}

// handlePaletteKey handles keys for the unified Ctrl+S palette. Editing keys
// (Ctrl+A/E/W/K/U, arrows, printable input) are delegated to a readline-capable
// InputBox; the palette owns navigation (arrows), completion (Tab), selection
// (Enter), cancel (Esc), and prefix mode-switching.
func (m *Model) handlePaletteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case isEsc(msg):
		m.closePalette()
		return m, nil
	case isEnter(msg):
		return m.applyPaletteSelection()
	case isTab(msg):
		m.paletteTab()
		return m, nil
	case msg.Key().Code == tea.KeyUp: // arrows only navigate; j/k are typed
		if n := len(m.globalResults); n > 0 {
			m.globalSel = (m.globalSel - 1 + n) % n
		}
		return m, nil
	case msg.Key().Code == tea.KeyDown:
		if n := len(m.globalResults); n > 0 {
			m.globalSel = (m.globalSel + 1) % n
		}
		return m, nil
	case isBackspace(msg):
		// Backspace at an empty query reverts the mode prefix (命令 → 会话, i.e. commands → conversations).
		if m.paletteInput.Text() == "" && m.paletteMode != palModeConv {
			m.paletteMode = palModeConv
			m.applySearch()
			return m, nil
		}
		m.paletteInput.handleKey(msg)
		m.applySearch()
		return m, nil
	default:
		// A prefix char typed on an empty query switches mode and is consumed.
		if t := msg.Key().Text; t != "" && m.paletteInput.Text() == "" {
			if mode, ok := palModeForPrefix(t); ok {
				m.paletteMode = mode
				m.globalSel = 0
				m.applySearch()
				return m, nil
			}
		}
		// Everything else — readline editing and printable input — goes to the box.
		m.paletteInput.handleKey(msg)
		m.applySearch()
		return m, nil
	}
}

// handleSearchKey handles keys while a search overlay is active. It owns Esc
// (cancel), Enter (select/advance), Backspace, navigation, and printable input.
func (m *Model) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.search == searchGlobal {
		return m.handlePaletteKey(msg)
	}
	switch {
	case isEsc(msg):
		// Esc always fully cancels the search and clears its side effects.
		switch m.search {
		case searchConvFilter:
			m.convList.setFilter("")
		case searchMsgFind:
			m.msgView.clearSearch()
		}
		m.search = searchNone
		m.searchQuery = ""
		m.paletteMode = palModeConv
		return m, nil

	case isEnter(msg):
		switch m.search {
		case searchConvFilter:
			m.search = searchNone
			m.convList.setFilter("")
			m.searchQuery = ""
			return m, m.switchToSelectedConv()
		case searchMsgFind:
			m.msgView.nextMatch()
		case searchGlobal:
			return m.applyPaletteSelection()
		}
		return m, nil

	case isTab(msg):
		if m.search == searchGlobal {
			m.paletteTab()
		}
		return m, nil

	case isBackspace(msg):
		// In the palette, backspacing at an empty query reverts the mode prefix
		// (e.g. from "命令" (commands) back to "会话" (conversations)) instead of doing nothing.
		if m.search == searchGlobal && m.searchQuery == "" && m.paletteMode != palModeConv {
			m.paletteMode = palModeConv
			m.applySearch()
			return m, nil
		}
		if r := []rune(m.searchQuery); len(r) > 0 {
			m.searchQuery = string(r[:len(r)-1])
			return m, m.applySearchMaybeDebounced()
		}
		return m, nil

	case isUp(msg):
		switch m.search {
		case searchMsgFind:
			m.msgView.prevMatch()
		case searchGlobal:
			if m.globalSel > 0 {
				m.globalSel--
			}
		default:
			m.convList.moveUp()
		}
		return m, nil

	case isDown(msg):
		switch m.search {
		case searchMsgFind:
			m.msgView.nextMatch()
		case searchGlobal:
			if m.globalSel < len(m.globalResults)-1 {
				m.globalSel++
			}
		default:
			m.convList.moveDown()
		}
		return m, nil

	default:
		if t := msg.Key().Text; t != "" {
			// Palette: a prefix character typed on an empty query switches the
			// routing mode and is consumed (not shown). This works from ANY mode
			// (as long as the query is empty), so you can hop #→@→/→: freely.
			if m.search == searchGlobal && m.searchQuery == "" {
				if mode, ok := palModeForPrefix(t); ok {
					m.paletteMode = mode
					m.globalSel = 0
					m.applySearch()
					return m, nil
				}
			}
			m.searchQuery += t
			return m, m.applySearchMaybeDebounced()
		}
		return m, nil
	}
}

// palModeForPrefix maps a leading prefix character to a palette routing mode.
func palModeForPrefix(t string) (palMode, bool) {
	switch t {
	case "#":
		return palModeGroup, true
	case "@":
		return palModeP2P, true
	case "/":
		return palModeCommand, true
	case "?":
		return palModeMessage, true
	case ":":
		return palModeEmoji, true
	}
	return palModeConv, false
}

// paletteTab completes the current command token (command mode only): a single
// match fills it in place; multiple matches cycle the selection like the input
// box popup. In other modes it simply cycles the selection.
func (m *Model) paletteTab() {
	if m.paletteMode != palModeCommand {
		if n := len(m.globalResults); n > 0 {
			m.globalSel = (m.globalSel + 1) % n
		}
		return
	}
	switch n := len(m.globalResults); {
	case n == 1:
		it := m.globalResults[0]
		line := "/" + m.paletteInput.Text()
		if m.paletteTokenAt <= len(line) {
			line = line[:m.paletteTokenAt] + it.insert + " "
		} else {
			line += it.insert + " "
		}
		m.paletteInput.SetText(strings.TrimPrefix(line, "/"))
		m.applySearch()
	case n > 1:
		m.globalSel = (m.globalSel + 1) % n
	}
}

// applySearch pushes the current query into the active search target.
func (m *Model) applySearch() {
	switch m.search {
	case searchConvFilter:
		m.convList.setFilter(m.searchQuery)
	case searchMsgFind:
		m.msgView.setSearch(m.searchQuery)
	case searchGlobal:
		m.globalSel = 0
		m.recomputeGlobal()
	}
}

// searchDebounceDelay is how long message search waits after the last keystroke
// before recomputing matches (which scans every rendered line).
const searchDebounceDelay = 180 * time.Millisecond

// applySearchMaybeDebounced applies the current query immediately for the cheap
// targets (conv filter / palette) but debounces message search, which is O(lines).
func (m *Model) applySearchMaybeDebounced() tea.Cmd {
	if m.search != searchMsgFind {
		m.applySearch()
		return nil
	}
	m.searchDebounce++
	tag := m.searchDebounce
	return tea.Tick(searchDebounceDelay, func(time.Time) tea.Msg { return searchApplyMessage{tag: tag} })
}

// recomputeGlobal rebuilds the unified-palette results from the current mode +
// query. The mode prefix character is stored in paletteMode, not in the query.
func (m *Model) recomputeGlobal() {
	m.globalResults = m.globalResults[:0]
	q := m.paletteInput.Text()

	switch m.paletteMode {
	case palModeCommand:
		// Full command completion, identical to the input box's "/" popup:
		// command → subcommands → flags. The completion line is "/<query>".
		if m.reg != nil {
			line := "/" + q
			cands, tokenAt := m.reg.Candidates(line)
			m.paletteTokenAt = tokenAt
			for _, c := range cands {
				m.globalResults = append(m.globalResults, paletteItem{
					kind:   palCommand,
					icon:   "›",
					label:  c.Display,
					desc:   c.Desc,
					group:  "Commands",
					insert: c.Insert,
				})
			}
		}
	case palModeGroup:
		m.appendConvMatches("group", strings.ToLower(strings.TrimSpace(q)))
	case palModeP2P:
		m.appendConvMatches("p2p", strings.ToLower(strings.TrimSpace(q)))
	case palModeMessage:
		rest := strings.TrimSpace(q)
		hint := "输入关键字后按 Enter 搜索消息内容"
		if rest != "" {
			hint = "按 Enter 搜索消息内容：" + rest
		}
		m.globalResults = append(m.globalResults, paletteItem{kind: palHint, icon: "🔍", label: hint, group: "Messages"})
	case palModeEmoji:
		// Emoji picker: same prefix-match/selection behaviour as commands. The
		// glyph is inserted into the input on Enter.
		for _, e := range emojiMatches(strings.ToLower(strings.TrimSpace(q)), 200) {
			m.globalResults = append(m.globalResults, paletteItem{
				kind:   palEmoji,
				icon:   e.Glyph,
				label:  ":" + e.Name + ":",
				group:  "Emoji",
				insert: e.Glyph,
			})
		}
	default: // palModeConv
		m.appendConvMatches("", strings.ToLower(strings.TrimSpace(q)))
	}

	if m.globalSel >= len(m.globalResults) {
		m.globalSel = 0
	}
}

// appendConvMatches appends conversation results of the given type ("" = any)
// whose name contains q (already lower-cased).
func (m *Model) appendConvMatches(typ, q string) {
	for _, c := range m.convList.allItems() {
		if typ != "" && c.Type != typ {
			continue
		}
		if q != "" && !fuzzyMatch(c.Name, q) {
			continue
		}
		m.globalResults = append(m.globalResults, paletteItem{
			kind:   palConv,
			icon:   convIcon(c.Type),
			label:  c.Name,
			group:  "Conversations",
			convID: c.ID,
		})
	}
}

// paletteScope returns a short label for the palette's current routing mode.
func (m *Model) paletteScope() string {
	switch m.paletteMode {
	case palModeCommand:
		return "命令"
	case palModeGroup:
		return "群"
	case palModeP2P:
		return "私聊"
	case palModeMessage:
		return "搜消息"
	case palModeEmoji:
		return "emoji"
	default:
		return "会话"
	}
}

// applyPaletteSelection acts on the current palette selection (Enter).
func (m *Model) applyPaletteSelection() (tea.Model, tea.Cmd) {
	// Message-content search runs on Enter and jumps to the first match.
	if m.paletteMode == palModeMessage {
		q := strings.TrimSpace(m.paletteInput.Text())
		m.closePalette()
		if q == "" {
			return m, nil
		}
		if msgs, err := m.client.SearchMessages(q, 20); err == nil && len(msgs) > 0 {
			m.convList.selectByID(msgs[0].ConvID)
			return m, m.switchToSelectedConv()
		}
		m.recordStatus("search", "No matches for \""+q+"\"")
		return m, nil
	}

	// Command mode: apply the selected candidate onto the command line, then
	// hand it to the input box so the inline "/" popup continues completion.
	if m.paletteMode == palModeCommand {
		line := "/" + m.paletteInput.Text()
		if len(m.globalResults) > 0 && m.globalSel < len(m.globalResults) {
			it := m.globalResults[m.globalSel]
			if m.paletteTokenAt <= len(line) {
				line = line[:m.paletteTokenAt] + it.insert + " "
			}
		}
		m.closePalette()
		m.focus = focusInput
		m.input.SetText(line)
		m.popupDismissed = false
		m.refreshPopup()
		return m, nil
	}

	if len(m.globalResults) == 0 || m.globalSel >= len(m.globalResults) {
		m.closePalette()
		return m, nil
	}
	it := m.globalResults[m.globalSel]
	switch it.kind {
	case palConv, palMessage:
		m.convList.selectByID(it.convID)
		m.closePalette()
		return m, m.switchToSelectedConv()
	case palEmoji:
		// Insert the chosen glyph into the input box.
		m.closePalette()
		m.focus = focusInput
		m.input.InsertText(it.insert)
		m.popupDismissed = false
		m.refreshPopup()
		return m, nil
	}
	m.closePalette()
	return m, nil
}

// closePalette dismisses the unified palette and resets its state.
func (m *Model) closePalette() {
	m.search = searchNone
	m.paletteInput.Clear()
	m.paletteMode = palModeConv
	m.globalSel = 0
}

// openEditor launches $EDITOR (fallback vim) on a temp file seeded with the
// current input draft, and returns a tea.Cmd that resumes the TUI afterwards.
func (m *Model) openEditor() tea.Cmd {
	fields := strings.Fields(os.Getenv("EDITOR"))
	if len(fields) == 0 {
		fields = []string{"vim"}
	}
	tmp, err := os.CreateTemp("", "harness-msg-*.md")
	if err != nil {
		return func() tea.Msg { return editorFinishedMessage{err: err} }
	}
	_, _ = tmp.WriteString(m.input.Text())
	path := tmp.Name()
	_ = tmp.Close()

	c := exec.Command(fields[0], append(fields[1:], path)...) // #nosec G204 — editor from user env
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMessage{path: path, err: err}
	})
}

// openCodeSession opens the coding entry at idx in the 编码 (coding) list.
//
// The entry's Claude session id is the identity that crosses runs: a new entry
// gets one at creation and every later open resumes it. Entries written before
// session ids were persisted have none, so the first open mints one and starts
// fresh there; the entry becomes resumable from then on.
//
// Opening a different entry closes the running pane first. Nothing is lost by
// that: Claude Code keeps the transcript on disk under the session id, and
// reopening resumes it where it stopped.
func (m *Model) openCodeSession(idx int) tea.Cmd {
	return m.openCodeSessionWith(idx, true)
}

// openCodeSessionWith is openCodeSession with control over resuming. allowResume
// is false in exactly one case: Claude Code has just told us the entry's session
// does not exist, so the same id has to be started fresh instead.
func (m *Model) openCodeSessionWith(idx int, allowResume bool) tea.Cmd {
	if idx < 0 || idx >= len(m.codeList.sessions) {
		return nil
	}

	cs := m.codeList.sessions[idx]
	if m.codePane != nil && m.codePaneIdx == idx && m.codePaneID == cs.ID {
		// Already showing this entry: just take the keyboard back from the
		// sidebar instead of restarting the session.
		m.setCodeFocus(true)
		return nil
	}

	m.closeCodePane()

	workDir := cs.WorkDir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	resume := allowResume && cs.SessionID != ""
	if !resume {
		if cs.SessionID == "" {
			cs.SessionID = uuid.NewString()
		}
		cs.WorkDir = workDir
		m.codeList.sessions[idx] = cs
		if m.store != nil {
			if err := m.store.UpdateCodeSessionSession(cs.ID, cs.SessionID, workDir); err != nil {
				m.recordError("code", err.Error())
			}
		}
	}

	p := newCodePane(cs.Name, cs.SessionID, workDir, resume)
	m.codePane = p
	m.codePaneIdx = idx
	m.codePaneID = cs.ID
	m.focus = focusCode
	m.popup = popupNone
	m.popupItems = nil

	m.applyPanelSizes()
	cmd := p.start(m.codePaneWidth(), m.contentHeight())
	p.focus()
	return cmd
}

// newCodeSession creates a coding entry and opens it. It is the [新建编程]
// (New coding session) action: the row is persisted before Claude Code starts,
// so the entry exists even if the child fails to launch.
func (m *Model) newCodeSession() tea.Cmd {
	if m.store == nil {
		m.recordError("code", "本地 SQLite 不可用，无法保存编码会话")
		return nil
	}
	workDir, _ := os.Getwd()
	sessionID := uuid.NewString()
	name := fmt.Sprintf("编程 %d", len(m.codeList.sessions)+1)
	id, err := m.store.CreateCodeSession(name, sessionID, workDir)
	if err != nil {
		m.recordError("code", err.Error())
		return nil
	}
	m.codeList.sessions = append(m.codeList.sessions, store.CodeSession{
		ID:        id,
		Name:      name,
		SessionID: sessionID,
		WorkDir:   workDir,
		CreatedAt: time.Now(),
	})
	m.codeList.selected = len(m.codeList.sessions) - 1
	return m.openCodeSession(m.codeList.selected)
}

// restartCodePane replaces the current entry's session with a fresh one. It is
// what F3 does after the child reports that a session cannot be resumed.
func (m *Model) restartCodePane() tea.Cmd {
	idx := m.codePaneIdx
	if idx < 0 || idx >= len(m.codeList.sessions) {
		return nil
	}
	cs := m.codeList.sessions[idx]
	cs.SessionID = uuid.NewString()
	if cs.WorkDir == "" {
		cs.WorkDir, _ = os.Getwd()
	}
	m.codeList.sessions[idx] = cs
	if m.store != nil {
		if err := m.store.UpdateCodeSessionSession(cs.ID, cs.SessionID, cs.WorkDir); err != nil {
			m.recordError("code", err.Error())
		}
	}
	m.closeCodePane()
	return m.openCodeSession(idx)
}

// leaveCodePane hands the keyboard back to the chat without stopping the coding
// session: the process keeps running and its screen stays on the right.
func (m *Model) leaveCodePane() {
	if m.codePane != nil {
		m.codePane.blur()
	}
	m.focus = focusConvList
}

// setCodeFocus puts the keyboard in the pane (or leaves it) and keeps the
// emulator's focus state in step.
func (m *Model) setCodeFocus(focused bool) {
	if focused {
		if m.codePane == nil {
			return
		}
		m.focus = focusCode
		m.codePane.focus()
		return
	}
	if m.focus == focusCode {
		m.focus = focusConvList
	}
	if m.codePane != nil {
		m.codePane.blur()
	}
}

// closeCodePane stops the embedded session, if any. The entry keeps its Claude
// session id, so the next open resumes the conversation.
func (m *Model) closeCodePane() {
	if m.codePane != nil {
		m.codePane.close()
		m.codePane = nil
	}
	m.codePaneIdx = -1
	m.codePaneID = 0
	if m.focus == focusCode {
		m.focus = focusConvList
	}
}

// Close releases the embedded coding session. The chat command calls it after
// the Bubble Tea program returns so an idle claude child does not outlive the
// TUI that spawned it.
func (m *Model) Close() {
	m.closeCodePane()
}

// codePaneWidth is the width of the right-hand column: the terminal minus the
// sidebar and its divider.
func (m *Model) codePaneWidth() int {
	w := m.width
	if listW := m.sidebarWidth(); listW > 0 {
		w -= listW + 1
	}
	if w < 1 {
		w = 1
	}
	return w
}

// codeHint renders the placeholder shown in the message pane while the "编码"
// (coding) category is active (there are no IM messages to show there).
func (m *Model) codeHint() string {
	return titleStyle.Render("编码") + "\n\n" +
		mutedStyle.Render("点击左侧会话或 [新建编程]，右侧将直接打开 Claude Code 界面。") + "\n\n" +
		helpStyle.Render("会话保存在本地 SQLite；再次打开会续接上次的 Claude 会话。") + "\n" +
		helpStyle.Render("F2：在侧栏与编码面板之间切换焦点。")
}

// fetchHistory fetches the most recent messages for a conversation and persists
// them to the local cache, returning a historyLoadedMessage for the TUI loop. Used
// on conversation switch and on reconnect (to recover messages missed while
// disconnected; prependMessages dedups by ID).
func (m *Model) fetchHistory(convID string) tea.Cmd {
	client := m.client
	st := m.store
	return func() tea.Msg {
		msgs, err := client.FetchHistory(convID, 50)
		if err != nil {
			return errMessage{err: err}
		}
		// Persist the fresh history into the local cache for offline startup.
		if st != nil && len(msgs) > 0 {
			cached := make([]store.Message, 0, len(msgs))
			for _, hm := range msgs {
				cached = append(cached, store.Message{
					ID:          hm.ID,
					ConvID:      hm.ConvID,
					SenderID:    hm.SenderID,
					SenderName:  hm.SenderName,
					Content:     hm.Content,
					ContentType: hm.ContentType,
					CreateTime:  hm.CreateTime,
					IsBot:       hm.IsBot,
				})
			}
			_ = st.UpsertMessages(convID, cached)
		}
		return historyLoadedMessage{convID: convID, messages: msgs}
	}
}

func (m *Model) switchToSelectedConv() tea.Cmd {
	c := m.convList.SelectedConv()
	if c == nil {
		return nil
	}
	// Save the current draft for the previous conversation, restore the new
	// conversation's draft into the input box.
	if m.currentConvID != "" {
		prev := m.input.Text()
		m.drafts[m.currentConvID] = prev
		if m.store != nil {
			_ = m.store.PutDraft(m.currentConvID, prev)
		}
	}
	m.currentConvID = c.ID
	draft := m.drafts[c.ID]
	if _, ok := m.drafts[c.ID]; !ok && m.store != nil {
		if d, err := m.store.GetDraft(c.ID); err == nil {
			draft = d
			m.drafts[c.ID] = d
		}
	}
	m.input.SetText(draft)

	m.convList.clearUnread(c.ID)
	m.msgView.setConv(c.Name)
	m.msgView.clear()
	// Instant-load cached history so the view is populated without waiting on
	// the network; the async fetch below refreshes and dedups.
	if m.store != nil {
		if cached, err := m.store.ListMessages(c.ID, 50); err == nil && len(cached) > 0 {
			history := make([]ChatMessage, 0, len(cached))
			for _, cm := range cached {
				history = append(history, ChatMessage{
					ID:          cm.ID,
					SenderID:    cm.SenderID,
					SenderName:  cm.SenderName,
					Content:     cm.Content,
					ContentType: cm.ContentType,
					Time:        time.Unix(cm.CreateTime, 0),
					IsBot:       cm.IsBot,
				})
			}
			m.msgView.prependMessages(history)
		}
	}
	m.focus = focusInput
	// Reset per-conversation @-mention state and any open popup.
	m.participants = make(map[string]struct{})
	m.members = nil
	m.popup = popupNone
	m.popupItems = nil
	_ = m.client.Subscribe(c.ID)

	convID := c.ID
	client := m.client

	commandsCmd := func() tea.Msg {
		cmds, err := client.FetchCommands(convID)
		if err != nil {
			return commandsLoadedMessage{convID: convID, commands: nil}
		}
		return commandsLoadedMessage{convID: convID, commands: cmds}
	}
	membersCmd := func() tea.Msg {
		ms, err := client.FetchMembers(convID)
		if err != nil {
			return membersLoadedMessage{convID: convID, members: nil}
		}
		names := make([]string, 0, len(ms))
		for _, mm := range ms {
			if mm.Name != "" {
				names = append(names, mm.Name)
			}
		}
		return membersLoadedMessage{convID: convID, members: names}
	}
	cmds := []tea.Cmd{m.fetchHistory(convID), commandsCmd, membersCmd}
	return tea.Batch(cmds...)
}

// setActiveType switches the conversation category and filters the list.
func (m *Model) setActiveType(t string) tea.Cmd {
	// Leaving the 编码 (coding) category takes the keyboard out of the embedded terminal
	// but does not stop it: the session keeps running and resumes in place when
	// the category is shown again.
	if t != "code" {
		m.setCodeFocus(false)
	}
	m.activeType = t
	m.typeSel.selectType(t)
	if t == "code" {
		// "编码" (coding) shows the local coding-session list, not IM conversations.
		if m.codeList.selected >= len(m.codeList.sessions) {
			m.codeList.selected = len(m.codeList.sessions) - 1
		}
		m.convList.setTypeFilter(t)
		m.msgView.clear()
		m.msgView.setConv("编码")
		m.focus = focusConvList
		m.popup = popupNone
		m.popupItems = nil
		// A chat-side search has nothing to search in this category, and its keys
		// would otherwise compete with the terminal embedded on the right.
		m.search = searchNone
		m.searchQuery = ""
		// Re-arm the repaint stream a hidden pane stopped (see codeDirtyMessage).
		if m.codePane != nil {
			return m.codePane.waitEvent()
		}
		return nil
	}
	m.convList.setTypeFilter(t)
	return m.switchToSelectedConv()
}

// lastToken returns the final whitespace-delimited token of s, or "" when s is
// empty or ends in a space (i.e. the user has finished the current token).
func lastToken(s string) string {
	if s == "" || strings.HasSuffix(s, " ") {
		return ""
	}
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// enterAppendsSpace reports whether Enter should append a space instead of
// submitting: the input is a "/" command whose final token is a flag (e.g.
// "--level") still awaiting its value. Enter then inserts a space so the user
// can keep typing; once the line ends in a space, lastToken is empty and the
// next Enter actually submits.
func (m *Model) enterAppendsSpace() bool {
	text := m.input.Text()
	if !strings.HasPrefix(text, "/") {
		return false
	}
	return strings.HasPrefix(lastToken(text), "-")
}

func (m *Model) submitInput() tea.Cmd {
	text := strings.TrimSpace(m.input.Text())
	m.input.pushHistory(text)
	m.input.Clear()
	m.popup = popupNone
	m.popupItems = nil
	m.popupDismissed = false
	// Clear the saved draft for this conversation — it's being sent.
	if m.currentConvID != "" {
		delete(m.drafts, m.currentConvID)
		if m.store != nil {
			_ = m.store.DeleteDraft(m.currentConvID)
		}
	}
	// Persist the submitted input to global history for recall after restart.
	if m.store != nil && text != "" {
		_ = m.store.AddInputHistory("", text)
	}
	if text == "" {
		return nil
	}
	// Expand :emoji: shortcodes in plain messages (not commands).
	if !strings.HasPrefix(text, "/") {
		text = expandEmoji(text)
	}

	if strings.HasPrefix(text, "/") {
		fields := strings.Fields(text)
		if len(fields) > 0 && (fields[0] == "/exit" || fields[0] == "/quit") {
			return tea.Quit
		}
		// Global (client-side) commands take precedence and are handled in the
		// TUI — never sent to the server.
		name := strings.TrimPrefix(fields[0], "/")
		if m.reg != nil && m.reg.IsLocal(name) {
			return m.runLocalCommand(name, fields[1:])
		}
		// Dangerous remote commands require confirmation before running.
		if m.reg != nil && m.reg.IsDangerous(text) {
			m.awaitingConfirm = true
			m.pendingCmd = text
			m.recordWarn("command", "⚠ run "+text+" ? (y/n)")
			return nil
		}
		// Remote commands are sent to the chat as a plain "/..." message so the
		// chat parses the text and executes the command remotely. Fall
		// through to the message-send path below.
	}

	// The "编码" (coding) category has no IM conversation to send to — coding happens via
	// the [新建编程] (New coding session) button launching `harness code --native`. Ignore plain input.
	if m.activeType == "code" {
		return nil
	}

	return m.sendMessage(text)
}

// sendMessage optimistically shows a message as "pending" and sends it to the
// active conversation. The server ack/echo confirms it (matched by client id),
// avoiding both input latency and duplicates. This path also carries remote
// "/..." commands: they are delivered as plain text so the chat routes
// them to its command tree.
func (m *Model) sendMessage(text string) tea.Cmd {
	return m.sendMessageWithImages(text, nil)
}

// sendMessageWithImages is sendMessage for a message that carries images
// already uploaded — the second half of an attachment, whose first half is
// UploadAsset. The optimistic copy is shown as an image message so it renders
// as one immediately; the server's echo carries the id the thumbnail is later
// fetched by.
func (m *Model) sendMessageWithImages(text string, images []media.Ref) tea.Cmd {
	convID := ""
	if conv := m.convList.SelectedConv(); conv != nil {
		convID = conv.ID
	}
	clientMsgID, err := m.client.SendMessageWithImages(convID, text, images)
	if err != nil {
		m.recordError("send", err.Error())
		return nil
	}
	m.addParticipant(m.userName)
	assetID := payloadAssetID(images)
	m.msgView.appendMessage(ChatMessage{
		ID:           clientMsgID,
		SenderID:     m.userID,
		SenderName:   m.userName, // display name, not the login UUID
		Content:      text,
		ContentType:  contentTypeForSend(text, images),
		ImageAssetID: assetID,
		Time:         time.Now(),
		pending:      true,
	})
	if assetID == "" {
		return nil
	}
	return m.maybeFetchImage(clientMsgID, convID, "image", assetID)
}

// contentTypeForSend labels an outgoing message the way the server will. An
// image with no text is an image message rather than an empty text one, which
// is what makes the local echo render as the message the server will echo back.
func contentTypeForSend(text string, images []media.Ref) string {
	if len(images) > 0 && text == "" {
		return "image"
	}
	return "text"
}

func (m *Model) handleServerFrame(frame wshub.ServerFrame) tea.Cmd {
	rawPayload, _ := json.Marshal(frame.Payload)
	var fetchCmd, streamCmd tea.Cmd

	switch frame.Type {
	case wshub.FrameTypeMessage:
		var p wshub.MessagePayload
		if err := json.Unmarshal(rawPayload, &p); err == nil {
			sel := m.convList.SelectedConv()
			isActive := sel != nil && sel.ID == p.ConvID
			mentionsMe := m.userID != "" && strings.Contains(p.Content, "@"+m.userID)
			// If this echoes our own optimistic message, confirm it in place
			// instead of appending a duplicate.
			if p.ClientMsgID != "" && m.msgView.confirmMessage(p.ClientMsgID, p.ID) {
				return nil
			}
			if isActive {
				// Dedup by server id (e.g. reconnect re-delivery).
				if p.ID != "" && m.msgView.hasMessage(p.ID) {
					return nil
				}
				// A picture the run drew arrives as a message frame with no
				// backend id: it is not a Lark message, so there is none. The
				// asset id is its key instead — both for fetching the bytes and
				// for the view's dedup, which needs something stable to hold on to.
				msgID, assetID := p.ID, payloadAssetID(p.Images)
				if msgID == "" && assetID != "" {
					msgID = "asset:" + assetID
				}
				m.addParticipant(p.SenderName)
				m.msgView.appendMessage(ChatMessage{
					ID:           msgID,
					SenderID:     p.SenderID,
					SenderName:   p.SenderName,
					Content:      p.Content,
					ContentType:  p.ContentType,
					ImageAssetID: assetID,
					Time:         time.Unix(p.CreateTime, 0),
					IsBot:        p.IsBot,
				})
				fetchCmd = m.maybeFetchImage(msgID, p.ConvID, p.ContentType, assetID)
			} else {
				// Increment unread badge for the background conversation.
				m.convList.incrementUnread(p.ConvID)
			}
			// Ring the terminal bell for messages that need attention: an
			// @-mention of me, or a new message in a background conversation.
			if !p.IsBot && (mentionsMe || !isActive) {
				_, _ = os.Stdout.WriteString("\a")
			}
		}

	case wshub.FrameTypeAck:
		var p wshub.AckPayload
		if err := json.Unmarshal(rawPayload, &p); err == nil {
			if p.Error != "" {
				m.msgView.failMessage(p.ClientMsgID)
				m.recordError("send", p.Error)
			} else {
				m.msgView.confirmMessage(p.ClientMsgID, p.ServerID)
			}
		}

	case wshub.FrameTypeCommandOutput:
		var p wshub.CommandOutputPayload
		if err := json.Unmarshal(rawPayload, &p); err == nil {
			sender := p.AgentName
			if sender == "" {
				sender = "harness"
			}
			// Arm the "thinking" spinner on the first chunk of a stream.
			if !m.streaming {
				m.streaming = true
				streamCmd = m.spinner.Tick
			}
			m.msgView.appendChunk(sender, p.Chunk)
		}

	case wshub.FrameTypeCommandDone:
		var p wshub.CommandDonePayload
		if err := json.Unmarshal(rawPayload, &p); err == nil {
			m.streaming = false
			if p.Error != "" {
				m.recordError("command", p.Error)
			}
		}

	case wshub.FrameTypeError:
		var p wshub.ErrorPayload
		if err := json.Unmarshal(rawPayload, &p); err == nil {
			m.recordError("server", fmt.Sprintf("[%s] %s", p.Code, p.Message))
		}

	case wshub.FrameTypeConversationChanged:
		return m.refreshConversationsCmd()
	}
	return tea.Batch(fetchCmd, streamCmd)
}

// refreshConversationsCmd re-fetches the conversation list (Lark conversations
// plus robot/platform agents) and returns a message carrying the merged result.
func (m *Model) refreshConversationsCmd() tea.Cmd {
	return func() tea.Msg {
		convs, err := m.client.FetchConversations()
		if err != nil {
			return nil
		}
		agents, _ := m.client.FetchAgents()
		all := append(convs, chat.AgentsToConversations(agents)...)
		return conversationsRefreshedMessage{convs: all}
	}
}

// View implements tea.Model — returns a tea.View (Bubble Tea v2).
func (m *Model) View() tea.View {
	s := m.renderString()
	if plainMode {
		s = ansi.Strip(s)
	}
	v := tea.NewView(s)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = m.windowTitle()
	// The emulated terminal draws no cursor of its own; without this, a person
	// typing into Claude Code would not see where the text is going. The chat's
	// real terminal is asked to show it at the child's caret.
	if m.activeType == "code" && m.focus == focusCode && m.codePane != nil {
		// A very short terminal can leave the emulated screen taller than the
		// pane; a cursor in the clipped tail would land outside it.
		if x, y, shape, ok := m.codePane.cursor(); ok && y < m.contentHeight() {
			cur := tea.NewCursor(x+m.inputIndent(), y)
			cur.Shape = shape
			v.Cursor = cur
		}
	}
	return v
}

// windowTitle returns the terminal window/tab title, showing the active
// conversation so the terminal can be identified at a glance in tab switchers.
func (m *Model) windowTitle() string {
	if m.activeType == "code" && m.codePane != nil {
		return "harness chat — 编程 " + m.codePane.name
	}
	if c := m.convList.SelectedConv(); c != nil && c.Name != "" {
		return "harness chat — " + c.Name
	}
	return "harness chat"
}

func (m *Model) renderString() string {
	if m.width == 0 {
		return "Loading…"
	}

	if m.showErrorLog {
		return m.renderErrorLog()
	}

	if m.showHelp {
		return m.renderHelp()
	}

	// The Ctrl+S palette is a modal over the live chat, not a full-screen swap:
	// overlay it on the main view so the surrounding conversation stays visible.
	if m.search == searchGlobal {
		return m.overlay(m.renderMain(), m.renderGlobalSearch())
	}

	return m.renderMain()
}

// indentLines prefixes every line of a (possibly multi-line) string with n
// spaces, used to align the input box with the chat pane when a sidebar is
// present. n <= 0 leaves s unchanged.
func indentLines(s string, n int) string {
	if n <= 0 || s == "" {
		return s
	}
	pad := strings.Repeat(" ", n)
	return pad + strings.ReplaceAll(s, "\n", "\n"+pad)
}

// renderMain renders the normal (non-modal) layout: sidebar, message pane,
// input box, and status bar.
func (m *Model) renderMain() string {
	// Reflect focus in the sub-components so clicks/tab have a visible effect.
	m.typeSel.setFocused(m.focus == focusTypeList)
	m.convList.setFocused(m.focus == focusConvList || m.search == searchConvFilter)
	m.codeList.setFocused(m.focus == focusConvList && m.activeType == "code")
	m.msgView.setFocused(m.focus == focusMessages || m.search == searchMsgFind)
	m.input.setFocused(m.focus == focusInput || m.search == searchMsgFind)

	// Reflect an in-progress drag-selection so the message pane highlights the
	// selected rows while the button is held.
	if m.mouseSelection != nil && m.mouseSelection.panel == selMessages {
		m.msgView.setSelection(m.mouseSelection)
	} else {
		m.msgView.setSelection(nil)
	}

	// Re-apply sizes each frame: the input box height can change as the user
	// types multi-line text, so the panels must shrink/grow accordingly.
	m.applyPanelSizes()

	listW := m.sidebarWidth()
	contentH := m.contentHeight()
	var top string
	if listW > 0 {
		msgW := m.width - listW - 1
		if msgW < 1 {
			msgW = 1
		}
		// Sidebar: a horizontal tab strip (1 row), a divider, then the
		// conversation/code list.
		tabsPane := lipgloss.NewStyle().
			Width(listW).MaxWidth(listW).
			Height(1).MaxHeight(1).
			Render(m.typeSel.view())
		tabDivider := lipgloss.NewStyle().
			Width(listW).MaxWidth(listW).
			Render(dividerStyle.Render(strings.Repeat("─", listW)))
		midView := m.convList.view()
		if m.activeType == "code" {
			midView = m.codeList.view()
		}
		listH := contentH - sidebarHeaderRows
		if listH < 1 {
			listH = 1
		}
		convPane := lipgloss.NewStyle().
			Width(listW).MaxWidth(listW).
			Height(listH).MaxHeight(listH).
			Render(midView)
		sidePane := lipgloss.JoinVertical(lipgloss.Top, tabsPane, tabDivider, convPane)
		msgView := m.msgView.view()
		if m.activeType == "code" {
			if m.codePane != nil {
				msgView = m.codePane.render()
			} else {
				msgView = m.codeHint()
			}
		}
		msgPane := lipgloss.NewStyle().
			Width(msgW).MaxWidth(msgW).
			Height(contentH).MaxHeight(contentH).
			Render(msgView)
		divider := strings.Repeat("│\n", contentH)
		top = lipgloss.JoinHorizontal(lipgloss.Top, sidePane, mutedStyle.Render(divider), msgPane)
	} else {
		msgView := m.msgView.view()
		if m.activeType == "code" && m.codePane != nil {
			msgView = m.codePane.render()
		}
		msgPane := lipgloss.NewStyle().
			Width(m.width).MaxWidth(m.width).
			Height(contentH).MaxHeight(contentH).
			Render(msgView)
		top = msgPane
	}

	// Status bar: mode badge · connection · unread total · current conversation.
	hr := m.statusBar()

	// Indent the input prompt so its "> " lines up with the chat (message) pane.
	inputLine := indentLines(m.input.view(), m.inputIndent())

	// The message-find query stays inline on the input line; other status
	// messages render as their own full-width line (see statusBarLines()).
	findInline := ""
	if m.search == searchMsgFind {
		pos := ""
		if n := len(m.msgView.matchLines); n > 0 {
			pos = fmt.Sprintf(" (%d/%d)", m.msgView.matchIdx+1, n)
		} else if m.searchQuery != "" {
			pos = " (no match)"
		}
		findInline = "  " + searchPromptStyle.Render("find: "+m.searchQuery+pos) +
			helpStyle.Render("  ↑/↓ prev/next  Esc cancel")
	}

	// A completion popup (command "/" or "@" mention) sits above the input line.
	popupView := ""
	if m.popup != popupNone && len(m.popupItems) > 0 {
		popupView = m.renderPopup() + "\n"
	}
	inputArea := popupView + inputLine + findInline

	// The ephemeral status message (ERROR/WARNING/info) sits directly ABOVE the
	// input. Because contentHeight() already reserves its row (statusBarLines),
	// showing/hiding it grows or shrinks the message area instead of shifting the
	// input box (no jitter while typing).
	body := top + "\n"
	if statusLine := m.renderStatusMessage(); statusLine != "" && m.statusBarLines() > 0 {
		body += statusLine + "\n"
	}
	// The 编码 (coding) category has no chat input: the terminal inside the pane is where
	// typing goes, so the input line (and its popup) are not rendered at all.
	if m.activeType == "code" {
		body += dividerStyle.Render(strings.Repeat("─", m.width)) + "\n"
		body += hr + "\n"
		return body
	}
	body += inputArea + "\n"
	// A blank line separates the input box from the divider below it so the input
	// and the status bar are not glued together.
	body += "\n"
	// A divider separates the input box from the status bar below it.
	body += dividerStyle.Render(strings.Repeat("─", m.width)) + "\n"
	body += hr + "\n"

	return body
}

// overlay centers a modal box over a full-screen background using lipgloss's
// Layer compositor. The background (the live chat UI) stays visible around the
// box, preserving context that a full-screen swap would lose.
func (m *Model) overlay(bg, box string) string {
	if m.width <= 0 || m.height <= 0 {
		return box
	}
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x := (m.width - bw) / 2
	if x < 0 {
		x = 0
	}
	y := (m.height - bh) / 2
	if y < 0 {
		y = 0
	}
	compositor := lipgloss.NewCompositor(
		lipgloss.NewLayer(bg),
		lipgloss.NewLayer(box).X(x).Y(y),
	)
	return compositor.Render()
}

// modeBadge returns a short label for the current interaction mode.
func (m *Model) modeBadge() string {
	switch {
	case m.focus == focusCode:
		return "code"
	case m.popup == popupCommand:
		return "CMD"
	case m.popup == popupMention:
		return "@"
	case m.popup == popupEmoji:
		return ":"
	case m.search == searchGlobal:
		return m.paletteScope()
	case m.search == searchConvFilter, m.search == searchMsgFind:
		return "SEARCH"
	case m.focus == focusInput:
		return "chat"
	case m.focus == focusMessages:
		return "scroll"
	default:
		return "list"
	}
}

// statusBar renders the bar between the panels and the input: mode badge,
// connection indicator, unread total, and the current conversation name.
func (m *Model) statusBar() string {
	badge := focusedTitleStyle.Render(" " + m.modeBadge() + " ")

	conn := successStyle.Render("● online")
	if !m.connected {
		conn = errorStyle.Render("○ offline")
	}

	unread := 0
	for _, n := range m.convList.unread {
		unread += n
	}
	unreadStr := ""
	if unread > 0 {
		unreadStr = unreadBadge.Render(fmt.Sprintf(" ✉ %d ", unread))
	}

	// A streaming bot response shows an animated "thinking" indicator.
	streamStr := ""
	if m.streaming {
		streamStr = " " + m.spinner.View() + " " + promptStyle.Render("thinking")
	}

	convName := ""
	if c := m.convList.SelectedConv(); c != nil {
		convName = c.Name
	}
	if m.activeType == "code" {
		if m.codePane != nil {
			hint := "F2 编码面板"
			if m.focus == focusCode {
				hint = "F2 侧栏"
			}
			if m.codePane.exited.Load() {
				hint += " · F3 重开"
			}
			convName = "💻 " + m.codePane.name + " · " + hint
		} else {
			convName = "💻 编码"
		}
	}

	left := badge + " " + conn + unreadStr + streamStr + " " + mutedStyle.Render(m.activeType)
	right := mutedStyle.Render(convName)
	// Pad between left and right to fill the width.
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// renderGlobalSearch renders the unified Ctrl+S palette as a centered modal.
func (m *Model) renderGlobalSearch() string {
	// Wide modal (~90% of the terminal) so a command + its description fit on one
	// line without truncation.
	boxW := m.width * 9 / 10
	if boxW < 40 {
		boxW = 40
	}
	if boxW > m.width-4 {
		boxW = m.width - 4
	}

	// Render the query with a block cursor at the InputBox's cursor position.
	qr := m.paletteInput.Runes()
	qc := m.paletteInput.Cursor()
	if qc < 0 || qc > len(qr) {
		qc = len(qr)
	}
	queryLine := searchPromptStyle.Render(m.paletteScope()+" ▸ ") + string(qr[:qc]) + "█" + string(qr[qc:])

	var rows []string
	rows = append(rows, queryLine)
	rows = append(rows, mutedStyle.Render(strings.Repeat("─", boxW)))

	maxRows := m.height / 2
	if maxRows < 3 {
		maxRows = 3
	}
	if len(m.globalResults) == 0 {
		rows = append(rows, mutedStyle.Render("  无匹配项"))
	}

	// Window the results around the selection so ↑/↓ (and the mouse wheel) scroll
	// through the whole list instead of stopping at a static "+N more".
	start := 0
	if m.globalSel >= maxRows {
		start = m.globalSel - maxRows + 1
	}
	end := start + maxRows
	if end > len(m.globalResults) {
		end = len(m.globalResults)
	}
	if start > 0 {
		rows = append(rows, mutedStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	lastGroup := ""
	for i := start; i < end; i++ {
		it := m.globalResults[i]
		if it.group != "" && it.group != lastGroup {
			rows = append(rows, sectionHeaderStyle.Render(it.group))
			lastGroup = it.group
		}
		label := it.icon + " " + it.label
		if it.desc != "" {
			label = fmt.Sprintf("%-22s %s", label, mutedStyle.Render(it.desc))
		}
		label = truncate(label, boxW-2)
		switch {
		case it.kind == palHint:
			rows = append(rows, mutedStyle.Render(label))
		case i == m.globalSel:
			rows = append(rows, selectedConvStyle.Render(label))
		default:
			rows = append(rows, normalConvStyle.Render(label))
		}
	}
	if end < len(m.globalResults) {
		rows = append(rows, mutedStyle.Render(fmt.Sprintf("  … +%d more", len(m.globalResults)-end)))
	}
	rows = append(rows, "")
	rows = append(rows, helpStyle.Render("↑/↓ 选择  Tab 补全  Enter 确定  Esc 取消    前缀：直接输入=会话  #群  @人  /命令  ?搜消息  :emoji"))

	box := searchBoxStyle.Width(boxW).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return box
}

// renderErrorLog renders the full-screen error log viewer (scrollable via a
// bubbles/viewport).
func (m *Model) renderErrorLog() string {
	var sb strings.Builder

	// Header.
	header := titleStyle.Render("Error Log") + mutedStyle.Render(fmt.Sprintf(" (%d entries)", m.errorLog.size))
	sb.WriteString(header + "\n")
	sb.WriteString(mutedStyle.Render(strings.Repeat("─", m.width)) + "\n")

	entries := m.errorLog.all()
	if len(entries) == 0 {
		sb.WriteString(mutedStyle.Render("No errors recorded.") + "\n")
	} else {
		// Build one display line per entry line (entries may span multiple lines).
		lines := make([]string, 0, len(entries)*2)
		for _, e := range entries {
			ts := timeStyle.Render("[" + e.Timestamp.Format("15:04:05") + "]")
			sourceTag := errorSourceStyle.Render(e.Source)
			lines = append(lines, fmt.Sprintf("%s %s:", ts, sourceTag))
			for _, l := range strings.Split(e.Message, "\n") {
				lines = append(lines, "  "+l)
			}
		}
		// Reserve header(2) + help(1) rows for the fixed chrome.
		m.errorVP.SetWidth(m.width)
		m.errorVP.SetHeight(m.height - 3)
		m.errorVP.SetContentLines(lines)
		sb.WriteString(m.errorVP.View())
	}

	sb.WriteString(helpStyle.Render("Ctrl+L:close  Esc/q:close  ↑/↓:scroll  PgUp/PgDn:scroll"))

	return sb.String()
}
