// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"code.feizaonet.com/ai/harness/internal/harness/chat/renderer"
)

// Markdown detection: a bot message is rendered through glamour only when it
// actually contains Markdown structure. The previous heuristic (ContainsAny over
// "#*`>|") misclassified plain-text command output (e.g. cobra's `/help`, whose
// `Use "/ <command> --help"` tip contains a literal ">") as Markdown, which
// collapsed the two-space indentation used to align command names.
var (
	reMDHeading = regexp.MustCompile(`(?m)^#{1,6}\s`)
	reMDBold    = regexp.MustCompile(`\*\*[^*]+\*\*|__[^_]+__`)
	reMDCode    = regexp.MustCompile("`[^`]+`")
	reMDFence   = regexp.MustCompile("(?m)^```")
	reMDQuote   = regexp.MustCompile(`(?m)^>\s`)
	reMDList    = regexp.MustCompile(`(?m)^\s*([-*+]|\d+\.)\s`)
	reMDTable   = regexp.MustCompile(`(?m)^\|`)
	reMDLink    = regexp.MustCompile(`\[[^\]]+\]\([^)]+\)`)
)

// looksLikeMarkdown reports whether s contains enough Markdown structure to
// justify rendering it through glamour. It deliberately ignores a bare ">" that
// is not a blockquote (e.g. "<command>") and single-asterisk italics, so plain
// text with two-space indentation is left untouched.
func looksLikeMarkdown(s string) bool {
	return reMDHeading.MatchString(s) ||
		reMDBold.MatchString(s) ||
		reMDCode.MatchString(s) ||
		reMDFence.MatchString(s) ||
		reMDQuote.MatchString(s) ||
		reMDList.MatchString(s) ||
		reMDTable.MatchString(s) ||
		reMDLink.MatchString(s)
}

// senderPalette is a small set of distinct, readable hex colors. Each sender is
// mapped to a stable color by hashing their name, so the same person always
// shows in the same color.
var senderPalette = []string{
	"#34D399", // emerald
	"#60A5FA", // blue
	"#F472B6", // pink
	"#FBBF24", // amber
	"#A78BFA", // violet
	"#22D3EE", // cyan
	"#FB923C", // orange
	"#4ADE80", // green
}

// stableNameStyle returns a bold style whose color is stable per name.
func stableNameStyle(name string) lipgloss.Style {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	hex := senderPalette[h.Sum32()%uint32(len(senderPalette))]
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Bold(true)
}

// linkSpan is a URL found in a rendered message line, with its display-column
// range (start inclusive, end exclusive) so a mouse click can hit-test it.
type linkSpan struct {
	url        string
	start, end int
}

// detectLinks finds the URLs in a rendered (possibly ANSI-styled) line and
// returns their display-column spans. ANSI is stripped first so the columns map
// to the on-screen position; the "http" precheck keeps the common (no-link)
// case cheap.
func detectLinks(s string) []linkSpan {
	if !strings.Contains(s, "http") {
		return nil
	}
	visible := ansi.Strip(s)
	locs := reURL.FindAllStringIndex(visible, -1)
	if len(locs) == 0 {
		return nil
	}
	spans := make([]linkSpan, 0, len(locs))
	for _, loc := range locs {
		spans = append(spans, linkSpan{
			url:   visible[loc[0]:loc[1]],
			start: runewidth.StringWidth(visible[:loc[0]]),
			end:   runewidth.StringWidth(visible[:loc[1]]),
		})
	}
	return spans
}

// linkAtCol returns the URL at display-column col of the given rendered line,
// or "" when the column is not over a link.
func (mv *MessageView) linkAtCol(lineIdx, col int) string {
	if lineIdx < 0 || lineIdx >= len(mv.lineLinks) {
		return ""
	}
	for _, ls := range mv.lineLinks[lineIdx] {
		if col >= ls.start && col < ls.end {
			return ls.url
		}
	}
	return ""
}

