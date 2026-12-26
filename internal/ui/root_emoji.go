package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

const defaultEmojiLang = "en"

type emojiKeywordsLoadedMsg struct {
	keywords []domain.EmojiKeyword
	err      error
}

// syncEmojiPopup opens, refreshes, closes, or auto-replaces the composer's
// :shortcode: emoji autocomplete based on the text before the cursor.
func (m *RootModel) syncEmojiPopup() tea.Cmd {
	if m.mentionPopup != nil || m.inlinePopup != nil {
		m.emojiPopup = nil
		return nil
	}

	if kw, closed := m.chat.ComposerClosedEmojiShortcode(); closed {
		if m.emojiLoaded {
			if emoji, ok := components.MatchExactEmoji(m.emojiKeywords, kw); ok {
				m.chat.ApplyComposerEmoji(emoji)
			}
			m.emojiPopup = nil
			m.emojiDismissed = ""
			return nil
		}
		if !m.emojiLoading {
			m.emojiLoading = true
			return m.fetchEmojiKeywordsCmd()
		}
		return nil
	}

	q, active := m.chat.ComposerEmojiQuery()
	if !active {
		m.emojiPopup = nil
		m.emojiDismissed = ""
		return nil
	}
	if q == m.emojiDismissed {
		m.emojiPopup = nil
		return nil
	}
	m.emojiDismissed = ""

	if m.emojiPopup == nil {
		m.emojiPopup = components.NewEmojiPopup()
	}
	if m.emojiLoaded {
		m.emojiPopup.SetLoading(false)
		m.emojiPopup.SetKeywords(m.emojiKeywords)
		m.emojiPopup.Filter(q)
		if m.emojiPopup.Empty() {
			m.emojiPopup = nil
		}
		return nil
	}
	m.emojiPopup.SetLoading(true)
	if !m.emojiLoading {
		m.emojiLoading = true
		return m.fetchEmojiKeywordsCmd()
	}
	return nil
}

func (m RootModel) fetchEmojiKeywordsCmd() tea.Cmd {
	if m.owner == nil {
		return nil
	}
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		kws, err := owner.GetEmojiKeywords(ctx, defaultEmojiLang)
		return emojiKeywordsLoadedMsg{keywords: kws, err: err}
	}
}

func (m RootModel) handleEmojiKeywordsLoaded(msg emojiKeywordsLoadedMsg) (RootModel, tea.Cmd) {
	m.emojiLoading = false
	if msg.err != nil || len(msg.keywords) == 0 {
		m.emojiPopup = nil
		return m, nil
	}
	m.emojiLoaded = true
	m.emojiKeywords = msg.keywords
	return m, m.syncEmojiPopup()
}

func (m RootModel) handleEmojiSelected(msg components.EmojiSelectedMsg) (RootModel, tea.Cmd) {
	m.chat.ApplyComposerEmoji(msg.Emoji)
	m.emojiPopup = nil
	m.emojiDismissed = ""
	return m, nil
}

func (m RootModel) handleCloseEmojiPopup() (RootModel, tea.Cmd) {
	if q, active := m.chat.ComposerEmojiQuery(); active {
		m.emojiDismissed = q
	}
	m.emojiPopup = nil
	return m, nil
}
