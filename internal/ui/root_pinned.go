package ui

import (
	tea "charm.land/bubbletea/v2"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/core"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

type pinnedLoadedMsg struct {
	seq     int
	history domain.HistoryKey
	msgs    []domain.Message
	err     error
}

func (m *RootModel) fetchPinnedCmd(h domain.HistoryKey) tea.Cmd {
	if m.owner == nil || h.ChatID == 0 {
		return nil
	}
	m.pinnedSeq++
	seq := m.pinnedSeq
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		msgs, err := owner.PinnedMessages(ctx, h)
		return pinnedLoadedMsg{seq: seq, history: h, msgs: msgs, err: err}
	}
}

func (m RootModel) handlePinnedLoaded(msg pinnedLoadedMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.pinnedSeq || msg.history != m.currentHistory() {
		return m, nil
	}
	if msg.err != nil {
		if m.log != nil {
			m.log.Warn("pinned messages failed", zap.Int64("chat_id", msg.history.ChatID), zap.Error(msg.err))
		}
		return m, nil
	}
	if m.chat != nil {
		m.chat.SetPinned(msg.msgs)
	}
	if m.pinnedPicker != nil {
		if len(msg.msgs) == 0 {
			m.pinnedPicker = nil
		} else {
			m.pinnedPicker.SetMessages(msg.msgs)
		}
	}
	return m, m.retransmitOnColsChange()
}

func (m RootModel) handlePinnedChanged(ev core.PinnedChanged) (RootModel, tea.Cmd) {
	if m.currentChatID == 0 || ev.ChatID != m.currentChatID {
		return m, nil
	}
	return m, m.fetchPinnedCmd(m.currentHistory())
}

func (m RootModel) jumpToPinnedMsg(msgID int) (RootModel, tea.Cmd) {
	if m.chat == nil || msgID == 0 {
		return m, nil
	}
	if m.chat.ScrollToMessage(msgID) {
		return m.highlightJump(msgID)
	}
	m.jumpToMessage(msgID)
	return m, nil
}

func (m RootModel) handleJumpPinned() (RootModel, tea.Cmd) {
	if m.chat == nil {
		return m, nil
	}
	msg, _, total, ok := m.chat.CurrentPinned()
	if !ok {
		m.statusBar.SetStatus("No pinned messages")
		return m, nil
	}
	if total > 1 && m.chat.SelectedMessageID() == msg.ID {
		m.chat.CyclePinned()
		msg, _, _, _ = m.chat.CurrentPinned()
	}
	return m.jumpToPinnedMsg(msg.ID)
}

func (m RootModel) handleShowPinned() (RootModel, tea.Cmd) {
	if m.chat == nil {
		return m, nil
	}
	msgs := m.chat.Pinned()
	if len(msgs) == 0 {
		m.statusBar.SetStatus("No pinned messages")
		return m, nil
	}
	m.pinnedPicker = components.NewPinnedPicker(msgs, m.width, m.height)
	return m, nil
}
