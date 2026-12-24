package components

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// FixedWidthLine truncates (with an ellipsis) or right-pads text to exactly
// width cells, using the wide-character-aware measure (ansi's "Wc" variants,
// which count an emoji or an East Asian character as the two cells a terminal
// actually draws it as). A sticker set's title is arbitrary text a client
// does not control — some run well past a fixed pane width, and some carry an
// emoji — and the ordinary lipgloss.Width a plain label would use elsewhere
// undercounts both, which breaks every row after it that assumes a fixed cell
// count (the picker bled past its own border this way, #sticker-picker).
// Exported: the caller composing the preview pane's image/info lines (outside
// this package, since that needs the terminal graphics pipeline) needs it too.
func FixedWidthLine(text string, width int) string {
	t := ansi.TruncateWc(text, width, "…")
	return t + theme.PadTo(ansi.StringWidthWc(t), width)
}

// StickerGroup is one entry of the picker's left pane: the synthetic "Recent"
// and "Favorites" groups (Info zero, Stickers already loaded by the caller),
// or an installed sticker set (Info set, Stickers fetched lazily on first
// focus, tracked by Loaded).
type StickerGroup struct {
	Label    string
	Info     domain.StickerSetInfo
	Stickers []domain.Sticker
	Loaded   bool
}

// StickerGroupFocusedMsg is emitted when the left pane's cursor lands on a
// group whose stickers have not been loaded yet, so the caller can fetch them
// (messages.getStickerSet) and hand them back via SetGroupStickers.
type StickerGroupFocusedMsg struct{ Index int }

// StickerPickedMsg is emitted when Enter confirms the sticker on preview.
// It carries only the sticker's id: the id is all a client ever holds of it
// (its Telegram address is stripped from everything that reaches a client,
// #209), and the owner resolves the rest when asked to send it.
type StickerPickedMsg struct{ DocumentID int64 }

// CloseStickerPickerMsg is emitted on Esc.
type CloseStickerPickerMsg struct{}

type stickerPickerPane int

const (
	stickerPaneSets stickerPickerPane = iota
	stickerPanePreview
)

// StickerGridCols and StickerGridRows size the preview pane's grid: this many
// stickers are shown at once (StickerGridCols*StickerGridRows), paged as the
// cursor crosses a page boundary. Exported so the caller rendering the actual
// cells (it needs the terminal graphics pipeline, which this package does not
// have access to) can lay them out to match.
const (
	StickerGridCols = 4
	StickerGridRows = 3
)

// stickerPerPage is one page's sticker count.
const stickerPerPage = StickerGridCols * StickerGridRows

// StickerPicker is the sticker browsing overlay: a left list of sticker sets
// (plus the synthetic Recent/Favorites groups) and a right pane that shows a
// page of the selected group's stickers as a grid, the way Telegram's own
// picker does. Rendering each cell's image is the caller's job (it needs the
// terminal graphics pipeline, which this package does not have access to);
// this type only tracks which sticker is current and renders the text-only
// parts (the left list, the hint bar).
type StickerPicker struct {
	groups     []StickerGroup
	groupIdx   int
	stickerIdx int
	pane       stickerPickerPane
}

// NewStickerPicker starts the picker on groups (Recent/Favorites first, then
// installed sets), focus on the left pane's first group.
func NewStickerPicker(groups []StickerGroup) *StickerPicker {
	return &StickerPicker{groups: groups}
}

// SetGroupStickers records a set's stickers once an async fetch answers; a
// no-op if index no longer names a group (the picker closed, or the list
// changed underneath it).
func (p *StickerPicker) SetGroupStickers(index int, stickers []domain.Sticker) {
	if index < 0 || index >= len(p.groups) {
		return
	}
	p.groups[index].Stickers = stickers
	p.groups[index].Loaded = true
}

// ActiveGroup answers the group the left pane's cursor is on, if any.
func (p *StickerPicker) ActiveGroup() (StickerGroup, bool) {
	return p.Group(p.groupIdx)
}

// Group answers the group at index, for a caller that needs its StickerSetInfo
// to fetch its stickers (e.g. on StickerGroupFocusedMsg).
func (p *StickerPicker) Group(index int) (StickerGroup, bool) {
	if index < 0 || index >= len(p.groups) {
		return StickerGroup{}, false
	}
	return p.groups[index], true
}

