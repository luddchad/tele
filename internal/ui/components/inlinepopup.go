package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// InlineResultSelectedMsg is emitted when the user presses Enter on an inline
// bot result.
type InlineResultSelectedMsg struct {
	QueryID int64
	Result  domain.InlineBotResult
}

// InlineLoadMoreMsg is emitted when the cursor nears the end of a paginated
// result list and the bot provided a NextOffset token.
type InlineLoadMoreMsg struct {
	BotUsername string
	Query       string
	Offset      string
}

// CloseInlinePopupMsg is emitted when the user dismisses the inline popup.
type CloseInlinePopupMsg struct{}

const (
	InlinePopupMaxRows = 8

	InlineGridMaxCols  = 4
	InlineGridRows     = 2
	InlineMaxGridCells = InlineGridMaxCols * InlineGridRows

	InlineCellCols    = 14
	InlineCellImgRows = 5
	InlineCellRows    = InlineCellImgRows + 1

	InlinePreviewCols = 18
	InlinePreviewRows = 8
)

// InlinePopup is a scrollable overlay listing results returned by an inline
// Telegram bot (e.g. @gif, @pic, @wiki) anchored above the composer. Gallery
// bots render as a 2-row visual thumbnail grid; text bots render as a list.
type InlinePopup struct {
	botUsername string
	query       string
	queryID     int64
	gallery     bool
	gridCols    int
	results     []domain.InlineBotResult
	nextOffset  string
	switchPM    string
	cursor      int
	offset      int
	loading     bool
	loadingMore bool
	errText     string
}

func NewInlinePopup(botUsername, query string) *InlinePopup {
	return &InlinePopup{
		botUsername: botUsername,
		query:       query,
		gridCols:    InlineGridMaxCols,
		loading:     true,
	}
}

func (p *InlinePopup) BotUsername() string { return p.botUsername }
func (p *InlinePopup) Query() string       { return p.query }
func (p *InlinePopup) QueryID() int64      { return p.queryID }
func (p *InlinePopup) Loading() bool       { return p.loading }
func (p *InlinePopup) HasSelection() bool  { return p.cursor >= 0 && p.cursor < len(p.results) }

func (p *InlinePopup) Selected() (domain.InlineBotResult, bool) {
	if !p.HasSelection() {
		return domain.InlineBotResult{}, false
	}
	return p.results[p.cursor], true
}

func (p *InlinePopup) SelectedIndex() (int, bool) {
	if !p.HasSelection() {
		return -1, false
	}
	return p.cursor, true
}

func (p *InlinePopup) Result(idx int) (domain.InlineBotResult, bool) {
	if idx < 0 || idx >= len(p.results) {
		return domain.InlineBotResult{}, false
	}
	return p.results[idx], true
}

func (p *InlinePopup) GridCols() int {
	if p.gridCols < 2 {
		return 2
	}
	if p.gridCols > InlineGridMaxCols {
		return InlineGridMaxCols
	}
	return p.gridCols
}

func (p *InlinePopup) SetGridCols(cols int) {
	if cols < 2 {
		cols = 2
	}
	if cols > InlineGridMaxCols {
		cols = InlineGridMaxCols
	}
	p.gridCols = cols
	if p.IsGallery() {
		p.clampScroll()
	}
}

// IsGallery reports whether the current results should render as a visual
// thumbnail grid (true for @gif/@pic/@vid/@sticker and any bot whose results
// are predominantly visual thumbnails).
func (p *InlinePopup) IsGallery() bool {
	if p.loading || len(p.results) == 0 {
		return false
	}
	if p.gallery {
		return true
	}
	visual := 0
	for _, r := range p.results {
		if !r.HasThumb {
			continue
		}
		switch strings.ToLower(r.Type) {
		case "gif", "mpeg4_gif", "photo", "sticker", "video":
			visual++
		}
	}
	return visual*2 >= len(p.results)
}

func (p *InlinePopup) VisibleRange() (start, end int) {
	if len(p.results) == 0 {
		return 0, 0
	}
	if p.IsGallery() {
		perPage := p.GridCols() * InlineGridRows
		start = p.offset
		if start >= len(p.results) {
			start = 0
		}
		end = start + perPage
		if end > len(p.results) {
			end = len(p.results)
		}
		return start, end
	}
	start = p.offset
	end = start + InlinePopupMaxRows
	if end > len(p.results) {
		end = len(p.results)
	}
	return start, end
}

func (p *InlinePopup) SetLoading(botUsername, query string) {
	p.botUsername = botUsername
	p.query = query
	p.loading = true
	p.loadingMore = false
	p.errText = ""
}

func (p *InlinePopup) SetError(errText string) {
	p.loading = false
	p.loadingMore = false
	p.errText = errText
	p.results = nil
	p.nextOffset = ""
	p.cursor = 0
	p.offset = 0
}

