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

func TestMessageDetailsModal_TabsAndProfile(t *testing.T) {
	d := domain.MessageDetails{
		ChatID:      10,
		MsgID:       42,
		TotalReacts: 2,
		Reactions: []domain.MessageReactionEntry{
			{UserID: 1, Name: "Alice", Username: "alice", Emoji: "❤️", Date: time.Unix(1700000000, 0)},
			{UserID: 2, Name: "Bob", Emoji: "👍", Date: time.Unix(1700000060, 0)},
		},
		ReadBy: []domain.ReadReceipt{
			{UserID: 3, Name: "Charlie", Username: "charlie", Date: time.Unix(1700000120, 0)},
		},
	}
	md := components.NewMessageDetailsModal(10, 42, 80, 24)
	md.SetDetails(d)
	view := md.View()
	assert.Contains(t, view, "Reactions (2)")
	assert.Contains(t, view, "Seen by (1)")
	assert.Contains(t, view, "Alice (@alice)")

	md, res := md.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	assert.True(t, res.Open)
	assert.Equal(t, 1, md.Cursor())

	md, res = md.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.True(t, res.Open)
	assert.Equal(t, components.TabReadBy, md.Tab())
	assert.Contains(t, md.View(), "Charlie (@charlie)")

	_, res = md.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, res.Open)
	assert.Equal(t, int64(3), res.UserID)
}

func TestRoot_OpenMessageDetails(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 77, Title: "Core Team", Peer: domain.Peer{ID: 77, Type: domain.PeerGroup}})
	o := newOwnerStub(st)
	m := newRootInternal(st, 50).WithOwner(o).WithScreen(ScreenMain)
	m.width, m.height = 100, 30

	m, cmd := m.openMessageDetails(77, 12)
	require.NotNil(t, m.msgDetails)
	require.NotNil(t, cmd)
	loaded, ok := cmd().(msgDetailsLoadedMsg)
	require.True(t, ok)

	m, _ = m.handleMessageDetailsLoaded(loaded)
	assert.True(t, m.msgDetails.Loaded())
	assert.Contains(t, m.msgDetails.View(), "No reactions yet")
}