// ChatMessage is a message displayed in the message view.
type ChatMessage struct {
	ID          string
	SenderID    string
	SenderName  string
	Content     string
	ContentType string // "text"|"image"|"file"|"audio"|"post"|"card"|etc.
	// ImageAssetID names where an image's bytes are read from when the message
	// did not come from the IM backend — a picture the run drew, or one this
	// client just uploaded. Empty means the bytes are fetched by message id from
	// the backend, which is the only thing a Lark message offers.
	ImageAssetID string
	Time         time.Time
	IsBot        bool
	pending      bool // optimistic message awaiting server ack
	failed       bool // send failed (server ack carried an error)

	// chunks accumulates streamed fragments appended by appendChunk. Keeping the
	// fragments separate (rather than `Content += chunk`) avoids O(n²) string
	// copying on long streaming responses. Read the effective text via content().
	chunks []string
}

// content returns the full message text, materializing any streamed fragments.
// Ordinary (non-streamed) messages return Content unchanged.
func (m ChatMessage) content() string {
	if len(m.chunks) == 0 {
		return m.Content
	}
	return m.Content + strings.Join(m.chunks, "")
}

// MessageView is the right-panel component showing the conversation messages.
// Scrolling is delegated to bubbles/viewport; composeLines() still builds the
// (markdown/image/mention) display lines that the viewport renders.
type MessageView struct {
	convName string
	messages []ChatMessage
	width    int
	height   int
	focused  bool // true when this panel has keyboard focus

	// sel is the in-progress mouse drag-selection (nil when idle), whose row
	// range drives the selection highlight in view().
	sel *selection

	// vp is the scrollable transcript. Its height is the panel height minus the
	// fixed title + divider rows (set in setSize).
	vp viewport.Model

	// followBottom tracks whether the view should stick to the newest message.
	// It is true at rest; the user scrolling up (scrollUp) turns it off so new
	// messages surface a "N new" float instead of yanking the view down.
	followBottom bool

	// Ctrl+F search state.
	searchQuery string
	matchLines  []int // indices into renderLines() that contain the query
	matchIdx    int

	// lineOwners[i] is the sender name owning raw line i (for click-to-mention).
	lineOwners []string

	// lineLinks[i] holds the URLs in raw line i (for click-to-open). Each span
	// stores the URL and its display-column range in the rendered line.
	lineLinks [][]linkSpan

	// selfName is the logged-in user's name/id, used to style own messages and
	// highlight messages that @-mention the user.
	selfName string

	// imgs renders image messages into display lines (owned by the Model).
	imgs *imageRenderer

	// byID indexes message IDs to slice positions so dedup (hasMessage) and
	// optimistic-ack re-keying (confirmMessage) are O(1) instead of a linear scan.
	byID map[string]int

	// newBelow counts messages that arrived while the user was scrolled up
	// (for the "↓ N new messages" title indicator).
	newBelow int

	// selectedIdx is the message-level selection cursor (-1 = follow latest).
	// y/r/o (copy/reply/open) act on this message when set instead of the latest.
	selectedIdx int

	// lineMsgIdx[i] is the message index owning raw line i (-1 for separator
	// lines), used to scroll a selected message into view.
	lineMsgIdx []int

	// composeLines memoisation: the composed raw/styled slices are cached and
	// only recomputed when the content, selection, size, or theme changes. This
	// keeps per-frame renders cheap for long transcripts and under mouse-motion
	// floods (drag tracking).
	contentVersion uint64
	lastKey        composeKey
	cachedRaw      []string
	cachedStyled   []string
}

// composeKey is the cache key for composeLinesCached.
type composeKey struct {
	version uint64
	sel     int
	width   int
	height  int
	dark    bool
}

// bump invalidates the compose cache; call on any message-content mutation.
func (mv *MessageView) bump() { mv.contentVersion++ }

func (mv *MessageView) setSelf(name string) { mv.selfName = name }

func (mv *MessageView) setImageRenderer(r *imageRenderer) { mv.imgs = r }

// jumpToBottom scrolls to the latest message and clears the new-message float
// and any message selection (follow latest again).
func (mv *MessageView) jumpToBottom() {
	mv.followBottom = true
	mv.vp.GotoBottom()
	mv.newBelow = 0
	mv.selectedIdx = -1
}

// latestContent returns the content text of the most recent message, or "".
func (mv *MessageView) latestContent() string {
	if len(mv.messages) == 0 {
		return ""
	}
	return mv.messages[len(mv.messages)-1].content()
}

// selectedMessage returns the currently selected message, falling back to the
// latest message when no message is explicitly selected (selectedIdx == -1).
func (mv *MessageView) selectedMessage() (ChatMessage, bool) {
	if len(mv.messages) == 0 {
		return ChatMessage{}, false
	}
	if mv.selectedIdx < 0 || mv.selectedIdx >= len(mv.messages) {
		return mv.messages[len(mv.messages)-1], true
	}
	return mv.messages[mv.selectedIdx], true
}