func (p *InlinePopup) SetResults(res domain.InlineBotResults) {
	if res.BotUsername != "" {
		p.botUsername = res.BotUsername
	}
	p.queryID = res.QueryID
	p.gallery = res.Gallery
	p.results = res.Results
	p.nextOffset = res.NextOffset
	p.switchPM = res.SwitchPMText
	p.loading = false
	p.loadingMore = false
	p.errText = ""
	p.cursor = 0
	p.offset = 0
}

func (p *InlinePopup) AppendResults(res domain.InlineBotResults) {
	if res.QueryID != 0 {
		p.queryID = res.QueryID
	}
	if res.Gallery {
		p.gallery = true
	}
	p.results = append(p.results, res.Results...)
	p.nextOffset = res.NextOffset
	p.loadingMore = false
	p.errText = ""
}

func (p *InlinePopup) clampScroll() {
	if p.IsGallery() {
		cols := p.GridCols()
		perPage := cols * InlineGridRows
		if p.offset%cols != 0 {
			p.offset = (p.offset / cols) * cols
		}
		if p.cursor < p.offset {
			p.offset = (p.cursor / cols) * cols
		}
		if p.cursor >= p.offset+perPage {
			rowEnd := (p.cursor / cols) * cols
			p.offset = rowEnd - (InlineGridRows-1)*cols
		}
		if p.offset < 0 {
			p.offset = 0
		}
		return
	}
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+InlinePopupMaxRows {
		p.offset = p.cursor - InlinePopupMaxRows + 1
	}
	if p.offset < 0 {
		p.offset = 0
	}
}

func (p *InlinePopup) maybeLoadMore() tea.Cmd {
	if p.nextOffset == "" || p.loadingMore || p.loading || len(p.results) == 0 {
		return nil
	}
	threshold := 2
	if p.IsGallery() {
		threshold = p.GridCols()
	}
	if p.cursor >= len(p.results)-threshold {
		p.loadingMore = true
		bot, q, off := p.botUsername, p.query, p.nextOffset
		return func() tea.Msg {
			return InlineLoadMoreMsg{BotUsername: bot, Query: q, Offset: off}
		}
	}
	return nil
}

func (p *InlinePopup) Update(msg tea.Msg) (*InlinePopup, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	k := keys.NormalizeKey(kp.String())
	if k == "esc" {
		return p, func() tea.Msg { return CloseInlinePopupMsg{} }
	}
	if k == "enter" {
		if p.HasSelection() {
			qid := p.queryID
			res := p.results[p.cursor]
			return p, func() tea.Msg {
				return InlineResultSelectedMsg{QueryID: qid, Result: res}
			}
		}
		return p, nil
	}

	if p.IsGallery() {
		cols := p.GridCols()
		perPage := cols * InlineGridRows
		switch k {
		case "left", "ctrl+h":
			if p.cursor > 0 {
				p.cursor--
				p.clampScroll()
			}
		case "right", "ctrl+l":
			if p.cursor < len(p.results)-1 {
				p.cursor++
				p.clampScroll()
				return p, p.maybeLoadMore()
			}
		case "up", "ctrl+k", "ctrl+p":
			if p.cursor-cols >= 0 {
				p.cursor -= cols
				p.clampScroll()
			} else if p.cursor > 0 {
				p.cursor = 0
				p.clampScroll()
			}
		case "down", "ctrl+j", "ctrl+n":
			if p.cursor+cols < len(p.results) {
				p.cursor += cols
				p.clampScroll()
				return p, p.maybeLoadMore()
			} else if p.cursor < len(p.results)-1 {
				p.cursor = len(p.results) - 1
				p.clampScroll()
				return p, p.maybeLoadMore()
			}
		case "pgup":
			if len(p.results) > 0 {
				p.cursor -= perPage
				if p.cursor < 0 {
					p.cursor = 0
				}
				p.clampScroll()
			}
		case "pgdown":
			if len(p.results) > 0 {
				p.cursor += perPage
				if p.cursor >= len(p.results) {
					p.cursor = len(p.results) - 1
				}
				p.clampScroll()
				return p, p.maybeLoadMore()
			}
		}
		return p, nil
	}

	switch k {
	case "up", "ctrl+k", "ctrl+p":
		if p.cursor > 0 {
			p.cursor--
			p.clampScroll()
		}
	case "down", "ctrl+j", "ctrl+n":
		if p.cursor < len(p.results)-1 {
			p.cursor++
			p.clampScroll()
			return p, p.maybeLoadMore()
		}
	case "pgup":
		if len(p.results) > 0 {
			p.cursor -= InlinePopupMaxRows
			if p.cursor < 0 {
				p.cursor = 0
			}
			p.clampScroll()
		}
	case "pgdown":
		if len(p.results) > 0 {
			p.cursor += InlinePopupMaxRows
			if p.cursor >= len(p.results) {
				p.cursor = len(p.results) - 1
			}
			p.clampScroll()
			return p, p.maybeLoadMore()
		}
	}
	return p, nil
}

