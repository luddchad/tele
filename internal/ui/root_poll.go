package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func (m RootModel) openPollModal() (RootModel, tea.Cmd) {
	if m.chat == nil {
		return m, nil
	}
	msgID, poll, ok := m.chat.SelectedMessagePoll()
	if !ok || poll == nil {
		return m, nil
	}
	m.pollModal = components.NewPollModal(m.currentChatID, msgID, poll, m.width, m.height)
	return m, nil
}

func (m RootModel) votePollCmd(chatID int64, msgID int, options [][]byte) tea.Cmd {
	if m.owner == nil || chatID == 0 || msgID == 0 {
		return nil
	}
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		if err := owner.VotePoll(ctx, chatID, msgID, options); err != nil {
			return errStatus("vote", err)
		}
		return nil
	}
}
