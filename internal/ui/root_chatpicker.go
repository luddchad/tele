package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/core"
	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
	"github.com/sorokin-vladimir/tele/internal/visiblechats"
)

type pickerChatsMsg struct {
	chats []project.ChatRow
	err   error
}

type resolveOnlyChatsMsg struct {
	chats []project.ChatRow
	err   error
}

func (m RootModel) ChatPickerOpen() bool { return m.chatPicker != nil }

func (m RootModel) AllowedChats() []int64 { return slices.Clone(m.allowedChats) }

// WithVisibleChats configures the persisted state directory and initial allowed
// chat IDs for this window.
func (m RootModel) WithVisibleChats(stateDir string, ids []int64) RootModel {
	m.visibleChatsStateDir = stateDir
	m.setAllowedChats(ids)
	return m
}

// WithOnlyQueries configures session-only --only queries to resolve before
// subscribing to the chat list, preventing unpicked chats from flashing.
func (m RootModel) WithOnlyQueries(queries []string) RootModel {
	m.pendingOnlyQueries = slices.Clone(queries)
	return m
}

// WithOpenPickerOnStart requests opening the chat picker immediately once the
// main screen starts.
func (m RootModel) WithOpenPickerOnStart(open bool) RootModel {
	m.openPickerOnStart = open
	return m
}

func (m *RootModel) setAllowedChats(ids []int64) {
	if len(ids) == 0 {
		m.allowedChats = nil
		m.allowedChatSet = nil
		return
	}
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		m.allowedChats = nil
		m.allowedChatSet = nil
		return
	}
	m.allowedChats = out
	m.allowedChatSet = seen
}

func (m RootModel) hasAllowedFilter() bool {
	return len(m.allowedChats) > 0 || len(m.pendingOnlyQueries) > 0
}

func (m RootModel) isChatAllowed(id int64) bool {
	if len(m.pendingOnlyQueries) > 0 {
		return false
	}
	if len(m.allowedChatSet) == 0 {
		return true
	}
	return m.allowedChatSet[id]
}

func (m RootModel) hasVisibleFolders() bool {
	return !m.hasAllowedFilter() && m.folderBar != nil && m.folderBar.HasFolders()
}

func (m RootModel) openChatPicker() (RootModel, tea.Cmd) {
	if m.owner == nil {
		return m, nil
	}
	m.chatPicker = screens.NewChatPickerModel(nil, m.allowedChats, m.width, m.height, m.keyMap)
	ctx, owner := m.ctx, m.owner
	return m, func() tea.Msg {
		chats, err := owner.Chats(ctx)
		return pickerChatsMsg{chats: chats, err: err}
	}
}

func (m RootModel) handlePickerChats(msg pickerChatsMsg) (RootModel, tea.Cmd) {
	if msg.err != nil {
		return m, func() tea.Msg { return errStatus("chats", msg.err) }
	}
	if m.chatPicker != nil {
		m.chatPicker.SetChats(msg.chats)
	}
	return m, nil
}

// isTelegramUsername reports whether s looks like a valid Telegram username
// (without the leading @): 5+ ASCII letters, digits, or underscores.
func isTelegramUsername(s string) bool {
	if len(s) < 5 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// handlePickerSearch runs a server-side search for the chat picker overlay.
// Unlike "/" quick search, it is intentionally NOT gated by hasAllowedFilter(),
// because picking new chats/bots is the whole point of the picker. When the
// query looks like an exact @username not already returned by contacts.search,
// it also tries ResolveChat so brand-new @BotFather bots are found immediately.
func (m RootModel) handlePickerSearch(req screens.PickerSearchRequest) (RootModel, tea.Cmd) {
	if m.owner == nil {
		return m, nil
	}
	ctx, owner := m.ctx, m.owner
	query, serial := req.Query, req.Serial
	const limit = 10
	return m, func() tea.Msg {
		chats, err := owner.SearchContacts(ctx, query, limit)
		uname := strings.TrimPrefix(strings.TrimSpace(query), "@")
		if isTelegramUsername(uname) {
			foundExact := false
			for _, c := range chats {
				if c.Username != "" && strings.EqualFold(c.Username, uname) {
					foundExact = true
					break
				}
			}
			if !foundExact {
				if resolved, rerr := owner.ResolveChat(ctx, core.ChatName{Username: uname}); rerr == nil && resolved.ID != 0 {
					chats = append([]project.ChatRow{resolved}, chats...)
					err = nil
				}
			}
		}
		return screens.PickerSearchResult{Query: query, Serial: serial, Chats: chats, Err: err}
	}
}

func (m RootModel) resolveOnlyChatsCmd() tea.Cmd {
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		chats, err := owner.Chats(ctx)
		return resolveOnlyChatsMsg{chats: chats, err: err}
	}
}

