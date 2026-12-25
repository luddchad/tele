package ui

import (
	tea "charm.land/bubbletea/v2"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

type unreadMentionsLoadedMsg struct {
	seq     int
	history domain.HistoryKey
	ids     []int
	err     error
}

// fetchThenReadMentionsCmd captures unread mention IDs before clearing them on
// Telegram so the user can jump through them with n after opening the chat.
func (m *RootModel) fetchThenReadMentionsCmd(h domain.HistoryKey) tea.Cmd {
	if m.owner == nil || h.ChatID == 0 {
		return nil
	}
	m.unreadMentionSeq++
	seq := m.unreadMentionSeq
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		ids, fetchErr := owner.UnreadMentions(ctx, h)
		readErr := owner.ReadMentions(ctx, h)
		if fetchErr != nil && readErr == nil {
			return unreadMentionsLoadedMsg{seq: seq, history: h, err: fetchErr}
		}
		if readErr != nil {
			return errStatusBackground("read mentions", readErr)
		}
		if len(ids) == 0 {
			return nil
		}
		return unreadMentionsLoadedMsg{seq: seq, history: h, ids: ids}
	}
}

func (m RootModel) handleUnreadMentionsLoaded(msg unreadMentionsLoadedMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.unreadMentionSeq || msg.history != m.currentHistory() {
		return m, nil
	}
	if msg.err != nil {
		if m.log != nil {
			m.log.Warn("unread mentions fetch failed", zap.Int64("chat_id", msg.history.ChatID), zap.Error(msg.err))
		}
		return m, nil
	}
	m.unreadMentionIDs = msg.ids
	m.unreadMentionIdx = 0
	return m, nil
}

func (m *RootModel) resetUnreadMentions() {
	m.unreadMentionIDs = nil
	m.unreadMentionIdx = 0
	m.unreadMentionSeq++
}

func (m RootModel) handleJumpUnread() (RootModel, tea.Cmd) {
	if m.chat == nil {
		return m, nil
	}
	if len(m.unreadMentionIDs) > 0 {
		if m.unreadMentionIdx >= len(m.unreadMentionIDs) {
			m.unreadMentionIdx = 0
		}
		id := m.unreadMentionIDs[m.unreadMentionIdx]
		m.unreadMentionIdx++
		if m.unreadMentionIdx >= len(m.unreadMentionIDs) {
			m.unreadMentionIdx = 0
		}
		if m.chat.ScrollToMessage(id) {
			return m.highlightJump(id)
		}
		m.jumpToMessage(id)
		return m, nil
	}
	readMax := m.chat.InboxReadMaxID()
	for _, msg := range m.chatMsgs {
		if msg.Mentioned && msg.ID > readMax {
			if m.chat.ScrollToMessage(msg.ID) {
				return m.highlightJump(msg.ID)
			}
			m.jumpToMessage(msg.ID)
			return m, nil
		}
	}
	if m.chat.ScrollToFirstUnread(readMax) {
		return m, nil
	}
	m.statusBar.SetStatus("No unread messages")
	return m, nil
}