// Selected answers the sticker the preview is on, if any.
func (p *StickerPicker) Selected() (domain.Sticker, bool) {
	g, ok := p.ActiveGroup()
	if !ok || p.stickerIdx < 0 || p.stickerIdx >= len(g.Stickers) {
		return domain.Sticker{}, false
	}
	return g.Stickers[p.stickerIdx], true
}

// SelectedIndex answers which sticker of the active group the preview is on,
// and how many the group holds — for a caller that wants to show "i/n".
func (p *StickerPicker) SelectedIndex() (i, n int) {
	g, _ := p.ActiveGroup()
	return p.stickerIdx, len(g.Stickers)
}

// VisibleRange answers [start, end) into the active group's Stickers: the
// current page of up to stickerPerPage stickers, always containing the
// selected one. end is clamped to the group's length, so the last page may
// hold fewer than a full grid.
func (p *StickerPicker) VisibleRange() (start, end int) {
	g, ok := p.ActiveGroup()
	if !ok || len(g.Stickers) == 0 {
		return 0, 0
	}
	start = (p.stickerIdx / stickerPerPage) * stickerPerPage
	end = start + stickerPerPage
	if end > len(g.Stickers) {
		end = len(g.Stickers)
	}
	return start, end
}

func (p *StickerPicker) Update(msg tea.Msg) (*StickerPicker, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	switch keys.NormalizeKey(kp.String()) {
	case "esc":
		return nil, func() tea.Msg { return CloseStickerPickerMsg{} }
	case "tab":
		if p.pane == stickerPaneSets {
			p.pane = stickerPanePreview
		} else {
			p.pane = stickerPaneSets
		}
		return p, nil
	case "enter":
		if p.pane == stickerPanePreview {
			if s, ok := p.Selected(); ok {
				return nil, func() tea.Msg { return StickerPickedMsg{DocumentID: s.Document.ID} }
			}
			return p, nil
		}
		p.pane = stickerPanePreview
		return p, nil
	}
	if p.pane == stickerPaneSets {
		return p.updateSetsPane(kp)
	}
	return p.updatePreviewPane(kp)
}

func (p *StickerPicker) updateSetsPane(kp tea.KeyPressMsg) (*StickerPicker, tea.Cmd) {
	prev := p.groupIdx
	switch keys.NormalizeKey(kp.String()) {
	case "j", "down":
		if p.groupIdx < len(p.groups)-1 {
			p.groupIdx++
		}
	case "k", "up":
		if p.groupIdx > 0 {
			p.groupIdx--
		}
	}
	if p.groupIdx == prev {
		return p, nil
	}
	p.stickerIdx = 0
	if g, ok := p.ActiveGroup(); ok && !g.Loaded {
		idx := p.groupIdx
		return p, func() tea.Msg { return StickerGroupFocusedMsg{Index: idx} }
	}
	return p, nil
}

// updatePreviewPane moves the cursor across the grid: left/right by one
// sticker, up/down by one grid row (StickerGridCols stickers). Crossing a
// page boundary pages the grid, since VisibleRange always recomputes from
// stickerIdx.
func (p *StickerPicker) updatePreviewPane(kp tea.KeyPressMsg) (*StickerPicker, tea.Cmd) {
	g, ok := p.ActiveGroup()
	if !ok || len(g.Stickers) == 0 {
		return p, nil
	}
	last := len(g.Stickers) - 1
	switch keys.NormalizeKey(kp.String()) {
	case "l", "right":
		if p.stickerIdx < last {
			p.stickerIdx++
		}
	case "h", "left":
		if p.stickerIdx > 0 {
			p.stickerIdx--
		}
	case "j", "down":
		if next := p.stickerIdx + StickerGridCols; next <= last {
			p.stickerIdx = next
		} else {
			p.stickerIdx = last
		}
	case "k", "up":
		if prev := p.stickerIdx - StickerGridCols; prev >= 0 {
			p.stickerIdx = prev
		} else {
			p.stickerIdx = 0
		}
	}
	return p, nil
}

// StickerSetsPaneW is the left pane's fixed width, in cells.
const StickerSetsPaneW = 22

// StickerPickerRows is the picker's fixed content height, in cells: the left
// pane always fills it, and the right pane's preview is centered within it.
const StickerPickerRows = 14

