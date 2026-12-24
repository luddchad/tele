package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core"
	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
	"github.com/sorokin-vladimir/tele/internal/visiblechats"
)

func runPickerCmd(t *testing.T, m RootModel, cmd tea.Cmd) RootModel {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msg == nil {
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = runPickerCmd(t, m, c)
		}
		return m
	}
	next, nextCmd := m.Update(msg)
	rm := next.(RootModel)
	if _, ok := rm.owner.(*ownerStub); ok {
		rm = drainOwner(t, rm)
	}
	if nextCmd != nil {
		// Avoid recursing into infinite tick/animation loops; only follow our
		// domain/overlay messages.
		switch msg.(type) {
		case pickerChatsMsg, resolveOnlyChatsMsg, searchChatsMsg,
			screens.ApplyVisibleChatsMsg, screens.CloseChatPickerMsg,
			screens.OpenChatMsg, screens.TransitionToMainMsg, project.Delta:
			rm = runPickerCmd(t, rm, nextCmd)
		}
	}
	return rm
}

func drainOwner(t *testing.T, m RootModel) RootModel {
	t.Helper()
	o := m.owner.(*ownerStub)
	var cmds []tea.Cmd
	for len(o.queued) > 0 || len(o.incoming) > 0 || len(o.typing) > 0 {
		deltas, events, typing := o.queued, o.incoming, o.typing
		o.queued, o.incoming, o.typing = nil, nil, nil
		for _, d := range deltas {
			next, c := m.Update(d)
			m = next.(RootModel)
			if c != nil {
				cmds = append(cmds, c)
			}
		}
		for _, in := range events {
			next, c := m.Update(in)
			m = next.(RootModel)
			if c != nil {
				cmds = append(cmds, c)
			}
		}
		for _, tp := range typing {
			next, c := m.Update(tp)
			m = next.(RootModel)
			if c != nil {
				cmds = append(cmds, c)
			}
		}
	}
	for _, c := range cmds {
		m = runPickerCmd(t, m, c)
	}
	return m
}

func TestChatPicker_SingleSelectFiltersHidesFoldersAutoOpensAndPersists(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 2, Title: "Steffi", Username: "steffi_x", Peer: domain.Peer{ID: 2, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 3, Title: "Work Group", Peer: domain.Peer{ID: 3, Type: domain.PeerGroup}})
	st.SetFolderFilters([]domain.FolderFilter{{ID: 10, Title: "Work", Groups: true}})

	stateDir := t.TempDir()
	m := newRootInternal(st, 50).WithVisibleChats(stateDir, nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	require.True(t, m.hasVisibleFolders())
	assert.Equal(t, 3, m.chatList.Total())

	// Press 'F' to open picker.
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	require.True(t, m.ChatPickerOpen())
	m = runPickerCmd(t, m, cmd)
	require.Len(t, m.chatPicker.Results(), 3)

	// Type "steffi" and press Enter -> picks Steffi only, hides others & folders, auto-opens.
	for _, r := range "steffi" {
		next, _ = m.handleMainKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = next.(RootModel)
	}
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	assert.False(t, m.ChatPickerOpen())
	assert.Equal(t, []int64{2}, m.AllowedChats())
	assert.False(t, m.hasVisibleFolders())
	assert.Equal(t, 1, m.chatList.Total())
	assert.Equal(t, int64(2), m.chatList.Rows()[0].ID)
	assert.Equal(t, int64(2), m.CurrentChatID())

	saved, err := visiblechats.Load(stateDir)
	require.NoError(t, err)
	assert.Equal(t, []int64{2}, saved)

	view := m.View().Content
	assert.NotContains(t, view, "[0] Folders")
	assert.Contains(t, view, "[1] Chats (1)")
	assert.NotContains(t, view, "Work Group")

	// Hidden chat incoming message does NOT highlight or emit in-app toast.
	next, cmd = m.Update(core.Incoming{ChatID: 3})
	m = next.(RootModel)
	assert.Nil(t, cmd)
	assert.Equal(t, int64(0), m.chatList.HighlightedChatID())

	next, cmd = m.Update(core.Notification{ChatID: 3, Title: "Work Group", Body: "secret"})
	m = next.(RootModel)
	assert.Nil(t, cmd)
	assert.Empty(t, m.toasts.Zones())

	// Allowed chat incoming message DOES highlight and emit toast.
	next, cmd = m.Update(core.Incoming{ChatID: 2})
	m = next.(RootModel)
	assert.NotNil(t, cmd)
	assert.Equal(t, int64(2), m.chatList.HighlightedChatID())

	next, cmd = m.Update(core.Notification{ChatID: 2, Title: "Steffi", Body: "hi"})
	m = next.(RootModel)
	assert.NotNil(t, cmd)
	m.SettleToastsForTest()
	assert.NotEmpty(t, m.toasts.Zones())

	// Switch to chatlist and run quick search '/' while filtered -> only shows allowed chats.
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: '/', Text: "/"})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	require.True(t, m.SearchActive())
	require.Len(t, m.Search().Results(), 1)
	assert.Equal(t, int64(2), m.Search().Results()[0].ID)

	// Close search, open picker again, Ctrl+R resets to all chats & deletes file.
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	assert.Empty(t, m.AllowedChats())
	assert.True(t, m.hasVisibleFolders())
	assert.Equal(t, 3, m.chatList.Total())
	_, err = os.Stat(filepath.Join(stateDir, "visible_chats.json"))
	assert.True(t, os.IsNotExist(err))
}

func TestChatPicker_MultiSelectAndOnlyQueries(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 2, Title: "Steffi", Peer: domain.Peer{ID: 2, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 3, Title: "Work", Peer: domain.Peer{ID: 3, Type: domain.PeerGroup}})

	// Startup with --only resolves before subscribing to unfiltered chatlist.
	m := newRootInternal(st, 50).WithOnlyQueries([]string{"Steffi", "Alice"})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	assert.Equal(t, project.SubID(0), m.chatListSub, "must not subscribe to unfiltered chatlist before --only resolves")

	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	assert.ElementsMatch(t, []int64{1, 2}, m.AllowedChats())
	assert.Equal(t, 2, m.chatList.Total())
	assert.Equal(t, int64(0), m.CurrentChatID(), "should not auto-open when more than 1 chat allowed")
}

func TestChatPicker_MultiSelectViaTabClosesHiddenOpenChat(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 2, Title: "Steffi", Peer: domain.Peer{ID: 2, Type: domain.PeerUser}})
	st.SetChat(domain.Chat{ID: 3, Title: "Work", Peer: domain.Peer{ID: 3, Type: domain.PeerGroup}})

	m := newRootInternal(st, 50)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	// Open chat 1 first.
	next, cmd = m.Update(screens.OpenChatMsg{ChatID: 1, Title: "Alice"})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	require.Equal(t, int64(1), m.CurrentChatID())

	// Pick chats 2 and 3 via Tab + Enter regardless of memory-store map order.
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	results := m.chatPicker.Results()
	require.Len(t, results, 3)
	for i, r := range results {
		if r.ID == 2 || r.ID == 3 {
			next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
			m = next.(RootModel)
		}
		if i < len(results)-1 {
			next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyDown})
			m = next.(RootModel)
		}
	}
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	assert.ElementsMatch(t, []int64{2, 3}, m.AllowedChats())
	assert.Equal(t, int64(0), m.CurrentChatID(), "previously open hidden chat must be closed")
	assert.Equal(t, 2, m.chatList.Total())
}
