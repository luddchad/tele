package screens

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	runewidth "github.com/mattn/go-runewidth"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// ApplyVisibleChatsMsg asks RootModel to apply the chosen visible chat IDs.
// A nil/empty slice resets the filter so all chats are visible.
type ApplyVisibleChatsMsg struct {
	ChatIDs []int64
}

// CloseChatPickerMsg closes the picker without changing visibility.
type CloseChatPickerMsg struct{}

const (
	chatPickerWidth   = 60
	chatPickerMaxRows = 12
)

// ChatPickerModel is a searchable multi-select overlay for choosing which chats
// remain visible while all other chats stay completely hidden.
type ChatPickerModel struct {
	query       string
	all         []project.ChatRow
	results     []project.ChatRow
	selected    map[int64]bool
	touched     bool
	chatsLoaded bool
	list        *components.ListView
	width       int
	height      int
	keyMap      keys.KeyMap
}

// NewChatPickerModel builds the visible-chats picker. A nil chats slice shows
// a loading indicator until SetChats is called.
func NewChatPickerModel(chats []project.ChatRow, selectedIDs []int64, width, height int, km keys.KeyMap) *ChatPickerModel {
	sel := make(map[int64]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		if id != 0 {
			sel[id] = true
		}
	}
	m := &ChatPickerModel{
		selected: sel,
		list:     components.NewListView(false),
		width:    width,
		height:   height,
		keyMap:   km,
	}
	if chats != nil {
		m.SetChats(chats)
	}
	return m
}

// SetChats installs the full chat list for picking while keeping the current
// query and selection.
func (m *ChatPickerModel) SetChats(chats []project.ChatRow) {
	m.all = chats
	m.chatsLoaded = true
	m.filter(false)
}

