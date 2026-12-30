package ui

import (
	"context"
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
			screens.PickerSearchRequest, screens.PickerSearchResult,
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

func TestChatPicker_GlobalBotSearchEvenWhenFilteredAndAutoOpens(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})

	stateDir := t.TempDir()
	// Start with an active visibility filter so we verify picker global search
	// is NOT suppressed by hasAllowedFilter().
	m := newRootInternal(st, 50).WithVisibleChats(stateDir, []int64{1})
	stub := m.owner.(*ownerStub)
	botRow := project.ChatRow{ID: 9001, Title: "My Brand New Bot", Username: "my_new_bot", Kind: project.ChatKindBot, IsUser: true}
	var searchCalls int
	stub.searchContactsFn = func(_ context.Context, q string, _ int) ([]project.ChatRow, error) {
		searchCalls++
		if q == "@my_new_bot" {
			return []project.ChatRow{botRow}, nil
		}
		return nil, nil
	}

	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	// Open picker and type "@my_new_bot".
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	var lastCmd tea.Cmd
	for _, r := range "@my_new_bot" {
		next, lastCmd = m.handleMainKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = next.(RootModel)
	}
	require.NotNil(t, lastCmd, "typing handle should schedule picker search debounce")
	// Fire debounce -> PickerSearchRequest -> handlePickerSearch -> PickerSearchResult.
	debounceMsg := lastCmd()
	next, cmd = m.Update(debounceMsg)
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	assert.Equal(t, 1, searchCalls, "picker must run global search even when allowed filter is active")
	require.Len(t, m.chatPicker.GlobalResults(), 1)
	assert.Equal(t, int64(9001), m.chatPicker.GlobalResults()[0].ID)
	assert.Contains(t, m.chatPicker.View(), "New contacts")
	assert.Contains(t, m.chatPicker.View(), "My Brand New Bot")

	// Space toggles the newly found bot on alongside the existing allowed chat.
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = next.(RootModel)
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	assert.False(t, m.ChatPickerOpen())
	assert.ElementsMatch(t, []int64{1, 9001}, m.AllowedChats())

	// With no prior selection, Enter on a global bot hit selects it, persists
	// it, and auto-opens it even though it is not yet in Store().Chats().
	m2 := newRootInternal(st, 50).WithVisibleChats(stateDir, nil)
	stub2 := m2.owner.(*ownerStub)
	stub2.searchContactsFn = func(_ context.Context, q string, _ int) ([]project.ChatRow, error) {
		if q == "@my_new_bot" {
			return []project.ChatRow{botRow}, nil
		}
		return nil, nil
	}
	next, _ = m2.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m2 = next.(RootModel)
	next, cmd = m2.Update(screens.TransitionToMainMsg{})
	m2 = next.(RootModel)
	m2 = runPickerCmd(t, m2, cmd)
	m2 = drainOwner(t, m2)
	next, cmd = m2.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m2 = next.(RootModel)
	m2 = runPickerCmd(t, m2, cmd)
	lastCmd = nil
	for _, r := range "@my_new_bot" {
		next, lastCmd = m2.handleMainKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m2 = next.(RootModel)
	}
	require.NotNil(t, lastCmd)
	next, cmd = m2.Update(lastCmd())
	m2 = next.(RootModel)
	m2 = runPickerCmd(t, m2, cmd)
	next, cmd = m2.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m2 = next.(RootModel)
	m2 = runPickerCmd(t, m2, cmd)
	m2 = drainOwner(t, m2)

	assert.False(t, m2.ChatPickerOpen())
	assert.Equal(t, []int64{9001}, m2.AllowedChats())
	assert.Equal(t, int64(9001), m2.CurrentChatID(), "newly discovered bot should auto-open")

	saved, err := visiblechats.Load(stateDir)
	require.NoError(t, err)
	assert.Equal(t, []int64{9001}, saved)
}

func TestChatPicker_ExactUsernameFallbackViaResolveChat(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})

	m := newRootInternal(st, 50)
	stub := m.owner.(*ownerStub)
	stub.searchContactsFn = func(_ context.Context, _ string, _ int) ([]project.ChatRow, error) {
		return nil, nil
	}
	var resolvedUsernames []string
	stub.resolveChatFn = func(_ context.Context, name core.ChatName) (project.ChatRow, error) {
		resolvedUsernames = append(resolvedUsernames, name.Username)
		return project.ChatRow{ID: 9009, Title: "Fresh Bot", Username: "fresh_bot", Kind: project.ChatKindBot, IsUser: true}, nil
	}

	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	var lastCmd tea.Cmd
	for _, r := range "@fresh_bot" {
		next, lastCmd = m.handleMainKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = next.(RootModel)
	}
	require.NotNil(t, lastCmd)
	debounceMsg := lastCmd()
	next, cmd = m.Update(debounceMsg)
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	assert.Equal(t, []string{"fresh_bot"}, resolvedUsernames)
	require.Len(t, m.chatPicker.GlobalResults(), 1)
	assert.Equal(t, int64(9009), m.chatPicker.GlobalResults()[0].ID)
}

func TestChatPicker_LiveRefreshOnChatListReset(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Alice", Peer: domain.Peer{ID: 1, Type: domain.PeerUser}})

	m := newRootInternal(st, 50)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	// Type a query and select Alice.
	for _, r := range "ali" {
		next, _ = m.handleMainKey(tea.KeyPressMsg{Code: r, Text: string(r)})
		m = next.(RootModel)
	}
	next, _ = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = next.(RootModel)
	require.Equal(t, []int64{1}, m.chatPicker.SelectedIDs())

	// A new matching bot dialog arrives while the picker is open.
	st.SetChat(domain.Chat{ID: 2, Title: "AliBot", Username: "ali_bot", IsBot: true, Peer: domain.Peer{ID: 2, Type: domain.PeerUser}})
	next, cmd = m.Update(project.Delta{
		Sub: m.chatListSub,
		ChatList: &project.ChatListDelta{
			Kind: project.ChatListReset,
		},
	})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)

	assert.Equal(t, "ali", m.chatPicker.Query(), "query must be preserved across live refresh")
	assert.Equal(t, []int64{1}, m.chatPicker.SelectedIDs(), "selection must be preserved across live refresh")
	require.Len(t, m.chatPicker.Results(), 2, "new dialog should appear live in open picker")
}
