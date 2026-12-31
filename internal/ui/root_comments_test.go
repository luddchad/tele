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

func TestCommentsModal_RenderComposeAndReply(t *testing.T) {
	cm := components.NewCommentsModal(100, 5, 90, 26)
	cm.SetThread(domain.DiscussionThread{
		DiscussionChatID: 200,
		DiscussionTitle:  "News Chat",
		RootMsgID:        50,
		RootPost:         domain.Message{ID: 50, Text: "Big announcement"},
		Comments: []domain.Message{
			{ID: 51, SenderName: "Alice", Text: "Awesome!", Date: time.Unix(1700000000, 0)},
		},
	})
	view := cm.View()
	assert.Contains(t, view, "Big announcement")
	assert.Contains(t, view, "Alice: Awesome!")

	cm, _ = cm.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.True(t, cm.Composing())
	for _, ch := range "hello" {
		cm, _ = cm.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}
	cm, res := cm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.True(t, res.Send)
	assert.Equal(t, int64(200), res.DiscussionChatID)
	assert.Equal(t, 50, res.RootMsgID)
	assert.Equal(t, 51, res.ReplyToMsgID)
	assert.Equal(t, "hello", res.Text)
}

func TestRoot_OpenComments(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 77, Title: "Tech News", Peer: domain.Peer{ID: 77, Type: domain.PeerChannel}})
	o := newOwnerStub(st)
	m := newRootInternal(st, 50).WithOwner(o).WithScreen(ScreenMain)
	m.width, m.height = 100, 30

	m, cmd := m.openComments(77, 10)
	require.NotNil(t, m.comments)
	require.NotNil(t, cmd)
	loaded, ok := cmd().(discussionLoadedMsg)
	require.True(t, ok)

	m, _ = m.handleDiscussionLoaded(loaded)
	assert.True(t, m.comments.Loaded())
	assert.Contains(t, m.comments.View(), "No comments yet")
}