func (m RootModel) handleResolveOnlyChats(msg resolveOnlyChatsMsg) (RootModel, tea.Cmd) {
	if msg.err != nil {
		m.pendingOnlyQueries = nil
		m.subscribeChatList()
		return m, func() tea.Msg { return errStatus("chats", msg.err) }
	}
	ids := visiblechats.MatchQueries(msg.chats, m.pendingOnlyQueries)
	if len(ids) == 0 {
		m.pendingOnlyQueries = nil
		m.subscribeChatList()
		next, pcmd := m.openChatPicker()
		warnCmd := func() tea.Msg {
			return StatusErrMsg{
				Text: "No chats matched --only; pick which chats to show.",
				Sev:  components.SeverityWarning,
			}
		}
		return next, tea.Batch(pcmd, warnCmd)
	}
	return m.applyVisibleChats(ids, nil, false)
}

func (m RootModel) applyVisibleChats(ids []int64, rows []project.ChatRow, persist bool) (RootModel, tea.Cmd) {
	m.chatPicker = nil
	m.pendingOnlyQueries = nil
	m.setAllowedChats(ids)

	var cmds []tea.Cmd
	if persist && m.visibleChatsStateDir != "" {
		if err := visiblechats.Save(m.visibleChatsStateDir, m.allowedChats); err != nil {
			cmds = append(cmds, func() tea.Msg {
				return StatusErrMsg{
					Text: "Could not save visible chats: " + err.Error(),
					Sev:  components.SeverityWarning,
				}
			})
		}
	}

	if m.currentChatID != 0 && !m.isChatAllowed(m.currentChatID) {
		if flush := m.flushCurrentDraftCmd(); flush != nil {
			cmds = append(cmds, flush)
		}
		if m.focus == FocusChat && m.vimState.Mode == keys.ModeVisual {
			m.endVisual()
		}
		if m.focus == FocusChat && m.vimState.Mode == keys.ModeInsert {
			m.vimState.Mode = keys.ModeNormal
			m.statusBar.SetMode(keys.ModeNormal)
		}
		if inlineClear := m.closeInlinePopup(); inlineClear != nil {
			cmds = append(cmds, inlineClear)
		}
		m.stopGifAnim()
		clear(m.gifFrames)
		m.gifFramesOrder = nil
		m.requestKittyReset()
		m.chat.ClearPendingAction()
		m.chat.Close()
		m.chat.SetMessages(nil)
		m.chatMsgs = nil
		m.currentChatID, m.currentTopicID = 0, 0
		if m.owner != nil {
			m.owner.SetFocus(domain.HistoryKey{})
			if m.chatSub != 0 {
				m.owner.Unsubscribe(m.chatSub)
				m.chatSub = 0
			}
		}
		m.chatList.SetActiveByID(0)
		m = m.leaveForum()
		if m.focus == FocusChat {
			next, fcmd := m.focusPane(FocusChatList)
			m = next.(RootModel)
			if fcmd != nil {
				cmds = append(cmds, fcmd)
			}
		}
	}

	if m.focus == FocusFolders && !m.hasVisibleFolders() {
		next, fcmd := m.focusPane(FocusChatList)
		m = next.(RootModel)
		if fcmd != nil {
			cmds = append(cmds, fcmd)
		}
	}

	m.autoOpenSingleAllowed = len(m.allowedChats) == 1 && m.currentChatID != m.allowedChats[0]
	m.pendingAutoOpenRow = nil
	if m.autoOpenSingleAllowed {
		want := m.allowedChats[0]
		for i := range rows {
			if rows[i].ID == want {
				r := rows[i]
				m.pendingAutoOpenRow = &r
				break
			}
		}
	}
	m.chatList.SetCursor(0)

	if m.owner != nil {
		_, limit, _ := m.chatList.WindowRequest()
		if limit <= 0 {
			limit = 30
		}
		win := project.ChatListWindow{
			Folder:         m.activeFolder,
			Offset:         0,
			Limit:          limit,
			AllowedChatIDs: m.allowedChats,
		}
		if m.chatListSub != 0 {
			m.owner.MoveWindow(m.chatListSub, win)
		} else {
			m.chatListSub = m.owner.Subscribe(win)
		}
	}

	m.applyLayout()
	if rcmd := m.retransmitOnColsChange(); rcmd != nil {
		cmds = append(cmds, rcmd)
	}

	switch len(m.allowedChats) {
	case 0:
		m.statusBar.SetStatus("Showing all chats")
	case 1:
		m.statusBar.SetStatus("Showing 1 chat (others hidden)")
	default:
		m.statusBar.SetStatus(fmt.Sprintf("Showing %d chats (others hidden)", len(m.allowedChats)))
	}
	return m, tea.Batch(cmds...)
}
