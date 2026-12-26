package ui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui"
)

func seedEmojiKeywords(t *testing.T, m ui.RootModel) *testOwner {
	t.Helper()
	owner := m.Owner().(*testOwner)
	owner.emojiKeywords = []domain.EmojiKeyword{
		{Keyword: "laugh", Emoticons: []string{"😂", "🤣"}},
		{Keyword: "laughing", Emoticons: []string{"😆"}},
		{Keyword: "thumbs up", Emoticons: []string{"👍"}},
	}
	return owner
}

func TestEmojiPopupOpensInsertsAndCaches(t *testing.T) {
	m, _ := newRootOnChat(t)
	owner := seedEmojiKeywords(t, m)

	m = typeKey(t, m, 'i')
	for _, r := range ":la" {
		m = typeKey(t, m, r)
	}
	require.True(t, m.EmojiPopupOpen(), "emoji popup should open for :la")
	assert.Equal(t, 1, owner.emojiKeywordCalls)

	nm, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = deliver(t, nm.(ui.RootModel), cmd)

	assert.False(t, m.EmojiPopupOpen())
	assert.Equal(t, "😂", m.Chat().ComposerValue())

	// Second shortcode must reuse cached keywords in RootModel without refetching.
	m = typeKey(t, m, ' ')
	for _, r := range ":laugh:" {
		m = typeKey(t, m, r)
	}
	assert.False(t, m.EmojiPopupOpen())
	assert.Equal(t, "😂 😂", m.Chat().ComposerValue())
	assert.Equal(t, 1, owner.emojiKeywordCalls)
}

func TestEmojiPopupTimeAndEscDismiss(t *testing.T) {
	m, _ := newRootOnChat(t)
	seedEmojiKeywords(t, m)

	m = typeKey(t, m, 'i')
	for _, r := range "10:30 " {
		m = typeKey(t, m, r)
	}
	assert.False(t, m.EmojiPopupOpen(), "timestamps must not trigger emoji popup")

	for _, r := range ":la" {
		m = typeKey(t, m, r)
	}
	require.True(t, m.EmojiPopupOpen())

	// Esc dismisses popup while staying in insert mode.
	nm, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = deliver(t, nm.(ui.RootModel), cmd)
	assert.False(t, m.EmojiPopupOpen())

	// Typing more in the same dismissed query resumes matching once query changes.
	m = typeKey(t, m, 'u')
	assert.True(t, m.EmojiPopupOpen())
}
