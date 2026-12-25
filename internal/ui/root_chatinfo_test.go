package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func TestChatInfo_RenderAndActions(t *testing.T) {
	info := domain.ChatInfo{
		ChatID:       100,
		Title:        "Go Devs",
		Username:     "godevs",
		PeerType:     domain.PeerSuperGroup,
		Description:  "A friendly group about Go.",
		MembersCount: 42,
		OnlineCount:  7,
		InviteLink:   "https://t.me/+go",
		Members: []domain.ChatMember{
			{DisplayName: "Alice", Username: "alice"},
			{DisplayName: "Bob"},
		},
	}
	ci := components.NewChatInfo(info, true, 80, 24)
	ci.SetInfo(info)
	view := ci.View()
	assert.Contains(t, view, "Go Devs")
	assert.Contains(t, view, "Supergroup")
	assert.Contains(t, view, "@godevs")
	assert.Contains(t, view, "42 members")
	assert.Contains(t, view, "7 online")
	assert.Contains(t, view, "A friendly group about Go.")
	assert.Contains(t, view, "Alice (@alice)")

	ci, res := ci.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	assert.True(t, res.Open)
	assert.True(t, res.Mute)
	assert.True(t, res.Muted)

	ci, res = ci.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	assert.True(t, res.Open)
	assert.Equal(t, "@godevs", res.CopyText)

	_, res = ci.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	assert.False(t, res.Open)
	assert.True(t, res.OpenChat)
}

func TestRoot_OpenChatInfoAndLoad(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 77, Title: "Core Team", Peer: domain.Peer{ID: 77, Type: domain.PeerGroup}})
	o := newOwnerStub(st)
	o.chatInfos = map[int64]domain.ChatInfo{
		77: {ChatID: 77, Title: "Core Team", PeerType: domain.PeerGroup, Description: "Internal", MembersCount: 5},
	}
	m := newRootInternal(st, 50).WithOwner(o).WithScreen(ScreenMain)
	m.width, m.height = 100, 30

	m, cmd := m.openChatInfo(77, "Core Team", true)
	require.NotNil(t, m.chatInfo)
	require.NotNil(t, cmd)
	msg := cmd()
	loaded, ok := msg.(chatInfoLoadedMsg)
	require.True(t, ok)

	m, _ = m.handleChatInfoLoaded(loaded)
	assert.Contains(t, m.chatInfo.View(), "Internal")
	assert.Contains(t, m.chatInfo.View(), "5 members")
}
