package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// MessageDetailsTab selects which list the MessageDetailsModal shows.
type MessageDetailsTab int

const (
	TabReactions MessageDetailsTab = iota
	TabReadBy
)

// MessageDetailsResult reports what the user did in MessageDetailsModal.
type MessageDetailsResult struct {
	Open   bool
	UserID int64 // non-zero when Enter opens the selected user's profile
}

// MessageDetailsModal is a centered overlay listing who reacted to a message
// and (for small groups) who read it. Strictly canvas-guard compliant.
type MessageDetailsModal struct {
	chatID  int64
	msgID   int
	details domain.MessageDetails
	loaded  bool
	tab     MessageDetailsTab
	cursor  int
	scroll  int
	width   int
	height  int
}

func NewMessageDetailsModal(chatID int64, msgID int, width, height int) *MessageDetailsModal {
	return &MessageDetailsModal{
		chatID: chatID,
		msgID:  msgID,
		width:  width,
		height: height,
	}
}

func (m *MessageDetailsModal) ChatID() int64            { return m.chatID }
func (m *MessageDetailsModal) MsgID() int               { return m.msgID }
func (m *MessageDetailsModal) Tab() MessageDetailsTab   { return m.tab }
func (m *MessageDetailsModal) Cursor() int              { return m.cursor }
func (m *MessageDetailsModal) Loaded() bool             { return m.loaded }

func (m *MessageDetailsModal) SetDetails(d domain.MessageDetails) {
	m.details = d
	m.loaded = true
	if len(d.Reactions) == 0 && len(d.ReadBy) > 0 {
		m.tab = TabReadBy
	}
	m.clamp()
}

func (m *MessageDetailsModal) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.clamp()
}

func (m *MessageDetailsModal) itemCount() int {
	if !m.loaded {
		return 0
	}
	if m.tab == TabReactions {
		return len(m.details.Reactions)
	}
	return len(m.details.ReadBy)
}

func (m *MessageDetailsModal) selectedUserID() int64 {
	if !m.loaded || m.itemCount() == 0 {
		return 0
	}
	if m.tab == TabReactions {
		return m.details.Reactions[m.cursor].UserID
	}
	return m.details.ReadBy[m.cursor].UserID
}

func (m *MessageDetailsModal) boxDims() (boxW, innerW, vh int) {
	boxW = min(64, max(36, m.width-6))
	innerW = boxW - 2
	// Reserve 2 rows for tabs + divider inside the modal body.
	vh = min(18, max(4, m.height-8))
	return boxW, innerW, vh
}