func (p *InlinePopup) Title() string {
	name := "@" + p.botUsername
	if p.loading {
		return name + " · loading…"
	}
	if p.errText != "" {
		return name + " · error"
	}
	if len(p.results) == 0 {
		return name + " · 0 results"
	}
	if p.loadingMore {
		return fmt.Sprintf("%s · %d+ results…", name, len(p.results))
	}
	if p.IsGallery() {
		return fmt.Sprintf("%s · %d/%d", name, p.cursor+1, len(p.results))
	}
	return fmt.Sprintf("%s · %d results", name, len(p.results))
}

func (p *InlinePopup) Hint() string {
	if p.IsGallery() {
		return "←/→/↑/↓ pick · enter send · esc close"
	}
	return "↑/↓ select · enter send · esc close"
}

func InlineCellFooter(idx int, r domain.InlineBotResult, selected bool, width int) string {
	marker := " "
	if selected {
		marker = "▶"
	}
	label := fmt.Sprintf("%s#%d", marker, idx+1)
	switch strings.ToLower(r.Type) {
	case "gif", "mpeg4_gif":
		label += " · GIF"
	case "video":
		label += " · VID"
	case "photo":
		label += " · PIC"
	case "sticker":
		label += " · STK"
	}
	line := FixedWidthLine(label, width)
	if selected {
		return theme.S().PickerSelected.Render(line)
	}
	return theme.S().PickerBg.Render(line)
}

func inlineTypeIcon(t string) string {
	switch strings.ToLower(t) {
	case "gif", "mpeg4_gif":
		return "🎬"
	case "photo":
		return "🖼"
	case "video":
		return "🎥"
	case "audio", "voice":
		return "🎵"
	case "sticker":
		return "🎨"
	case "article", "document", "file":
		return "📄"
	case "venue", "location":
		return "📍"
	default:
		return "⚡"
	}
}

func inlineResultTitle(r domain.InlineBotResult) string {
	if s := strings.TrimSpace(r.Title); s != "" {
		return cleanOneLine(s)
	}
	if r.Width > 0 && r.Height > 0 {
		switch strings.ToLower(r.Type) {
		case "gif", "mpeg4_gif":
			return fmt.Sprintf("[GIF %d×%d]", r.Width, r.Height)
		case "photo":
			return fmt.Sprintf("[Photo %d×%d]", r.Width, r.Height)
		case "video":
			return fmt.Sprintf("[Video %d×%d]", r.Width, r.Height)
		}
	}
	if s := strings.TrimSpace(r.Description); s != "" {
		return cleanOneLine(s)
	}
	if r.Type != "" {
		return "[" + r.Type + "] " + r.ID
	}
	return r.ID
}

func cleanOneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// LeftPaneLines renders exactly InlinePopupMaxRows fixed-width styled lines.
func (p *InlinePopup) LeftPaneLines(width int) []string {
	if width < 10 {
		width = 10
	}
	bg := theme.S().PickerBg
	sel := theme.S().PickerSelected
	dim := theme.S().MentionStatus
	out := make([]string, 0, InlinePopupMaxRows)

	statusLine := func(txt string) {
		out = append(out, dim.Render(FixedWidthLine(" "+txt, width)))
	}

	switch {
	case p.loading && len(p.results) == 0:
		statusLine("loading results…")
	case p.errText != "":
		statusLine(xansi.Truncate(p.errText, max(width-2, 4), "…"))
	case len(p.results) == 0:
		if p.switchPM != "" {
			statusLine(xansi.Truncate(p.switchPM+" (open @"+p.botUsername+")", max(width-2, 4), "…"))
		} else {
			statusLine("no results")
		}
	default:
		end := p.offset + InlinePopupMaxRows
		if end > len(p.results) {
			end = len(p.results)
		}
		for i := p.offset; i < end; i++ {
			r := p.results[i]
			icon := inlineTypeIcon(r.Type)
			title := inlineResultTitle(r)
			desc := cleanOneLine(r.Description)
			line := " " + icon + " " + title
			if desc != "" && desc != title && xansi.StringWidth(line)+3 < width {
				line += " · " + desc
			}
			line = FixedWidthLine(line, width)
			if i == p.cursor {
				out = append(out, sel.Render(line))
			} else {
				out = append(out, bg.Render(line))
			}
		}
	}

	blank := bg.Render(theme.Pad(width))
	for len(out) < InlinePopupMaxRows {
		out = append(out, blank)
	}
	return out[:InlinePopupMaxRows]
}
