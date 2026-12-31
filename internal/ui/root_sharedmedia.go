package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

const sharedMediaPageLimit = 30

type sharedMediaLoadedMsg struct {
	seq      int
	history  domain.HistoryKey
	filter   domain.MediaFilter
	offsetID int
	page     project.SharedMediaPage
	err      error
}

func (m RootModel) openSharedMedia(h domain.HistoryKey, title string) (RootModel, tea.Cmd) {
	if h.ChatID == 0 || m.owner == nil {
		return m, nil
	}
	m.contextMenu = nil
	m.chatMenu = nil
	if title == "" && m.chat != nil && h == m.currentHistory() {
		title = m.chat.Title()
	}
	m.sharedMedia = components.NewSharedMediaModal(h, title, m.width, m.height)
	m.sharedMediaSeq++
	return m, m.fetchSharedMediaCmd(m.sharedMediaSeq, h, domain.MediaFilterPhotos, 0)
}

func (m RootModel) fetchSharedMediaCmd(seq int, h domain.HistoryKey, filter domain.MediaFilter, offsetID int) tea.Cmd {
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		page, err := owner.SharedMedia(ctx, h, filter, offsetID, sharedMediaPageLimit)
		return sharedMediaLoadedMsg{
			seq:      seq,
			history:  h,
			filter:   filter,
			offsetID: offsetID,
			page:     page,
			err:      err,
		}
	}
}

func (m RootModel) handleSharedMediaLoaded(msg sharedMediaLoadedMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.sharedMediaSeq || m.sharedMedia == nil || m.sharedMedia.History() != msg.history {
		return m, nil
	}
	if msg.err != nil {
		text, _, ok := errText("shared media", msg.err)
		if !ok {
			text = msg.err.Error()
		}
		m.sharedMedia.SetPage(msg.filter, msg.offsetID, nil, 0, text)
		return m, nil
	}
	m.sharedMedia.SetPage(msg.filter, msg.offsetID, msg.page.Messages, msg.page.NextOffsetID, "")
	return m, nil
}
