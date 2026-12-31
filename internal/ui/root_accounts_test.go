package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/accounts"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func TestAccountSwitcher_SelectAndRender(t *testing.T) {
	entries := []accounts.AccountEntry{
		{Name: "main", ConfigPath: "/cfg/config.yml", UserLabel: "@alice", Unread: 4, Active: true},
		{Name: "alt", ConfigPath: "/cfg/alt.yml", UserLabel: "@alice_alt", Unread: 1, Active: false},
	}
	as := components.NewAccountSwitcher(entries, 80, 24)
	view := as.View()
	assert.Contains(t, view, "main (@alice)")
	assert.Contains(t, view, "4 unread")
	assert.Contains(t, view, "● active")
	assert.Contains(t, view, "alt (@alice_alt)")

	as, res := as.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	assert.True(t, res.Open)
	assert.Equal(t, 1, as.Cursor())

	_, res = as.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, res.Open)
	assert.Equal(t, "/cfg/alt.yml", res.SwitchTo)
}

func TestShell_SwitchAccountPath(t *testing.T) {
	st := store.NewMemory()
	entries := []accounts.AccountEntry{
		{Name: "main", ConfigPath: "/cfg/config.yml", Active: true},
		{Name: "alt", ConfigPath: "/cfg/alt.yml", Active: false},
	}
	root := newRootInternal(st, 50).WithScreen(ScreenMain).WithAccountSwitcher("/cfg/config.yml", func() []accounts.AccountEntry {
		return entries
	})
	root.width, root.height = 100, 30
	root, _ = root.openAccountSwitcher()
	require.NotNil(t, root.accountSwitcher)

	sh := NewShell(root, func() RootModel { return root })
	m, _ := sh.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	assert.Equal(t, "/cfg/alt.yml", m.(Shell).SwitchAccountPath())
}
