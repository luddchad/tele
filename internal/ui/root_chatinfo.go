package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

type chatInfoLoadedMsg struct {
	ask    int
	chatID int64
	info   domain.ChatInfo
	err    error
}

func (m RootModel) openChatInfo(chatID int64, title string, canOpen bool) (RootModel, tea.Cmd) {
	if chatID == 0 || m.owner == nil {
		return m, nil
	}
	m.contextMenu = nil
	m.chatMenu = nil
	var profileCmd tea.Cmd
	m, profileCmd = m.closeProfile()

	seed := domain.ChatInfo{ChatID: chatID, Title: title}
	if row, ok := m.chatList.CursorChat(); ok && row.ID == chatID {
		seed.Title = row.Title
		seed.IsMuted = row.Muted
		seed.IsForum = row.IsForum
	}
	m.chatInfo = components.NewChatInfo(seed, canOpen, m.width, m.height)
	m.chatInfoAsk++
	ask, ctx, owner := m.chatInfoAsk, m.ctx, m.owner
	loadCmd := func() tea.Msg {
		info, err := owner.GetChatInfo(ctx, chatID)
		return chatInfoLoadedMsg{ask: ask, chatID: chatID, info: info, err: err}
	}
	return m, tea.Batch(profileCmd, loadCmd)
}

func (m RootModel) handleChatInfoLoaded(msg chatInfoLoadedMsg) (RootModel, tea.Cmd) {
	if msg.ask != m.chatInfoAsk || m.chatInfo == nil || m.chatInfo.ChatID() != msg.chatID {
		return m, nil
	}
	if msg.err != nil {
		return m, func() tea.Msg { return errStatus("chat info", msg.err) }
	}
	m.chatInfo.SetInfo(msg.info)
	return m, nil
}

func (m RootModel) handleChatInfoResult(res components.ChatInfoResult, chatID int64, title string) (RootModel, tea.Cmd) {
	if !res.Open {
		m.chatInfo = nil
		if res.OpenChat && chatID != 0 {
			return m, func() tea.Msg { return screens.OpenChatMsg{ChatID: chatID, Title: title} }
		}
		return m, nil
	}
	if res.Mute && m.owner != nil {
		if m.chatInfo != nil {
			m.chatInfo.SetMuted(res.Muted)
		}
		ctx, owner, muted := m.ctx, m.owner, res.Muted
		return m, func() tea.Msg {
			if err := owner.SetMuted(ctx, domain.HistoryKey{ChatID: chatID}, muted); err != nil {
				return errStatus("mute", err)
			}
			return nil
		}
	}
	if res.CopyText != "" {
		return m, copyUsernameCmd(res.CopyText)
	}
	return m, nil
}
