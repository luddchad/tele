package screens

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
)

func TestChatPicker_SingleEnterSelectsHighlightedWhenUntouched(t *testing.T) {
	chats := []project.ChatRow{
		{ID: 1, Title: "Alice"},
		{ID: 2, Title: "Steffi", Username: "steffi_x"},
	}
	m := NewChatPickerModel(chats, nil, 80, 30, keys.DefaultKeyMap())

	// Move down to Steffi and press Enter without toggling Tab.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	msg, ok := cmd().(ApplyVisibleChatsMsg)
	require.True(t, ok)
	assert.Equal(t, []int64{2}, msg.ChatIDs)
}

func TestChatPicker_MultiSelectAndFilterAndReset(t *testing.T) {
	chats := []project.ChatRow{
		{ID: 1, Title: "Alice"},
		{ID: 2, Title: "Steffi", Username: "steffi_x"},
		{ID: 3, Title: "Work", Username: "workchat"},
	}
	m := NewChatPickerModel(chats, []int64{3}, 80, 30, keys.DefaultKeyMap())

	// When query is empty, previously selected chat sorts to the top.
	require.Len(t, m.Results(), 3)
	assert.Equal(t, int64(3), m.Results()[0].ID)

	// Filter by @username.
	for _, r := range "@steffi" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	require.Len(t, m.Results(), 1)
	assert.Equal(t, int64(2), m.Results()[0].ID)

	// Toggle Steffi with Space (and confirm Space does not enter query text).
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	assert.Equal(t, "@steffi", m.Query())
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	msg, ok := cmd().(ApplyVisibleChatsMsg)
	require.True(t, ok)
	assert.Equal(t, []int64{2, 3}, msg.ChatIDs)

	// Ctrl+R resets to all chats.
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	require.NotNil(t, cmd)
	reset, ok := cmd().(ApplyVisibleChatsMsg)
	require.True(t, ok)
	assert.Nil(t, reset.ChatIDs)

	// View includes title and selected count.
	view := m.View()
	assert.Contains(t, view, "Visible Chats")
	assert.Contains(t, view, "2 selected")
}

func TestChatPicker_EscCancels(t *testing.T) {
	m := NewChatPickerModel([]project.ChatRow{{ID: 1, Title: "Alice"}}, nil, 80, 30, keys.DefaultKeyMap())
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd)
	_, ok := cmd().(CloseChatPickerMsg)
	assert.True(t, ok)
}

func TestChatPicker_FuzzyRankingGhostAutocompleteTabAndCtrlU(t *testing.T) {
	chats := []project.ChatRow{
		{ID: 1, Title: "Pastel Notes"},
		{ID: 2, Title: "Steffi", Username: "steffi_x"},
		{ID: 3, Title: "Work Group"},
		{ID: 4, Title: "Fast Feedback"},
	}
	m := NewChatPickerModel(chats, nil, 80, 30, keys.DefaultKeyMap())

	// Prefix match ("st" -> "Steffi") ranks above substring ("Pastel Notes")
	// and resets cursor to index 0.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	m, _ = m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	require.Len(t, m.Results(), 3)
	assert.Equal(t, int64(2), m.Results()[0].ID)
	assert.Equal(t, int64(1), m.Results()[1].ID)
	assert.Equal(t, int64(4), m.Results()[2].ID)
	assert.Contains(t, m.View(), "effi")

	// Tab completes the highlighted title into the query.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	assert.Equal(t, "Steffi", m.Query())

	// Ctrl+U clears the query.
	m, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	assert.Equal(t, "", m.Query())
	assert.Len(t, m.Results(), 4)

	// Fuzzy subsequence matches ("stf" -> "Steffi", "wg" -> "Work Group").
	for _, r := range "stf" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	require.NotEmpty(t, m.Results())
	assert.Equal(t, int64(2), m.Results()[0].ID)

	m, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "wg" {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	require.Len(t, m.Results(), 1)
	assert.Equal(t, int64(3), m.Results()[0].ID)
}
