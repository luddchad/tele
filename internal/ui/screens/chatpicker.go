package screens

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	runewidth "github.com/mattn/go-runewidth"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// ApplyVisibleChatsMsg asks RootModel to apply the chosen visible chat IDs.
// A nil/empty slice resets the filter so all chats are visible. Rows optionally
// carries row metadata for newly discovered contacts/bots not yet in the store.
type ApplyVisibleChatsMsg struct {
	ChatIDs []int64
	Rows    []project.ChatRow
}

// CloseChatPickerMsg closes the picker without changing visibility.
type CloseChatPickerMsg struct{}

// PickerSearchRequest asks RootModel to run a server-side contact/username
// search for the chat picker overlay.
type PickerSearchRequest struct {
	Query  string
	Serial int
}

// PickerSearchResult carries server-side search results back to ChatPickerModel.
type PickerSearchResult struct {
	Query  string
	Serial int
	Chats  []project.ChatRow
	Err    error
}

type pickerDebounceMsg struct{ Serial int }
type pickerSpinnerTickMsg struct{ Serial int }

// IsChatPickerInternalMsg reports whether msg is an internal ChatPickerModel
// tick that must be routed back into Update (debounce / spinner).
func IsChatPickerInternalMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case pickerDebounceMsg, pickerSpinnerTickMsg:
		return true
	}
	return false
}

const (
	chatPickerWidth   = 60
	chatPickerMaxRows = 12
)

type pickerRow struct {
	header string
	chat   project.ChatRow
	isChat bool
}

// ChatPickerModel is a searchable multi-select overlay for choosing which chats
// remain visible while all other chats stay completely hidden.
type ChatPickerModel struct {
	query         string
	all           []project.ChatRow
	results       []project.ChatRow
	globalResults []project.ChatRow
	globalLoading bool
	serial        int
	spinner       components.Spinner
	selected      map[int64]bool
	pickedRows    map[int64]project.ChatRow
	touched       bool
	chatsLoaded   bool
	list          *components.ListView
	width         int
	height        int
	keyMap        keys.KeyMap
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
		selected:   sel,
		pickedRows: make(map[int64]project.ChatRow),
		spinner:    components.NewSpinner(),
		list:       components.NewListView(false),
		width:      width,
		height:     height,
		keyMap:     km,
	}
	if chats != nil {
		m.SetChats(chats)
	}
	return m
}

// SetChats installs the full chat list for picking while keeping the current
// query, selection, and global search results.
func (m *ChatPickerModel) SetChats(chats []project.ChatRow) {
	m.all = chats
	m.chatsLoaded = true
	m.globalResults = dedupGlobal(m.globalResults, m.all)
	m.filter(false)
}

