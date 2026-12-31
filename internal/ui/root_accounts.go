package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/accounts"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

// WithAccountSwitcher wires config-based multi-account discovery into the model.
func (m RootModel) WithAccountSwitcher(activeCfgPath string, discover func() []accounts.AccountEntry) RootModel {
	m.activeCfgPath = activeCfgPath
	m.discoverAccounts = discover
	if discover != nil {
		if list := discover(); len(list) > 1 {
			m.statusBar.SetAccountLabel(accounts.NameForConfig(activeCfgPath))
		}
	}
	return m
}

// SwitchAccountPath returns the config path selected for switching, or "".
func (m RootModel) SwitchAccountPath() string { return m.switchAccountPath }

func (m RootModel) openAccountSwitcher() (RootModel, tea.Cmd) {
	if m.discoverAccounts == nil {
		m.statusBar.SetStatus("Account switcher unavailable")
		return m, nil
	}
	entries := m.discoverAccounts()
	if len(entries) <= 1 {
		m.statusBar.SetStatus("Only one account configured in config dir")
		return m, nil
	}
	m.contextMenu = nil
	m.chatMenu = nil
	m.accountSwitcher = components.NewAccountSwitcher(entries, m.width, m.height)
	return m, nil
}