// LeftPaneLines renders the left pane (sticker sets, plus Recent/Favorites):
// exactly StickerPickerRows lines, each exactly StickerSetsPaneW cells wide.
func (p *StickerPicker) LeftPaneLines() []string {
	rows := make([]string, 0, StickerPickerRows)
	for i, g := range p.groups {
		if i >= StickerPickerRows {
			break
		}
		label := g.Label
		if g.Loaded {
			label += " (" + strconv.Itoa(len(g.Stickers)) + ")"
		} else {
			label += " …"
		}
		padded := FixedWidthLine(" "+label, StickerSetsPaneW)
		if i == p.groupIdx && p.pane == stickerPaneSets {
			rows = append(rows, theme.S().PickerSelected.Render(padded))
		} else {
			rows = append(rows, theme.S().PickerBg.Render(padded))
		}
	}
	for len(rows) < StickerPickerRows {
		rows = append(rows, theme.S().PickerBg.Render(theme.Pad(StickerSetsPaneW)))
	}
	return rows
}

// Hint renders the picker's bottom-border hint bar.
func (p *StickerPicker) Hint() string {
	return OverlayHint([][2]string{
		{"tab", "switch pane"},
		{"hjkl", DescribeShort(keys.ContextContextMenu, keys.ActionDown)},
		{"enter", "send"},
		{"esc", DescribeShort(keys.ContextContextMenu, keys.ActionCancel)},
	}, OverlayMenuBg())
}

// textPreviewCellW is one grid cell's width in the text-only fallback.
const textPreviewCellW = 5

// View renders the picker as plain text, the preview pane's grid cells each
// holding an emoji glyph rather than an image: the fallback for when the
// caller has no graphics pipeline to hand rendered cells from (block-art
// mode).
func (p *StickerPicker) View() string {
	left := strings.Join(p.LeftPaneLines(), "\n")
	right := p.textPreviewLines()
	content := lipgloss.JoinHorizontal(lipgloss.Top, left, theme.S().PickerBg.Render(" "), right)

	previewW := StickerGridCols * textPreviewCellW
	innerW := StickerSetsPaneW + 1 + previewW
	outerW := innerW + 2
	outerH := StickerPickerRows + 2
	box := RenderBox(content, "Stickers", "", p.Hint(), "", lipgloss.RoundedBorder(), nil, outerW, outerH)

	lines := strings.Split(box, "\n")
	for i, l := range lines {
		lines[i] = theme.S().PickerBg.Render(l)
	}
	return strings.Join(lines, "\n")
}

func (p *StickerPicker) textPreviewLines() string {
	previewW := StickerGridCols * textPreviewCellW
	g, ok := p.ActiveGroup()
	lines := make([]string, 0, StickerPickerRows)
	switch {
	case !ok || (!g.Loaded && len(g.Stickers) == 0):
		lines = append(lines, theme.S().PickerBg.Render(FixedWidthLine(" loading…", previewW)))
	case g.Loaded && len(g.Stickers) == 0:
		lines = append(lines, theme.S().PickerBg.Render(FixedWidthLine(" no stickers in this set", previewW)))
	default:
		start, end := p.VisibleRange()
		for r := 0; r < StickerGridRows; r++ {
			var cells []string
			for c := 0; c < StickerGridCols; c++ {
				idx := start + r*StickerGridCols + c
				cell := theme.Pad(textPreviewCellW)
				if idx < end {
					emoji := g.Stickers[idx].Emoji
					if emoji == "" {
						emoji = "?"
					}
					text := FixedWidthLine(" "+emoji, textPreviewCellW)
					if idx == p.stickerIdx {
						cell = theme.S().PickerSelected.Render(text)
					} else {
						cell = theme.S().PickerBg.Render(text)
					}
				} else {
					cell = theme.S().PickerBg.Render(cell)
				}
				cells = append(cells, cell)
			}
			lines = append(lines, strings.Join(cells, ""))
		}
		i, n := p.SelectedIndex()
		lines = append(lines, theme.S().PickerBg.Render(FixedWidthLine(" "+strconv.Itoa(i+1)+"/"+strconv.Itoa(n), previewW)))
	}
	for len(lines) < StickerPickerRows {
		lines = append(lines, theme.S().PickerBg.Render(theme.Pad(previewW)))
	}
	return strings.Join(lines, "\n")
}