// selectedContent returns the content of the selected (or latest) message.
func (mv *MessageView) selectedContent() string {
	message, ok := mv.selectedMessage()
	if !ok {
		return ""
	}
	return message.content()
}

// selectPrevMessage moves the selection cursor to the previous message and scrolls
// it into view. The first call (from "follow latest") selects the latest message.
func (mv *MessageView) selectPrevMessage() {
	n := len(mv.messages)
	if n == 0 {
		return
	}
	if mv.selectedIdx < 0 {
		mv.selectedIdx = n - 1
	} else if mv.selectedIdx > 0 {
		mv.selectedIdx--
	}
	mv.scrollToSelected()
}

// selectNextMessage moves the selection cursor to the next message and scrolls it
// into view.
func (mv *MessageView) selectNextMessage() {
	n := len(mv.messages)
	if n == 0 {
		return
	}
	if mv.selectedIdx < 0 {
		mv.selectedIdx = 0
	} else if mv.selectedIdx < n-1 {
		mv.selectedIdx++
	}
	mv.scrollToSelected()
}

// scrollToSelected ensures the selected message's first line is visible.
func (mv *MessageView) scrollToSelected() {
	if mv.selectedIdx < 0 {
		return
	}
	mv.followBottom = false
	// Refresh lineMsgIdx so the scan sees the current message list.
	mv.composeLinesCached()
	for i, mi := range mv.lineMsgIdx {
		if mi == mv.selectedIdx {
			mv.vp.EnsureVisible(i, 0, 0)
			return
		}
	}
}

// renderContent returns the display string for a message based on its content type.
func renderContent(message ChatMessage, wrapW int) string {
	c := message.content()
	switch message.ContentType {
	case "image":
		return mutedStyle.Render("[📷 图片]")
	case "file":
		name := c
		if name == "" {
			name = "file"
		}
		return mutedStyle.Render("[📎 文件: " + name + "]")
	case "audio":
		return mutedStyle.Render("[🔊 语音消息]")
	case "sticker":
		return mutedStyle.Render("[贴纸]")
	case "post":
		// Rich text — render as Markdown so formatting is preserved.
		if c != "" {
			return renderer.Render(c, wrapW, darkMode)
		}
		return mutedStyle.Render("[富文本消息]")
	case "card", "interactive":
		// Interactive cards contain Markdown (lark_md) — render it.
		if c != "" {
			return renderer.Render(c, wrapW, darkMode)
		}
		return mutedStyle.Render("[卡片消息]")
	case "tool":
		// Agent tool-call / result lines are short and pre-formatted; render muted.
		return mutedStyle.Render(c)
	default:
		// Plain text or bot Markdown output.
		if message.IsBot && looksLikeMarkdown(c) {
			return renderer.Render(c, wrapW, darkMode)
		}
		return renderer.HighlightMentions(c)
	}
}

// senderLabel returns a non-empty display name for the message sender,
// falling back to the sender ID and finally a placeholder.
func senderLabel(message ChatMessage) string {
	if message.SenderName != "" {
		return message.SenderName
	}
	if message.SenderID != "" {
		return message.SenderID
	}
	return "unknown"
}

func newMessageView() *MessageView {
	return &MessageView{
		byID:         make(map[string]int),
		followBottom: true,
		vp:           viewport.New(),
	}
}

func (mv *MessageView) setSize(width, height int) {
	mv.width = width
	mv.height = height
	// Reserve the fixed title + divider rows; the viewport fills the rest.
	mv.vp.SetWidth(width)
	mv.vp.SetHeight(height - 2)
	if mv.vp.Height() < 1 {
		mv.vp.SetHeight(1)
	}
}

func (mv *MessageView) setFocused(f bool) {
	mv.focused = f
}

// setSelection records the in-progress drag-selection (nil clears it). Only the
// row range is used for the highlight.
func (mv *MessageView) setSelection(sel *selection) {
	mv.sel = sel
}

func (mv *MessageView) setConv(name string) {
	mv.convName = name
	mv.messages = nil
	mv.byID = make(map[string]int)
	mv.followBottom = true
	mv.vp.GotoTop()
	mv.selectedIdx = -1
	mv.clearSearch()
	mv.bump()
}

