package ui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

type pinnedOwnerStub struct {
	Owner
	msgs  []domain.Message
	calls []domain.HistoryKey
}

func (o *pinnedOwnerStub) PinnedMessages(_ context.Context, h domain.HistoryKey) ([]domain.Message, error) {
	o.calls = append(o.calls, h)
	return o.msgs, nil
}

func TestChatPinnedBar_RendersAndAdjustsHeight(t *testing.T) {
	m := screens.NewChatModel(80, 24)
	m.SetHeader(screens.ChatHeader{ChatID: 1, Title: "Club", IsGroup: true})
	baseH := m.MessageListHeight()
	assert.Zero(t, m.PinnedHeight())

	m.SetPinned([]domain.Message{
		{ID: 10, ChatID: 1, SenderName: "Alice", Text: "Read the rules\nplease"},
		{ID: 5, ChatID: 1, SenderName: "Bob", Media: &domain.MediaRef{Kind: domain.MediaPhoto}},
	})
	assert.Equal(t, 2, m.PinnedHeight())
	assert.Equal(t, baseH-2, m.MessageListHeight())

	view := m.View()
	assert.Contains(t, view, "Pinned 1/2")
	assert.Contains(t, view, "Alice")
	assert.Contains(t, view, "Read the rules please")

	m.CyclePinned()
	view2 := m.View()
	assert.Contains(t, view2, "Pinned 2/2")
	assert.Contains(t, view2, "[photo]")
}

func TestRootPinned_JumpCyclePickerAndLiveRefresh(t *testing.T) {
	m := NewRootModel(false)
	m.width, m.height = 100, 30
	m.screen = ScreenMain
	m.focus = FocusChat
	m.currentChatID = 1
	owner := &pinnedOwnerStub{
		msgs: []domain.Message{
			{ID: 2, ChatID: 1, SenderName: "Alice", Text: "First pin", Date: time.Now()},
			{ID: 1, ChatID: 1, SenderName: "Bob", Text: "Second pin", Date: time.Now()},
		},
	}
	m.owner = owner
	m.chat.SetHeader(screens.ChatHeader{ChatID: 1, Title: "Club", IsGroup: true})
	// Default bindings use conflict-free b / B in ContextChat.
	km := keys.DefaultKeyMap()
	assert.Equal(t, keys.ActionJumpPinned, km.Resolve(keys.ContextChat, "b"))
	assert.Equal(t, keys.ActionShowPinned, km.Resolve(keys.ContextChat, "B"))

	// SetPinned preserves bottom anchoring when already at the latest message.
	m.chat.SetMessages([]domain.Message{
		{ID: 1, ChatID: 1, SenderName: "Bob", Text: "Second pin", Date: time.Now()},
		{ID: 2, ChatID: 1, SenderName: "Alice", Text: "First pin", Date: time.Now()},
		{ID: 3, ChatID: 1, SenderName: "Carol", Text: "Latest", Date: time.Now()},
	})
	require.True(t, m.chat.AtBottom())
	m.chat.SetPinned(owner.msgs)
	assert.True(t, m.chat.AtBottom(), "SetPinned must keep newest message anchored at bottom")

	// First 'b' jumps to pin #1 (ID 2) and keeps the bar showing 1/2.
	next, _ := m.handleMainKey(tea.KeyPressMsg{Code: 'b', Text: "b"})
	m = next.(RootModel)
	cur, idx, total, ok := m.chat.CurrentPinned()
	require.True(t, ok)
	assert.Equal(t, 2, total)
	assert.Equal(t, 0, idx)
	assert.Equal(t, 2, cur.ID)
	assert.Equal(t, 2, m.chat.SelectedMessageID())

	// Second 'b' while already on pin #1 advances to pin #2 (ID 1) and jumps to it.
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: 'b', Text: "b"})
	m = next.(RootModel)
	cur, idx, _, ok = m.chat.CurrentPinned()
	require.True(t, ok)
	assert.Equal(t, 1, idx)
	assert.Equal(t, 1, cur.ID)
	assert.Equal(t, 1, m.chat.SelectedMessageID())

	// 'B' opens picker; moving down and pressing Enter jumps and syncs bar to index 1.
	m.chat.SetPinnedIndex(0)
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: 'B', Text: "B"})
	m = next.(RootModel)
	require.NotNil(t, m.pinnedPicker)
	assert.Contains(t, m.View().Content, "Pinned messages (2)")
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m = next.(RootModel)
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	assert.Nil(t, m.pinnedPicker)
	cur, idx, _, ok = m.chat.CurrentPinned()
	require.True(t, ok)
	assert.Equal(t, 1, idx)
	assert.Equal(t, 1, cur.ID)
	assert.Equal(t, 1, m.chat.SelectedMessageID())

	// PinnedChanged for the active chat fetches updated pinned list.
	m, cmd := m.handlePinnedChanged(core.PinnedChanged{ChatID: 1})
	require.NotNil(t, cmd)
	loaded := cmd()
	m, _ = m.handlePinnedLoaded(loaded.(pinnedLoadedMsg))
	assert.Equal(t, []domain.HistoryKey{{ChatID: 1}}, owner.calls)

	// PinnedChanged for another chat is ignored.
	_, cmdOther := m.handlePinnedChanged(core.PinnedChanged{ChatID: 999})
	assert.Nil(t, cmdOther)

	// Picker can close on Esc.
	m.pinnedPicker = components.NewPinnedPicker(owner.msgs, 100, 30)
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, next.(RootModel).pinnedPicker)
}
