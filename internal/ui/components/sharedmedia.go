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

var sharedMediaTabs = []domain.MediaFilter{
	domain.MediaFilterPhotos,
	domain.MediaFilterVideos,
	domain.MediaFilterFiles,
	domain.MediaFilterLinks,
	domain.MediaFilterVoice,
}

type sharedMediaTabState struct {
	messages     []domain.Message
	nextOffsetID int
	loaded       bool
	loading      bool
	err          string
	cursor       int
	scroll       int
}

// SharedMediaResult reports what the user did in SharedMediaModal.
type SharedMediaResult struct {
	Open      bool
	NeedLoad  bool
	Filter    domain.MediaFilter
	OffsetID  int
	JumpMsgID int
	OpenURL   string
}

// SharedMediaModal is a centered tabbed browser for shared photos, videos,
// files, links, and voice messages in a chat or forum topic. Strictly
// canvas-guard compliant.
type SharedMediaModal struct {
	history domain.HistoryKey
	title   string
	tabIdx  int
	tabs    [5]sharedMediaTabState
	width   int
	height  int
}

func NewSharedMediaModal(h domain.HistoryKey, title string, width, height int) *SharedMediaModal {
	m := &SharedMediaModal{
		history: h,
		title:   title,
		width:   width,
		height:  height,
	}
	m.tabs[0].loading = true
	return m
}

func (m *SharedMediaModal) History() domain.HistoryKey { return m.history }
func (m *SharedMediaModal) Filter() domain.MediaFilter { return sharedMediaTabs[m.tabIdx] }
func (m *SharedMediaModal) Cursor() int                { return m.tabs[m.tabIdx].cursor }

func (m *SharedMediaModal) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.clamp()
}

func (m *SharedMediaModal) SetPage(filter domain.MediaFilter, offsetID int, msgs []domain.Message, nextOffsetID int, errMsg string) {
	idx := tabIndexFor(filter)
	ts := &m.tabs[idx]
	ts.loading = false
	ts.loaded = true
	if errMsg != "" {
		ts.err = errMsg
		return
	}
	ts.err = ""
	if offsetID == 0 {
		ts.messages = append([]domain.Message(nil), msgs...)
		ts.cursor = 0
		ts.scroll = 0
	} else {
		seen := make(map[int]bool, len(ts.messages))
		for _, existing := range ts.messages {
			seen[existing.ID] = true
		}
		for _, msg := range msgs {
			if !seen[msg.ID] {
				ts.messages = append(ts.messages, msg)
			}
		}
	}
	ts.nextOffsetID = nextOffsetID
	m.clamp()
}

func tabIndexFor(f domain.MediaFilter) int {
	for i, tf := range sharedMediaTabs {
		if tf == f {
			return i
		}
	}
	return 0
}

func (m *SharedMediaModal) boxDims() (boxW, innerW, vh int) {
	boxW = min(78, max(44, m.width-6))
	innerW = boxW - 2
	vh = min(18, max(5, m.height-8))
	return boxW, innerW, vh
}

func (m *SharedMediaModal) clamp() {
	ts := &m.tabs[m.tabIdx]
	n := len(ts.messages)
	if n == 0 {
		ts.cursor = 0
		ts.scroll = 0
		return
	}
	if ts.cursor >= n {
		ts.cursor = n - 1
	}
	if ts.cursor < 0 {
		ts.cursor = 0
	}
	_, _, vh := m.boxDims()
	if ts.cursor < ts.scroll {
		ts.scroll = ts.cursor
	}
	if ts.cursor >= ts.scroll+vh {
		ts.scroll = ts.cursor - vh + 1
	}
	if maxOff := max(0, n-vh); ts.scroll > maxOff {
		ts.scroll = maxOff
	}
	if ts.scroll < 0 {
		ts.scroll = 0
	}
}

func (m *SharedMediaModal) switchTab(idx int) SharedMediaResult {
	if idx < 0 {
		idx = len(sharedMediaTabs) - 1
	}
	if idx >= len(sharedMediaTabs) {
		idx = 0
	}
	m.tabIdx = idx
	ts := &m.tabs[idx]
	if !ts.loaded && !ts.loading {
		ts.loading = true
		return SharedMediaResult{Open: true, NeedLoad: true, Filter: sharedMediaTabs[idx], OffsetID: 0}
	}
	m.clamp()
	return SharedMediaResult{Open: true}
}