// clear removes all messages from the view.
func (mv *MessageView) clear() {
	mv.messages = nil
	mv.byID = make(map[string]int)
	mv.followBottom = true
	mv.vp.GotoTop()
	mv.selectedIdx = -1
	mv.clearSearch()
	mv.bump()
}

// prependMessages inserts a batch of messages at the top in one allocation,
// then sorts the combined slice by CreateTime so history and any already-appended
// real-time messages appear in correct chronological order.
// Messages whose ID is already present are skipped (dedup), so re-loading a
// cached history does not duplicate messages.
// Always returns the view to the bottom so the latest message is visible.
func (mv *MessageView) prependMessages(msgs []ChatMessage) {
	if mv.byID == nil {
		mv.byID = make(map[string]int)
	}
	fresh := make([]ChatMessage, 0, len(msgs))
	for _, message := range msgs {
		if message.ID != "" {
			if _, ok := mv.byID[message.ID]; ok {
				continue
			}
		}
		fresh = append(fresh, message)
	}
	mv.messages = append(fresh, mv.messages...)
	sort.Slice(mv.messages, func(i, j int) bool {
		return mv.messages[i].Time.Before(mv.messages[j].Time)
	})
	mv.rebuildIndex()
	mv.followBottom = true
	mv.bump()
}

// rebuildIndex reconstructs byID from the current message slice. It is called
// whenever positions change (prepend+sort), keeping the O(1) lookup accurate.
func (mv *MessageView) rebuildIndex() {
	if mv.byID == nil {
		mv.byID = make(map[string]int)
	}
	clear(mv.byID)
	for i := range mv.messages {
		if mv.messages[i].ID != "" {
			mv.byID[mv.messages[i].ID] = i
		}
	}
}

func (mv *MessageView) appendMessage(message ChatMessage) {
	mv.messages = append(mv.messages, message)
	if message.ID != "" {
		if mv.byID == nil {
			mv.byID = make(map[string]int)
		}
		mv.byID[message.ID] = len(mv.messages) - 1
	}
	if !mv.followBottom {
		// User is reading earlier history — don't yank them to the bottom;
		// surface a "N new messages" title indicator instead.
		mv.newBelow++
	}
	mv.bump()
}

// hasMessage reports whether a message with the given id is already present.
func (mv *MessageView) hasMessage(id string) bool {
	if id == "" {
		return false
	}
	_, ok := mv.byID[id]
	return ok
}

// confirmMessage marks the optimistic message with clientMsgID as delivered,
// re-keying it to the server-assigned id. Returns true if found.
func (mv *MessageView) confirmMessage(clientMsgID, serverID string) bool {
	i, ok := mv.byID[clientMsgID]
	if !ok {
		return false
	}
	mv.messages[i].pending = false
	mv.messages[i].failed = false
	if serverID != "" {
		delete(mv.byID, clientMsgID)
		mv.messages[i].ID = serverID
		mv.byID[serverID] = i
	}
	mv.bump()
	return true
}

// failMessage marks the optimistic message with clientMsgID as failed.
func (mv *MessageView) failMessage(clientMsgID string) {
	i, ok := mv.byID[clientMsgID]
	if !ok {
		return
	}
	mv.messages[i].pending = false
	mv.messages[i].failed = true
	mv.bump()
}

// appendChunk appends a text chunk to the last message, creating one if needed.
// Used for streaming command output. Chunks are collected into a slice (rather
// than concatenated into Content) to keep streaming linear in output size.
func (mv *MessageView) appendChunk(senderName, chunk string) {
	mv.appendTypedChunk(senderName, chunk, "")
}

// appendTypedChunk is appendChunk for streaming output that is not the answer —
// a model's reasoning, a tool log — so it renders through the content type's
// style (muted, pre-formatted) instead of as bot Markdown.
func (mv *MessageView) appendTypedChunk(senderName, chunk, contentType string) {
	if len(mv.messages) > 0 {
		last := &mv.messages[len(mv.messages)-1]
		if last.SenderName == senderName && last.ContentType == contentType {
			last.chunks = append(last.chunks, chunk)
			mv.bump()
			return
		}
	}
	mv.messages = append(mv.messages, ChatMessage{
		SenderName:  senderName,
		ContentType: contentType,
		chunks:      []string{chunk},
		Time:        time.Now(),
		IsBot:       true,
	})
	mv.bump()
}

