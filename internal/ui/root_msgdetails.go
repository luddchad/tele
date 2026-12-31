package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

type msgDetailsLoadedMsg struct {
	ask     int
	chatID  int64
	msgID   int
	details domain.MessageDetails
	err     error
}

func (m RootModel) openMessageDetails(chatID int64, msgID int) (RootModel, tea.Cmd) {
	if chatID == 0 || msgID == 0 || m.owner == nil {
		return m, nil
	}
	m.contextMenu = nil
	m.chatMenu = nil
	m.msgDetails = components.NewMessageDetailsModal(chatID, msgID, m.width, m.height)
	m.msgDetailsAsk++
	ask, ctx, owner := m.msgDetailsAsk, m.ctx, m.owner
	return m, func() tea.Msg {
		d, err := owner.GetMessageDetails(ctx, chatID, msgID)
		return msgDetailsLoadedMsg{ask: ask, chatID: chatID, msgID: msgID, details: d, err: err}
	}
}

func (m RootModel) handleMessageDetailsLoaded(msg msgDetailsLoadedMsg) (RootModel, tea.Cmd) {
	if msg.ask != m.msgDetailsAsk || m.msgDetails == nil || m.msgDetails.ChatID() != msg.chatID || m.msgDetails.MsgID() != msg.msgID {
		return m, nil
	}
	if msg.err != nil {
		m.msgDetails = nil
		return m, func() tea.Msg { return errStatus("message details", msg.err) }
	}
	m.msgDetails.SetDetails(msg.details)
	return m, nil
}