func (m *SharedMediaModal) maybeLoadMore() SharedMediaResult {
	ts := &m.tabs[m.tabIdx]
	if ts.loading || ts.nextOffsetID == 0 {
		return SharedMediaResult{Open: true}
	}
	if ts.cursor >= max(0, len(ts.messages)-3) {
		ts.loading = true
		return SharedMediaResult{Open: true, NeedLoad: true, Filter: sharedMediaTabs[m.tabIdx], OffsetID: ts.nextOffsetID}
	}
	return SharedMediaResult{Open: true}
}

func (m *SharedMediaModal) selectedMessage() (domain.Message, bool) {
	ts := &m.tabs[m.tabIdx]
	if ts.cursor < 0 || ts.cursor >= len(ts.messages) {
		return domain.Message{}, false
	}
	return ts.messages[ts.cursor], true
}

func firstMessageURL(msg domain.Message) string {
	for _, t := range MessageOpenTargets(msg) {
		if t.Kind == OpenTargetLink && t.URL != "" {
			return t.URL
		}
	}
	return ""
}

func (m *SharedMediaModal) Update(msg tea.KeyPressMsg) (*SharedMediaModal, SharedMediaResult) {
	_, _, vh := m.boxDims()
	k := keys.NormalizeKey(msg.String())
	switch k {
	case "esc", "q", "M":
		return m, SharedMediaResult{Open: false}
	case "tab", "l", "right":
		return m, m.switchTab(m.tabIdx + 1)
	case "shift+tab", "h", "left":
		return m, m.switchTab(m.tabIdx - 1)
	case "1", "2", "3", "4", "5":
		return m, m.switchTab(int(k[0] - '1'))
	case "j", "down", "ctrl+j":
		ts := &m.tabs[m.tabIdx]
		if ts.cursor+1 < len(ts.messages) {
			ts.cursor++
			m.clamp()
		}
		return m, m.maybeLoadMore()
	case "k", "up", "ctrl+k":
		ts := &m.tabs[m.tabIdx]
		if ts.cursor > 0 {
			ts.cursor--
			m.clamp()
		}
	case "ctrl+d", "pgdown":
		ts := &m.tabs[m.tabIdx]
		ts.cursor += max(1, vh/2)
		m.clamp()
		return m, m.maybeLoadMore()
	case "ctrl+u", "pgup":
		ts := &m.tabs[m.tabIdx]
		ts.cursor -= max(1, vh/2)
		m.clamp()
	case "g":
		m.tabs[m.tabIdx].cursor = 0
		m.clamp()
	case "G":
		ts := &m.tabs[m.tabIdx]
		ts.cursor = max(0, len(ts.messages)-1)
		m.clamp()
		return m, m.maybeLoadMore()
	case "o":
		if selected, ok := m.selectedMessage(); ok {
			if u := firstMessageURL(selected); u != "" {
				return m, SharedMediaResult{Open: true, OpenURL: u}
			}
		}
	case "enter":
		if selected, ok := m.selectedMessage(); ok {
			return m, SharedMediaResult{Open: false, JumpMsgID: selected.ID}
		}
	}
	return m, SharedMediaResult{Open: true}
}

func formatBytesShort(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	case n > 0:
		return fmt.Sprintf("%d B", n)
	default:
		return ""
	}
}