func (mv *MessageView) scrollUp(n int) {
	mv.followBottom = false
	mv.vp.ScrollUp(n)
}

func (mv *MessageView) scrollDown(n int) {
	mv.vp.ScrollDown(n)
	if mv.vp.AtBottom() {
		mv.followBottom = true
		mv.newBelow = 0
	}
}

// visibleLines returns the number of content rows the viewport shows, used by
// callers to size page-scroll steps.
func (mv *MessageView) visibleLines() int {
	if mv.vp.Height() < 1 {
		return 1
	}
	return mv.vp.Height()
}

// ── Ctrl+F search ───────────────────────────────────────────────────────────

// setSearch stores the query, recomputes matching lines, and scrolls to the
// first match. The query is treated as a case-insensitive regular expression
// when it compiles, falling back to a substring match otherwise. An empty query
// clears the search.
func (mv *MessageView) setSearch(q string) {
	mv.searchQuery = q
	mv.matchLines = nil
	mv.matchIdx = 0
	if q == "" {
		return
	}
	re, err := regexp.Compile("(?i)" + q)
	for i, l := range mv.renderLines() {
		if err != nil {
			if strings.Contains(strings.ToLower(l), strings.ToLower(q)) {
				mv.matchLines = append(mv.matchLines, i)
			}
		} else if re.MatchString(l) {
			mv.matchLines = append(mv.matchLines, i)
		}
	}
	mv.scrollToMatch()
}

func (mv *MessageView) clearSearch() {
	mv.searchQuery = ""
	mv.matchLines = nil
	mv.matchIdx = 0
}

func (mv *MessageView) nextMatch() {
	if len(mv.matchLines) == 0 {
		return
	}
	mv.matchIdx = (mv.matchIdx + 1) % len(mv.matchLines)
	mv.scrollToMatch()
}

func (mv *MessageView) prevMatch() {
	if len(mv.matchLines) == 0 {
		return
	}
	mv.matchIdx = (mv.matchIdx - 1 + len(mv.matchLines)) % len(mv.matchLines)
	mv.scrollToMatch()
}

// scrollToMatch makes the current match line visible via the viewport.
func (mv *MessageView) scrollToMatch() {
	if len(mv.matchLines) == 0 {
		return
	}
	mv.followBottom = false
	mv.vp.EnsureVisible(mv.matchLines[mv.matchIdx], 0, 0)
}