// SetSize updates the overlay viewport bounds.
func (m *ChatPickerModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Query returns the current search query.
func (m *ChatPickerModel) Query() string { return m.query }

// Results returns the currently filtered rows.
func (m *ChatPickerModel) Results() []project.ChatRow { return m.results }

// SelectedIDs returns the selected chat IDs in chat-list order.
func (m *ChatPickerModel) SelectedIDs() []int64 { return m.selectedSliceInOrder() }

func (m *ChatPickerModel) selectedSliceInOrder() []int64 {
	if len(m.selected) == 0 {
		return nil
	}
	out := make([]int64, 0, len(m.selected))
	seen := make(map[int64]bool, len(m.selected))
	for _, c := range m.all {
		if m.selected[c.ID] && !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	for id, ok := range m.selected {
		if ok && !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func (m *ChatPickerModel) toggleCurrent() {
	cursor := m.list.Cursor()
	if cursor >= 0 && cursor < len(m.results) {
		id := m.results[cursor].ID
		if m.selected[id] {
			delete(m.selected, id)
		} else {
			m.selected[id] = true
		}
		m.touched = true
	}
}

func isSubsequence(needle, haystack string) bool {
	if needle == "" {
		return false
	}
	nr := []rune(needle)
	hr := []rune(haystack)
	ni := 0
	for _, h := range hr {
		if h == nr[ni] {
			ni++
			if ni == len(nr) {
				return true
			}
		}
	}
	return false
}

func (m *ChatPickerModel) filter(resetCursor bool) {
	q := strings.TrimSpace(m.query)
	if q == "" {
		selectedRows := make([]project.ChatRow, 0, len(m.selected))
		otherRows := make([]project.ChatRow, 0, len(m.all))
		for _, c := range m.all {
			if m.selected[c.ID] {
				selectedRows = append(selectedRows, c)
			} else {
				otherRows = append(otherRows, c)
			}
		}
		m.results = append(selectedRows, otherRows...)
	} else {
		qLower := strings.ToLower(q)
		qNoAt := strings.TrimPrefix(qLower, "@")
		qCompact := strings.ReplaceAll(qLower, " ", "")
		type ranked struct {
			row  project.ChatRow
			tier int
			sel  bool
			idx  int
		}
		var matches []ranked
		for i, c := range m.all {
			titleLower := strings.ToLower(c.Title)
			userLower := strings.ToLower(strings.TrimPrefix(c.Username, "@"))
			tier := -1
			switch {
			case strings.HasPrefix(titleLower, qLower) || (userLower != "" && qNoAt != "" && strings.HasPrefix(userLower, qNoAt)):
				tier = 0
			case strings.Contains(titleLower, qLower) || (userLower != "" && qNoAt != "" && strings.Contains(userLower, qNoAt)):
				tier = 1
			case isSubsequence(qCompact, strings.ReplaceAll(titleLower, " ", "")) || (userLower != "" && qNoAt != "" && isSubsequence(qNoAt, userLower)):
				tier = 2
			}
			if tier >= 0 {
				matches = append(matches, ranked{row: c, tier: tier, sel: m.selected[c.ID], idx: i})
			}
		}
		sort.SliceStable(matches, func(i, j int) bool {
			if matches[i].tier != matches[j].tier {
				return matches[i].tier < matches[j].tier
			}
			if matches[i].sel != matches[j].sel {
				return matches[i].sel
			}
			return matches[i].idx < matches[j].idx
		})
		m.results = make([]project.ChatRow, len(matches))
		for i, r := range matches {
			m.results[i] = r.row
		}
	}
	m.list.SetCount(len(m.results))
	if resetCursor {
		m.list.SetCursor(0)
	}
}

func (m *ChatPickerModel) autocompleteGhost() string {
	if m.query == "" {
		return ""
	}
	cursor := m.list.Cursor()
	if cursor < 0 || cursor >= len(m.results) {
		return ""
	}
	row := m.results[cursor]
	qLower := strings.ToLower(m.query)
	qRunes := []rune(m.query)
	if strings.HasPrefix(strings.ToLower(row.Title), qLower) {
		tr := []rune(row.Title)
		if len(qRunes) < len(tr) {
			return string(tr[len(qRunes):])
		}
		return ""
	}
	if row.Username != "" {
		user := strings.TrimPrefix(row.Username, "@")
		candidate := user
		if strings.HasPrefix(m.query, "@") {
			candidate = "@" + user
		}
		if strings.HasPrefix(strings.ToLower(candidate), qLower) {
			cr := []rune(candidate)
			if len(qRunes) < len(cr) {
				return string(cr[len(qRunes):])
			}
			return ""
		}
	}
	return " → " + row.Title
}

func inputLineWithGhost(text, ghost string, inner int) string {
	const prompt = "> "
	budget := inner - runewidth.StringWidth(prompt) - runewidth.StringWidth(searchCaret)
	if budget < 1 {
		return runewidth.Truncate(prompt+searchCaret, max(inner, 0), "")
	}
	if w := runewidth.StringWidth(text); w > budget {
		text = runewidth.TruncateLeft(text, w-budget+1, "…")
		ghost = ""
	} else if ghost != "" {
		rem := budget - w
		if rem <= 0 {
			ghost = ""
		} else if runewidth.StringWidth(ghost) > rem {
			ghost = runewidth.Truncate(ghost, rem, "…")
		}
	}
	line := theme.S().SearchPrompt.Render(prompt) +
		theme.S().Body.Render(text) +
		theme.S().Body.Render(searchCaret)
	if ghost != "" {
		line += theme.NewStyle().Foreground(theme.T().TextMuted).Inline(true).Render(ghost)
	}
	return line
}

func (m *ChatPickerModel) Update(msg tea.Msg) (*ChatPickerModel, tea.Cmd) {
	if paste, ok := msg.(tea.PasteMsg); ok {
		m.query += paste.Content
		m.filter(true)
		return m, nil
	}
	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch km.Code {
	case tea.KeyEsc:
		return m, func() tea.Msg { return CloseChatPickerMsg{} }
	case tea.KeySpace:
		m.toggleCurrent()
		return m, nil
	case tea.KeyTab:
		cursor := m.list.Cursor()
		if m.query != "" && cursor >= 0 && cursor < len(m.results) {
			row := m.results[cursor]
			if !strings.EqualFold(strings.TrimSpace(m.query), row.Title) {
				m.query = row.Title
				m.filter(true)
				return m, nil
			}
		}
		m.toggleCurrent()
		return m, nil
	case tea.KeyEnter:
		if !m.touched && len(m.selected) == 0 {
			cursor := m.list.Cursor()
			if cursor >= 0 && cursor < len(m.results) {
				id := m.results[cursor].ID
				return m, func() tea.Msg { return ApplyVisibleChatsMsg{ChatIDs: []int64{id}} }
			}
			return m, func() tea.Msg { return CloseChatPickerMsg{} }
		}
		ids := m.selectedSliceInOrder()
		return m, func() tea.Msg { return ApplyVisibleChatsMsg{ChatIDs: ids} }
	case tea.KeyBackspace:
		if len(m.query) > 0 {
			r := []rune(m.query)
			m.query = string(r[:len(r)-1])
			m.filter(true)
		}
		return m, nil
	case tea.KeyDown:
		m.list.MoveDown()
		return m, nil
	case tea.KeyUp:
		m.list.MoveUp()
		return m, nil
	default:
		switch keys.NormalizeKey(km.String()) {
		case "ctrl+r":
			return m, func() tea.Msg { return ApplyVisibleChatsMsg{ChatIDs: nil} }
		case "ctrl+u":
			if m.query != "" {
				m.query = ""
				m.filter(true)
			}
		case "ctrl+j":
			m.list.MoveDown()
		case "ctrl+k":
			m.list.MoveUp()
		default:
			if km.Text == " " {
				m.toggleCurrent()
				return m, nil
			}
			if km.Text != "" {
				m.query += km.Text
				m.filter(true)
			}
		}
		return m, nil
	}
}

func (m *ChatPickerModel) hint() string {
	return components.OverlayHint([][2]string{
		{"↑/↓", "nav"},
		{"space", "toggle"},
		{"tab", "complete"},
		{"enter", "apply"},
		{"ctrl+r", "all"},
		{"esc", "cancel"},
	}, nil)
}

func (m *ChatPickerModel) visibleRows() int {
	maxRows := chatPickerMaxRows
	if m.height > 0 {
		avail := m.height - 8
		if avail < 4 {
			avail = 4
		}
		if avail < maxRows {
			maxRows = avail
		}
	}
	return maxRows
}

func (m *ChatPickerModel) View() string {
	w := chatPickerWidth
	if m.width > 0 && m.width < w {
		w = m.width
	}

	hint := m.hint()
	if hintW := lipgloss.Width(" " + hint + " "); hintW+2 > w-2 {
		w = hintW + 4
	}
	if m.width > 0 && w > m.width {
		w = m.width
	}

	inner := w - 2
	if inner < 1 {
		inner = 1
	}

	topRight := "all shown"
	if n := len(m.selected); n > 0 {
		topRight = fmt.Sprintf("%d selected", n)
	}

	queryLine := inputLineWithGhost(m.query, m.autocompleteGhost(), inner)
	divider := theme.S().Separator.Render(strings.Repeat("─", inner))
	lines := []string{queryLine, divider}

	vis := m.visibleRows()
	if !m.chatsLoaded {
		lines = append(lines, theme.S().SearchHeader.Width(inner).Render("Loading chats..."))
	} else if len(m.results) == 0 {
		lines = append(lines, theme.S().SearchHeader.Width(inner).Render("no matching chats"))
	} else {
		rowFn := func(i int, selected bool) string {
			c := m.results[i]
			mark := "[ ] "
			if m.selected[c.ID] {
				mark = "[x] "
			}
			label := mark + c.Title
			if c.Username != "" {
				suffix := " @" + c.Username
				if runewidth.StringWidth(label)+runewidth.StringWidth(suffix) <= inner {
					label += suffix
				}
			}
			label = runewidth.Truncate(label, inner, "…")
			style := theme.S().Body
			if selected {
				style = theme.S().SearchActiveRow
			}
			return style.Inline(true).Width(inner).MaxWidth(inner).Render(label)
		}
		lines = append(lines, m.list.Render(vis, rowFn)...)
	}

	content := strings.Join(lines, "\n")
	h := len(lines) + 2
	sb := m.list.Scrollbar(vis, 2)
	return components.RenderBox(content, "Visible Chats", topRight, hint, "", lipgloss.RoundedBorder(), nil, w, h, sb)
}
