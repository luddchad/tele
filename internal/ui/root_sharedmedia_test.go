package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func TestSharedMediaModal_TabsPaginationAndJump(t *testing.T) {
	h := domain.HistoryKey{ChatID: 10}
	sm := components.NewSharedMediaModal(h, "Friends", 90, 26)
	sm.SetPage(domain.MediaFilterPhotos, 0, []domain.Message{
		{ID: 101, Text: "sunset", SenderName: "Alice", Date: time.Unix(1700000000, 0)},
		{ID: 100, Text: "beach", SenderName: "Bob", Date: time.Unix(1699999900, 0)},
	}, 100, "")
	assert.Contains(t, sm.View(), "sunset")

	// Switching to Links tab triggers lazy load.
	sm, res := sm.Update(tea.KeyPressMsg{Code: '4', Text: "4"})
	assert.True(t, res.Open)
	assert.True(t, res.NeedLoad)
	assert.Equal(t, domain.MediaFilterLinks, res.Filter)

	sm.SetPage(domain.MediaFilterLinks, 0, []domain.Message{
		{ID: 55, Text: "check https://example.com", Entities: []domain.MessageEntity{{Type: "url", Offset: 6, Length: 19}}},
	}, 0, "")
	assert.Contains(t, sm.View(), "https://example.com")

	sm, res = sm.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	assert.Equal(t, "https://example.com", res.OpenURL)

	_, res = sm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, res.Open)
	assert.Equal(t, 55, res.JumpMsgID)
}

func TestRoot_OpenSharedMedia(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 77, Title: "Core Team", Peer: domain.Peer{ID: 77, Type: domain.PeerGroup}})
	o := newOwnerStub(st)
	m := newRootInternal(st, 50).WithOwner(o).WithScreen(ScreenMain)
	m.width, m.height = 100, 30

	m, cmd := m.openSharedMedia(domain.HistoryKey{ChatID: 77}, "Core Team")
	require.NotNil(t, m.sharedMedia)
	require.NotNil(t, cmd)
	loaded, ok := cmd().(sharedMediaLoadedMsg)
	require.True(t, ok)

	m, _ = m.handleSharedMediaLoaded(loaded)
	assert.Contains(t, m.sharedMedia.View(), "No photos shared")
}