// composeLines builds the display lines for all messages, returning parallel
// raw (plain-text) and styled slices of identical length and order. Each
// message renders as:
//
//	[rel-time] name:
//	<content line 1>
//	<content line 2>
//
// with a blank separator line between consecutive messages. Self messages are
// right-aligned primary bubbles; other senders get a stable-coloured left bar;
// bot markdown is left flush. A centered date divider is inserted whenever the
// day changes. The raw slice is used for search matching; the styled slice is
// what the viewport renders.
func (mv *MessageView) composeLines() (raw, styled []string) {
	mv.lineOwners = mv.lineOwners[:0]
	mv.lineMsgIdx = mv.lineMsgIdx[:0]
	prevSender := ""
	prevTime := time.Time{}
	prevDay := ""
	for mi, message := range mv.messages {
		name := senderLabel(message)
		isSelf := mv.selfName != "" && (message.SenderName == mv.selfName || message.SenderID == mv.selfName)
		// A message @-mentions me if its text contains "@<self>".
		mentionsMe := mv.selfName != "" && !isSelf &&
			strings.Contains(message.content(), "@"+mv.selfName)

		// Merge consecutive messages from the same sender within 5 minutes:
		// skip the repeated "[time] name:" header, just show the content.
		merged := mi > 0 && name == prevSender &&
			message.Time.Sub(prevTime) >= 0 && message.Time.Sub(prevTime) < 5*time.Minute

		if mi > 0 && !merged {
			raw = append(raw, "")
			styled = append(styled, "")
			mv.lineOwners = append(mv.lineOwners, "")
			mv.lineMsgIdx = append(mv.lineMsgIdx, -1)
		}

		// A centered date divider when the conversation crosses into a new day.
		if day := message.Time.Format("2006-01-02"); day != prevDay {
			sep := mv.dateSeparator(message.Time)
			raw = append(raw, sep)
			styled = append(styled, dateSepStyle.Render(sep))
			mv.lineOwners = append(mv.lineOwners, "")
			mv.lineMsgIdx = append(mv.lineMsgIdx, -1)
			prevDay = day
		}

		if !merged {
			ts := relativeTime(message.Time)
			nameStyle := stableNameStyle(name)
			switch {
			case message.IsBot:
				nameStyle = senderBotStyle
			case isSelf:
				nameStyle = senderSelfStyle
			}
			marker := ""
			if isSelf {
				marker = selfMarkerStyle.Render(" ‹me")
			}
			if message.pending {
				marker += mutedStyle.Render(" ⏳")
			} else if message.failed {
				marker += errorStyle.Render(" ✗ failed")
			}
			raw = append(raw, ts+" "+name+":")
			header := timeStyle.Render(ts) + " " + nameStyle.Render(name) + ":" + marker
			if isSelf {
				header = rightAlign(header, mv.width)
			}
			if mi == mv.selectedIdx {
				header = selectedConvStyle.Render(header)
			}
			styled = append(styled, header)
			mv.lineOwners = append(mv.lineOwners, name)
			mv.lineMsgIdx = append(mv.lineMsgIdx, mi)
		}

		if isSelf {
			// Own messages: a right-aligned primary bubble (plain text, so the
			// background fill cannot corrupt inner ANSI).
			rawLines, styledLines := mv.renderSelfLines(message, mv.width)
			for i := range rawLines {
				raw = append(raw, rawLines[i])
				styled = append(styled, styledLines[i])
				mv.lineOwners = append(mv.lineOwners, name)
				mv.lineMsgIdx = append(mv.lineMsgIdx, mi)
			}
		} else {
			// Other senders get a stable-coloured left bar; @me messages keep the
			// higher-priority yellow mention bar; bot markdown is flush left.
			bar := ""
			if mentionsMe {
				bar = mentionBarStyle.Render("▎")
			} else if !message.IsBot {
				bar = stableBar(name)
			}
			// Hard-wrap each content line to the pane width so one logical line ==
			// one visual row. This keeps scroll math (PgUp/PgDn) correct for long
			// messages and prevents any single message from silently overflowing.
			wrapW := mv.width
			if bar != "" {
				wrapW-- // reserve a column for the left bar
			}
			rawLines, styledLines := mv.renderMessageLines(message, wrapW)
			for i := range rawLines {
				raw = append(raw, rawLines[i])
				if bar != "" {
					styled = append(styled, bar+styledLines[i])
				} else {
					styled = append(styled, styledLines[i])
				}
				mv.lineOwners = append(mv.lineOwners, name)
				mv.lineMsgIdx = append(mv.lineMsgIdx, mi)
			}
		}

		prevSender = name
		prevTime = message.Time
	}

	// Rebuild the per-line link spans (parallel to raw/styled) for click-to-open.
	mv.lineLinks = mv.lineLinks[:0]
	for _, s := range styled {
		mv.lineLinks = append(mv.lineLinks, detectLinks(s))
	}

	return raw, styled
}

// dateSeparator renders a centered "── YYYY-MM-DD ──" day divider.
func (mv *MessageView) dateSeparator(t time.Time) string {
	label := t.Format("2006-01-02")
	line := "── " + label + " ──"
	return lipgloss.PlaceHorizontal(mv.width, lipgloss.Center, line)
}

// renderSelfLines renders an own message as a right-aligned primary bubble. The
// raw line is the plain text (for search); the styled line carries the bubble
// background + padding, padded on the left to hug the right edge of the pane.
func (mv *MessageView) renderSelfLines(message ChatMessage, wrapW int) (raw, styled []string) {
	c := message.content()
	innerW := wrapW - 2 // reserve the bubble's 1-cell side padding
	if innerW < 4 {
		innerW = 4
	}
	for _, l := range strings.Split(c, "\n") {
		// harness:ignore code-quality-r04: blank-line detection in rendering
		if strings.TrimSpace(l) == "" {
			raw = append(raw, "")
			styled = append(styled, rightAlign(selfBubbleStyle.Render(" "), wrapW))
			continue
		}
		for _, sub := range strings.Split(ansi.Hardwrap(l, innerW, false), "\n") {
			raw = append(raw, sub)
			bubble := selfBubbleStyle.Render(sub)
			styled = append(styled, rightAlign(bubble, wrapW))
		}
	}
	return raw, styled
}