func (m *MessageDetailsModal) clamp() {
	n := m.itemCount()
	if n == 0 {
		m.cursor = 0
		m.scroll = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	_, _, vh := m.boxDims()
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+vh {
		m.scroll = m.cursor - vh + 1
	}
	if maxOff := max(0, n-vh); m.scroll > maxOff {
		m.scroll = maxOff
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

func (m *MessageDetailsModal) Update(msg tea.KeyPressMsg) (*MessageDetailsModal, MessageDetailsResult) {
	_, _, vh := m.boxDims()
	switch keys.NormalizeKey(msg.String()) {
	case "esc", "space", " ", "q", "R":
		return m, MessageDetailsResult{Open: false}
	case "tab", "shift+tab":
		if m.tab == TabReactions {
			m.tab = TabReadBy
		} else {
			m.tab = TabReactions
		}
		m.cursor = 0
		m.scroll = 0
		m.clamp()
	case "h", "left":
		if m.tab != TabReactions {
			m.tab = TabReactions
			m.cursor = 0
			m.scroll = 0
			m.clamp()
		}
	case "l", "right":
		if m.tab != TabReadBy {
			m.tab = TabReadBy
			m.cursor = 0
			m.scroll = 0
			m.clamp()
		}
	case "j", "down", "ctrl+j":
		if m.cursor+1 < m.itemCount() {
			m.cursor++
			m.clamp()
		}
	case "k", "up", "ctrl+k":
		if m.cursor > 0 {
			m.cursor--
			m.clamp()
		}
	case "ctrl+d", "pgdown":
		m.cursor += max(1, vh/2)
		m.clamp()
	case "ctrl+u", "pgup":
		m.cursor -= max(1, vh/2)
		m.clamp()
	case "g":
		m.cursor = 0
		m.clamp()
	case "G":
		m.cursor = max(0, m.itemCount()-1)
		m.clamp()
	case "enter":
		if uid := m.selectedUserID(); uid != 0 {
			return m, MessageDetailsResult{Open: false, UserID: uid}
		}
	}
	return m, MessageDetailsResult{Open: true}
}

func (m *MessageDetailsModal) View() string {
	boxW, innerW, vh := m.boxDims()
	s := theme.S()
	rowBg := s.PickerBg
	selBg := s.MenuSelected
	dim := s.MentionDim
	contentW := max(8, innerW-2)

	padRow := func(txt string, st, fill lipgloss.Style) string {
		r := st.Render(" " + txt)
		if rem := innerW - lipgloss.Width(r); rem > 0 {
			r += fill.Width(rem).Render("")
		}
		return r
	}

	reactCount := len(m.details.Reactions)
	if m.details.TotalReacts > reactCount {
		reactCount = m.details.TotalReacts
	}
	tab1Label := fmt.Sprintf(" Reactions (%d) ", reactCount)
	tab2Label := fmt.Sprintf(" Seen by (%d) ", len(m.details.ReadBy))
	activeTab := s.MenuSelected.Bold(true)
	inactiveTab := dim
	var tabBar string
	if m.tab == TabReactions {
		tabBar = activeTab.Render(tab1Label) + rowBg.Render(" ") + inactiveTab.Render(tab2Label)
	} else {
		tabBar = inactiveTab.Render(tab1Label) + rowBg.Render(" ") + activeTab.Render(tab2Label)
	}
	if rem := innerW - lipgloss.Width(tabBar); rem > 0 {
		tabBar += rowBg.Width(rem).Render("")
	}
	divider := dim.Render(strings.Repeat("─", innerW))

	var rows []string
	rows = append(rows, tabBar, divider)

	switch {
	case !m.loaded:
		rows = append(rows, padRow("Loading…", dim, rowBg))
	case m.tab == TabReactions && len(m.details.Reactions) == 0:
		rows = append(rows, padRow("No reactions yet", dim, rowBg))
	case m.tab == TabReadBy && len(m.details.ReadBy) == 0:
		emptyMsg := "No read receipts yet"
		if m.details.ReadByErr != "" {
			emptyMsg = m.details.ReadByErr
		}
		rows = append(rows, padRow(TruncateText(emptyMsg, contentW), dim, rowBg))
	case m.tab == TabReactions:
		end := min(len(m.details.Reactions), m.scroll+vh)
		for i := m.scroll; i < end; i++ {
			r := m.details.Reactions[i]
			name := r.Name
			if r.Username != "" && r.Username != name {
				name += " (@" + r.Username + ")"
			}
			ts := ""
			if !r.Date.IsZero() {
				ts = r.Date.Format("15:04")
			}
			prefix := r.Emoji + " "
			rightW := lipgloss.Width(ts)
			if rightW > 0 {
				rightW += 2
			}
			leftMax := max(4, contentW-lipgloss.Width(prefix)-rightW)
			line := prefix + TruncateText(name, leftMax)
			st, fill := rowBg, rowBg
			if i == m.cursor {
				st, fill = selBg, selBg
			}
			if ts != "" {
				left := st.Render(" " + line)
				gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(ts)-1)
				rows = append(rows, left+fill.Width(gap).Render("")+st.Render(ts+" "))
			} else {
				rows = append(rows, padRow(line, st, fill))
			}
		}
	case m.tab == TabReadBy:
		end := min(len(m.details.ReadBy), m.scroll+vh)
		for i := m.scroll; i < end; i++ {
			r := m.details.ReadBy[i]
			name := r.Name
			if name == "" {
				name = fmt.Sprintf("User %d", r.UserID)
			}
			if r.Username != "" && r.Username != name {
				name += " (@" + r.Username + ")"
			}
			ts := ""
			if !r.Date.IsZero() {
				ts = r.Date.Format("15:04")
			}
			rightW := lipgloss.Width(ts)
			if rightW > 0 {
				rightW += 2
			}
			line := TruncateText(name, max(4, contentW-rightW))
			st, fill := rowBg, rowBg
			if i == m.cursor {
				st, fill = selBg, selBg
			}
			if ts != "" {
				left := st.Render(" " + line)
				gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(ts)-1)
				rows = append(rows, left+fill.Width(gap).Render("")+st.Render(ts+" "))
			} else {
				rows = append(rows, padRow(line, st, fill))
			}
		}
	}

	hints := [][2]string{{"tab", "switch"}}
	if m.itemCount() > 0 {
		hints = append(hints, [2]string{"j/k", "move"})
		if m.selectedUserID() != 0 {
			hints = append(hints, [2]string{"enter", "profile"})
		}
	}
	hints = append(hints, [2]string{"esc", "close"})
	hint := OverlayHint(hints, nil)

	content := strings.Join(rows, "\n")
	return RenderBox(content, "Message details", "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(rows)+2)
}