func formatDurShort(sec int) string {
	if sec <= 0 {
		return ""
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func sharedMediaSummary(filter domain.MediaFilter, msg domain.Message) string {
	caption := strings.Join(strings.Fields(msg.Text), " ")
	switch filter {
	case domain.MediaFilterPhotos:
		if caption != "" {
			return "🖼 " + caption
		}
		return "🖼 Photo"
	case domain.MediaFilterVideos:
		dur := ""
		if msg.Media != nil {
			dur = formatDurShort(msg.Media.Duration)
		}
		label := "🎬 Video"
		if dur != "" {
			label += " (" + dur + ")"
		}
		if caption != "" {
			return label + " · " + caption
		}
		return label
	case domain.MediaFilterFiles:
		name := "File"
		size := ""
		if msg.Document != nil {
			if msg.Document.FileName != "" {
				name = msg.Document.FileName
			}
			size = formatBytesShort(msg.Document.Size)
		} else if msg.Media != nil && msg.Media.FileName != "" {
			name = msg.Media.FileName
			size = formatBytesShort(msg.Media.Size)
		}
		if size != "" {
			return "📎 " + name + " (" + size + ")"
		}
		return "📎 " + name
	case domain.MediaFilterLinks:
		if u := firstMessageURL(msg); u != "" {
			return "🔗 " + u
		}
		return "🔗 " + caption
	case domain.MediaFilterVoice:
		dur := ""
		if msg.Media != nil {
			dur = formatDurShort(msg.Media.Duration)
		}
		if dur != "" {
			return "🎤 Voice (" + dur + ")"
		}
		return "🎤 Voice message"
	default:
		return caption
	}
}

func (m *SharedMediaModal) View() string {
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

	var tabParts []string
	activeTab := s.MenuSelected.Bold(true)
	for i, f := range sharedMediaTabs {
		lbl := " " + f.Label() + " "
		if i == m.tabIdx {
			tabParts = append(tabParts, activeTab.Render(lbl))
		} else {
			tabParts = append(tabParts, dim.Render(lbl))
		}
	}
	tabBar := strings.Join(tabParts, rowBg.Render(" "))
	if rem := innerW - lipgloss.Width(tabBar); rem > 0 {
		tabBar += rowBg.Width(rem).Render("")
	}
	divider := dim.Render(strings.Repeat("─", innerW))

	rows := []string{tabBar, divider}
	ts := &m.tabs[m.tabIdx]
	filter := sharedMediaTabs[m.tabIdx]

	switch {
	case len(ts.messages) == 0 && ts.loading:
		rows = append(rows, padRow("Loading "+strings.ToLower(filter.Label())+"…", dim, rowBg))
	case len(ts.messages) == 0 && ts.err != "":
		rows = append(rows, padRow(TruncateText(ts.err, contentW), dim, rowBg))
	case len(ts.messages) == 0:
		rows = append(rows, padRow("No "+strings.ToLower(filter.Label())+" shared in this chat", dim, rowBg))
	default:
		end := min(len(ts.messages), ts.scroll+vh)
		for i := ts.scroll; i < end; i++ {
			msg := ts.messages[i]
			meta := ""
			if !msg.Date.IsZero() {
				meta = msg.Date.Format("Jan 2")
			}
			if msg.SenderName != "" {
				meta = TruncateText(msg.SenderName, 14) + " · " + meta
			}
			metaW := lipgloss.Width(meta)
			if metaW > 0 {
				metaW += 2
			}
			summary := TruncateText(sharedMediaSummary(filter, msg), max(4, contentW-metaW))
			st, fill := rowBg, rowBg
			if i == ts.cursor {
				st, fill = selBg, selBg
			}
			if meta != "" {
				left := st.Render(" " + summary)
				gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(meta)-1)
				metaSt := dim
				if i == ts.cursor {
					metaSt = selBg
				}
				rows = append(rows, left+fill.Width(gap).Render("")+metaSt.Render(meta+" "))
			} else {
				rows = append(rows, padRow(summary, st, fill))
			}
		}
		if ts.loading {
			rows = append(rows, padRow("Loading more…", dim, rowBg))
		}
	}

	hints := [][2]string{{"tab/1-5", "tab"}}
	if len(ts.messages) > 0 {
		hints = append(hints, [2]string{"j/k", "move"}, [2]string{"enter", "jump"})
		if filter == domain.MediaFilterLinks {
			hints = append(hints, [2]string{"o", "open"})
		}
	}
	hints = append(hints, [2]string{"esc", "close"})
	hint := OverlayHint(hints, nil)

	title := "Shared media"
	if m.title != "" {
		title = "Shared · " + TruncateText(m.title, max(8, innerW-12))
	}
	content := strings.Join(rows, "\n")
	return RenderBox(content, title, "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(rows)+2)
}