// stableBar renders the per-sender left accent bar (coloured by hashing the
// sender name, matching the name colour).
func stableBar(name string) string {
	return stableNameStyle(name).Render("▎")
}

// rightAlign pads s on the left with spaces until it is width columns wide,
// hugging the right edge. Strings wider than width are returned unchanged.
func rightAlign(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

// relativeTime formats a message time compactly: "15:04" today, "昨天 15:04"
// ("yesterday 15:04") yesterday, "01-02 15:04" otherwise.
func relativeTime(t time.Time) string {
	now := time.Now()
	y, m, d := now.Date()
	ty, tm, td := t.Date()
	hhmm := t.Format("15:04")
	if y == ty && m == tm && d == td {
		return hhmm
	}
	yest := now.AddDate(0, 0, -1)
	yy, ym, yd := yest.Date()
	if ty == yy && tm == ym && td == yd {
		return "昨天 " + hhmm
	}
	return t.Format("01-02 15:04")
}

// renderMessageLines returns the raw (plain-text) and styled (ANSI) display
// lines for a single message's content, in lockstep. Text and Markdown messages
// are rendered and hard-wrapped as before; image messages render as a block of
// picture lines whose raw lines are "[图片]" ("[image]") placeholders so search and scroll
// math stay correct.
func (mv *MessageView) renderMessageLines(message ChatMessage, wrapW int) (raw, styled []string) {
	if message.ContentType == "image" && mv.imgs != nil {
		lines := mv.imgs.Render(message.ID, wrapW)
		if lines == nil {
			// Not loaded yet — surface the download state in the placeholder.
			switch mv.imgs.status(message.ID) {
			case "loading":
				return []string{"[图片]"}, []string{mutedStyle.Render("[⏳ 图片加载中…]")}
			case "failed":
				return []string{"[图片]"}, []string{errorStyle.Render("[✗ 图片加载失败]")}
			default:
				return []string{"[图片]"}, []string{mutedStyle.Render("[📷 图片]")}
			}
		}
		raw = make([]string, len(lines))
		styled = make([]string, len(lines))
		for i, l := range lines {
			raw[i] = "[图片]"
			styled[i] = l
		}
		return raw, styled
	}

	for _, l := range strings.Split(renderContent(message, wrapW), "\n") {
		if wrapW > 0 {
			l = ansi.Hardwrap(l, wrapW, false)
		}
		for _, sub := range strings.Split(l, "\n") {
			raw = append(raw, sub)
			styled = append(styled, sub)
		}
	}
	return raw, styled
}

// senderAtRow maps a content row (0-based from the first content line below the
// title+divider) to the sender name owning that row, or "" if none.
func (mv *MessageView) senderAtRow(contentRow int) string {
	idx := mv.vp.YOffset() + contentRow
	if idx >= 0 && idx < len(mv.lineOwners) {
		return mv.lineOwners[idx]
	}
	return ""
}

// linkAtRow maps a content row + display column to the URL under the cursor, or
// "" when the click is not over a link.
func (mv *MessageView) linkAtRow(contentRow, col int) string {
	idx := mv.vp.YOffset() + contentRow
	return mv.linkAtCol(idx, col)
}

// renderLines returns the raw (plain-text) display lines. Used by search
// matching and scroll calculations.
func (mv *MessageView) renderLines() []string {
	raw, _ := mv.composeLinesCached()
	return raw
}

// selectionText returns the plain-text content of the message-pane rows in
// [y1, y2] (0-based screen rows relative to the pane top: 0=title, 1=divider,
// 2+=content), joined by newlines. Rows outside the content are skipped. Used
// by mouse drag-selection copy so only the chat pane's text is captured.
func (mv *MessageView) selectionText(y1, y2 int) string {
	raw := mv.renderLines()
	if len(raw) == 0 {
		return ""
	}
	var sb strings.Builder
	for screenY := y1; screenY <= y2; screenY++ {
		contentRow := screenY - 2 // skip title + divider
		if contentRow < 0 {
			continue
		}
		lineIdx := mv.vp.YOffset() + contentRow
		if lineIdx < 0 || lineIdx >= len(raw) {
			continue
		}
		sb.WriteString(raw[lineIdx])
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// composeLinesCached returns the composed raw+styled lines, recomputing them
// only when the content, selection, size, or theme has changed since the last
// call. Callers that mutate the returned styled slice (search highlighting)
// must copy it first.
func (mv *MessageView) composeLinesCached() (raw, styled []string) {
	key := composeKey{
		version: mv.contentVersion,
		sel:     mv.selectedIdx,
		width:   mv.width,
		height:  mv.height,
		dark:    darkMode,
	}
	if key == mv.lastKey && mv.cachedStyled != nil {
		return mv.cachedRaw, mv.cachedStyled
	}
	raw, styled = mv.composeLines()
	mv.cachedRaw = raw
	mv.cachedStyled = styled
	mv.lastKey = key
	return raw, styled
}

// highlightMatches wraps case-insensitive occurrences of query in s with the
// search highlight style. The query is treated as a regular expression when it
// compiles, else as a literal substring. Operates on the raw (unstyled) portion
// to keep it simple; applied to already-styled strings it still finds plain-text
// matches.
func highlightMatches(s, query string) string {
	if query == "" {
		return s
	}
	if re, err := regexp.Compile("(?i)" + query); err == nil {
		return re.ReplaceAllStringFunc(s, func(m string) string {
			return searchHighlightStyle.Render(m)
		})
	}
	lowerS := strings.ToLower(s)
	lowerQ := strings.ToLower(query)
	var b strings.Builder
	for {
		i := strings.Index(lowerS, lowerQ)
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		b.WriteString(searchHighlightStyle.Render(s[i : i+len(query)]))
		s = s[i+len(query):]
		lowerS = lowerS[i+len(query):]
	}
	return b.String()
}

func (mv *MessageView) view() string {
	var sb strings.Builder

	// Header — highlight the title when this panel is focused. When the user has
	// scrolled up from the latest message, append a subtle marker so it's obvious
	// why new messages aren't auto-following.
	titleText := "# " + mv.convName
	if !mv.followBottom {
		if mv.newBelow > 0 {
			titleText += fmt.Sprintf("  ↓ %d new", mv.newBelow)
		} else {
			titleText += " ↑"
		}
	}
	var convTitle string
	if mv.focused {
		convTitle = focusedTitleStyle.Render(titleText)
	} else {
		convTitle = titleStyle.Render(titleText)
	}
	sb.WriteString(fmt.Sprintf("%-*s\n", mv.width, convTitle))
	sb.WriteString(gradientDivider(mv.width) + "\n")

	// Empty conversation: show a friendly placeholder instead of a blank pane so
	// a fresh chat doesn't read as "stuck loading".
	if len(mv.messages) == 0 {
		visible := mv.visibleLines()
		empty := mutedStyle.Render("还没有消息 — 在下方输入，开始对话吧")
		for i := 0; i < visible; i++ {
			sb.WriteString("\n")
		}
		sb.WriteString(lipgloss.PlaceHorizontal(mv.width, lipgloss.Center, empty) + "\n")
		return sb.String()
	}

	// Build raw + styled lines (parallel), then apply search highlight. The
	// styled slice is copied before highlighting so the compose cache is not
	// corrupted by the in-place mutation.
	_, styled := mv.composeLinesCached()
	if mv.searchQuery != "" {
		styled = append([]string(nil), styled...)
		for i := range styled {
			styled[i] = highlightMatches(styled[i], mv.searchQuery)
		}
	}

	// Apply the drag-selection highlight: the selected rows are re-rendered from
	// their raw text with a full-width background so the selection is visible
	// even though the styled lines may already carry their own ANSI styling.
	if mv.sel != nil {
		raw := mv.renderLines()
		lo, hi := mv.sel.sy-2, mv.sel.cy-2 // skip title + divider
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(styled) {
			hi = len(styled) - 1
		}
		if lo <= hi {
			styled = append([]string(nil), styled...)
			for i := lo; i <= hi && i < len(styled); i++ {
				if i < len(raw) {
					styled[i] = selectionStyle.Width(mv.width).Render(raw[i])
				}
			}
		}
	}

	// Feed the styled lines to the viewport. If the view should follow the newest
	// message, pin it to the bottom after the content is set (so maxYOffset is
	// computed against the fresh content).
	mv.vp.SetContentLines(styled)
	if mv.followBottom {
		mv.vp.GotoBottom()
	}

	sb.WriteString(mv.vp.View())
	return sb.String()
}