// SetSize updates the overlay viewport bounds.
func (m *ChatPickerModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Query returns the current search query.
func (m *ChatPickerModel) Query() string { return m.query }

// Results returns the currently filtered local dialog rows.
func (m *ChatPickerModel) Results() []project.ChatRow { return m.results }

// GlobalResults returns the currently displayed server-side search results.
func (m *ChatPickerModel) GlobalResults() []project.ChatRow { return m.globalResults }

// GlobalLoading reports whether a server-side search request is in flight.
func (m *ChatPickerModel) GlobalLoading() bool { return m.globalLoading }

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

func (m *ChatPickerModel) selectedRowsInOrder() []project.ChatRow {
	ids := m.selectedSliceInOrder()
	if len(ids) == 0 {
		return nil
	}
	byID := make(map[int64]project.ChatRow, len(m.all)+len(m.globalResults)+len(m.pickedRows))
	for _, c := range m.all {
		byID[c.ID] = c
	}
	for _, c := range m.globalResults {
		if _, ok := byID[c.ID]; !ok {
			byID[c.ID] = c
		}
	}
	for id, c := range m.pickedRows {
		if _, ok := byID[id]; !ok {
			byID[id] = c
		}
	}
	out := make([]project.ChatRow, 0, len(ids))
	for _, id := range ids {
		if row, ok := byID[id]; ok {
			out = append(out, row)
		}
	}
	return out
}

func (m *ChatPickerModel) showSections() bool {
	return strings.TrimSpace(m.query) != "" && (len(m.globalResults) > 0 || m.globalLoading)
}

func (m *ChatPickerModel) rowModel() []pickerRow {
	sections := m.showSections()
	rows := make([]pickerRow, 0, len(m.results)+len(m.globalResults)+2)
	if sections && len(m.results) > 0 {
		rows = append(rows, pickerRow{header: "Chats"})
	}
	for _, c := range m.results {
		rows = append(rows, pickerRow{chat: c, isChat: true})
	}
	if sections {
		header := "New contacts"
		if m.globalLoading {
			header += " " + m.spinner.View()
		}
		rows = append(rows, pickerRow{header: header})
	}
	for _, c := range m.globalResults {
		rows = append(rows, pickerRow{chat: c, isChat: true})
	}
	return rows
}

func (m *ChatPickerModel) selectableAt(cursor int) (project.ChatRow, bool) {
	rows := m.rowModel()
	if cursor < 0 || cursor >= len(rows) || !rows[cursor].isChat {
		return project.ChatRow{}, false
	}
	return rows[cursor].chat, true
}

func (m *ChatPickerModel) syncCount() {
	rows := m.rowModel()
	m.list.SetSelectable(func(i int) bool {
		return i >= 0 && i < len(rows) && rows[i].isChat
	})
	m.list.SetCount(len(rows))
}

func (m *ChatPickerModel) spinnerTick(serial int) tea.Cmd {
	return tea.Tick(searchSpinnerRate, func(time.Time) tea.Msg {
		return pickerSpinnerTickMsg{Serial: serial}
	})
}

func (m *ChatPickerModel) onQueryChanged(resetCursor bool) tea.Cmd {
	m.filter(resetCursor)
	m.serial++
	q := strings.TrimPrefix(strings.TrimSpace(m.query), "@")
	if len([]rune(q)) < searchMinChars {
		m.globalResults = nil
		m.globalLoading = false
		m.syncCount()
		return nil
	}
	serial := m.serial
	return tea.Tick(searchDebounce, func(time.Time) tea.Msg {
		return pickerDebounceMsg{Serial: serial}
	})
}

func (m *ChatPickerModel) toggleCurrent() {
	if row, ok := m.selectableAt(m.list.Cursor()); ok {
		if m.selected[row.ID] {
			delete(m.selected, row.ID)
			delete(m.pickedRows, row.ID)
		} else {
			m.selected[row.ID] = true
			if m.pickedRows == nil {
				m.pickedRows = make(map[int64]project.ChatRow)
			}
			m.pickedRows[row.ID] = row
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
		seen := make(map[int64]bool, len(m.selected))
		otherRows := make([]project.ChatRow, 0, len(m.all))
		for _, c := range m.all {
			if m.selected[c.ID] {
				selectedRows = append(selectedRows, c)
				seen[c.ID] = true
			} else {
				otherRows = append(otherRows, c)
			}
		}
		// Keep checked global hits visible at the top if the query is cleared
		// before pressing Enter.
		for id, row := range m.pickedRows {
			if m.selected[id] && !seen[id] {
				selectedRows = append(selectedRows, row)
				seen[id] = true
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
	m.syncCount()
	if resetCursor {
		m.list.SetCursor(0)
	}
}

func (m *ChatPickerModel) autocompleteGhost() string {
	if m.query == "" {
		return ""
	}
	row, ok := m.selectableAt(m.list.Cursor())
	if !ok {
		return ""
	}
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
	switch tm := msg.(type) {
	case pickerDebounceMsg:
		q := strings.TrimPrefix(strings.TrimSpace(m.query), "@")
		if tm.Serial != m.serial || len([]rune(q)) < searchMinChars {
			return m, nil
		}
		m.globalLoading = true
		m.syncCount()
		serial := m.serial
		query := m.query
		return m, tea.Batch(
			func() tea.Msg { return PickerSearchRequest{Query: query, Serial: serial} },
			m.spinnerTick(serial),
		)
	case pickerSpinnerTickMsg:
		if tm.Serial != m.serial || !m.globalLoading {
			return m, nil
		}
		m.spinner.Tick()
		return m, m.spinnerTick(tm.Serial)
	case PickerSearchResult:
		if tm.Serial != m.serial {
			return m, nil
		}
		m.globalLoading = false
		m.globalResults = dedupGlobal(tm.Chats, m.results, m.all)
		m.syncCount()
		return m, nil
	}
	if paste, ok := msg.(tea.PasteMsg); ok {
		m.query += paste.Content
		return m, m.onQueryChanged(true)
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
		if m.query != "" {
			if row, ok := m.selectableAt(m.list.Cursor()); ok {
				if !strings.EqualFold(strings.TrimSpace(m.query), row.Title) {
					m.query = row.Title
					return m, m.onQueryChanged(true)
				}
			}
		}
		m.toggleCurrent()
		return m, nil
	case tea.KeyEnter:
		if !m.touched && len(m.selected) == 0 {
			if row, ok := m.selectableAt(m.list.Cursor()); ok {
				return m, func() tea.Msg {
					return ApplyVisibleChatsMsg{ChatIDs: []int64{row.ID}, Rows: []project.ChatRow{row}}
				}
			}
			return m, func() tea.Msg { return CloseChatPickerMsg{} }
		}
		ids := m.selectedSliceInOrder()
		rows := m.selectedRowsInOrder()
		return m, func() tea.Msg { return ApplyVisibleChatsMsg{ChatIDs: ids, Rows: rows} }
	case tea.KeyBackspace:
		if len(m.query) > 0 {
			r := []rune(m.query)
			m.query = string(r[:len(r)-1])
			return m, m.onQueryChanged(true)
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
				return m, m.onQueryChanged(true)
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
				return m, m.onQueryChanged(true)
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
	rows := m.rowModel()
	if !m.chatsLoaded && len(rows) == 0 {
		lines = append(lines, theme.S().SearchHeader.Width(inner).Render("Loading chats..."))
	} else if len(rows) == 0 {
		lines = append(lines, theme.S().SearchHeader.Width(inner).Render("no matching chats"))
	} else {
		rowFn := func(i int, selected bool) string {
			r := rows[i]
			if !r.isChat {
				return theme.S().SearchHeader.Width(inner).MaxWidth(inner).Render(runewidth.Truncate(r.header, inner, "…"))
			}
			c := r.chat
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
