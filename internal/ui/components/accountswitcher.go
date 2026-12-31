package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sorokin-vladimir/tele/internal/accounts"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// AccountSwitchResult reports what the user did in AccountSwitcher.
type AccountSwitchResult struct {
	Open     bool
	SwitchTo string // non-empty config path when switching accounts
}

// AccountSwitcher is a centered overlay listing configured tele accounts with
// unread counts and the active account badge. Strictly canvas-guard compliant.
type AccountSwitcher struct {
	entries []accounts.AccountEntry
	cursor  int
	width   int
	height  int
}

func NewAccountSwitcher(entries []accounts.AccountEntry, width, height int) *AccountSwitcher {
	cursor := 0
	for i, e := range entries {
		if e.Active {
			cursor = i
			break
		}
	}
	return &AccountSwitcher{
		entries: append([]accounts.AccountEntry(nil), entries...),
		cursor:  cursor,
		width:   width,
		height:  height,
	}
}

func (a *AccountSwitcher) Cursor() int { return a.cursor }

func (a *AccountSwitcher) SetSize(w, h int) {
	a.width = w
	a.height = h
}

func (a *AccountSwitcher) Update(msg tea.KeyPressMsg) (*AccountSwitcher, AccountSwitchResult) {
	switch keys.NormalizeKey(msg.String()) {
	case "esc", "q", "ctrl+a":
		return a, AccountSwitchResult{Open: false}
	case "j", "down", "ctrl+j":
		if len(a.entries) > 0 {
			a.cursor = (a.cursor + 1) % len(a.entries)
		}
	case "k", "up", "ctrl+k":
		if len(a.entries) > 0 {
			a.cursor = (a.cursor - 1 + len(a.entries)) % len(a.entries)
		}
	case "enter":
		if a.cursor >= 0 && a.cursor < len(a.entries) {
			e := a.entries[a.cursor]
			if e.Active {
				return a, AccountSwitchResult{Open: false}
			}
			return a, AccountSwitchResult{Open: false, SwitchTo: e.ConfigPath}
		}
		return a, AccountSwitchResult{Open: false}
	}
	return a, AccountSwitchResult{Open: true}
}

func (a *AccountSwitcher) View() string {
	boxW := min(60, max(36, a.width-8))
	innerW := boxW - 2
	s := theme.S()
	rowBg := s.PickerBg
	selBg := s.MenuSelected
	dim := s.MentionDim
	contentW := max(8, innerW-2)

	var rows []string
	if len(a.entries) == 0 {
		line := dim.Render(" No accounts found")
		if rem := innerW - lipgloss.Width(line); rem > 0 {
			line += rowBg.Width(rem).Render("")
		}
		rows = append(rows, line)
	} else {
		for i, e := range a.entries {
			st, fill, metaSt := rowBg, rowBg, dim
			if i == a.cursor {
				st, fill, metaSt = selBg, selBg, selBg
			}
			var badges []string
			if e.Unread > 0 {
				badges = append(badges, fmt.Sprintf("%d unread", e.Unread))
			}
			if e.Active {
				badges = append(badges, "● active")
			}
			right := strings.Join(badges, " · ")
			rightW := lipgloss.Width(right)
			if rightW > 0 {
				rightW += 2
			}
			label := e.Name
			if e.UserLabel != "" {
				label += " (" + e.UserLabel + ")"
			}
			left := st.Render(" " + TruncateText(label, max(4, contentW-rightW)))
			if right != "" {
				gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(right)-1)
				rows = append(rows, left+fill.Width(gap).Render("")+metaSt.Render(right+" "))
			} else {
				if rem := innerW - lipgloss.Width(left); rem > 0 {
					left += fill.Width(rem).Render("")
				}
				rows = append(rows, left)
			}
		}
	}

	hints := [][2]string{{"j/k", "move"}, {"enter", "switch"}, {"esc", "close"}}
	hint := OverlayHint(hints, nil)
	content := strings.Join(rows, "\n")
	return RenderBox(content, "Accounts", "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(rows)+2)
}
