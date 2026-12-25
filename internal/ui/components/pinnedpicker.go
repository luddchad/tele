package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// PinnedPickerResult reports the outcome of a key press handled by PinnedPicker.
type PinnedPickerResult struct {
	Open    bool
	JumpID  int // non-zero when the user pressed enter to jump to a pinned message
	JumpIdx int
}

// PinnedPicker is a centered overlay listing all pinned messages in the open
// chat, newest first.
type PinnedPicker struct {
	msgs   []domain.Message
	cursor int
	scroll int
	width  int
	height int
}

// NewPinnedPicker creates a PinnedPicker showing msgs.
func NewPinnedPicker(msgs []domain.Message, termW, termH int) *PinnedPicker {
	p := &PinnedPicker{
		msgs:   append([]domain.Message(nil), msgs...),
		width:  termW,
		height: termH,
	}
	return p
}

// SetMessages updates the picker's list while keeping the cursor in bounds.
func (p *PinnedPicker) SetMessages(msgs []domain.Message) {
	p.msgs = append([]domain.Message(nil), msgs...)
	if p.cursor >= len(p.msgs) {
		p.cursor = max(0, len(p.msgs)-1)
	}
	p.clampScroll()
}

// SetSize records the terminal dimensions for layout sizing.
func (p *PinnedPicker) SetSize(termW, termH int) {
	p.width = termW
	p.height = termH
	p.clampScroll()
}

func (p *PinnedPicker) maxVisibleRows() int {
	maxH := p.height*2/3 - 4
	if maxH < 3 {
		maxH = 3
	}
	if maxH > 16 {
		maxH = 16
	}
	return maxH
}

func (p *PinnedPicker) clampScroll() {
	vis := p.maxVisibleRows()
	if p.cursor < p.scroll {
		p.scroll = p.cursor
	}
	if p.cursor >= p.scroll+vis {
		p.scroll = p.cursor - vis + 1
	}
	if p.scroll < 0 {
		p.scroll = 0
	}
}

// Update handles navigation, selection, and closing keys.
func (p *PinnedPicker) Update(msg tea.KeyPressMsg) (*PinnedPicker, PinnedPickerResult) {
	switch keys.NormalizeKey(msg.String()) {
	case "esc", "q":
		return p, PinnedPickerResult{Open: false}
	case "j", "down", "ctrl+n":
		if p.cursor+1 < len(p.msgs) {
			p.cursor++
			p.clampScroll()
		}
	case "k", "up", "ctrl+p":
		if p.cursor > 0 {
			p.cursor--
			p.clampScroll()
		}
	case "enter":
		if p.cursor >= 0 && p.cursor < len(p.msgs) {
			return p, PinnedPickerResult{Open: false, JumpID: p.msgs[p.cursor].ID, JumpIdx: p.cursor}
		}
		return p, PinnedPickerResult{Open: false}
	}
	return p, PinnedPickerResult{Open: true}
}

func pinnedMessageSummary(msg domain.Message) string {
	text := strings.Join(strings.Fields(msg.Text), " ")
	if msg.Media != nil {
		label := "[" + msg.Media.Label() + "]"
		if text == "" {
			return label
		}
		return label + " " + text
	}
	if text == "" {
		return "(message)"
	}
	return text
}

// View renders the pinned-messages overlay box.
func (p *PinnedPicker) View() string {
	boxW := min(max(p.width*2/3, 44), 84)
	if boxW > p.width-2 && p.width > 4 {
		boxW = p.width - 2
	}
	innerW := max(20, boxW-2)
	vis := p.maxVisibleRows()
	s := theme.S()

	var lines []string
	if len(p.msgs) == 0 {
		empty := s.MentionStatus.Render(FixedWidthLine(" No pinned messages", innerW))
		lines = append(lines, empty)
	} else {
		end := min(p.scroll+vis, len(p.msgs))
		for i := p.scroll; i < end; i++ {
			m := p.msgs[i]
			sel := i == p.cursor
			rowStyle := s.PickerBg
			dimStyle := s.MentionDim
			if sel {
				rowStyle = s.PickerSelected
				dimStyle = s.MentionSelDim
			}
			head := fmt.Sprintf(" %d. ", i+1)
			meta := ""
			if m.SenderName != "" {
				meta += m.SenderName
			}
			if !m.Date.IsZero() {
				if meta != "" {
					meta += " · "
				}
				meta += FormatDateLabel(m.Date) + " " + m.Date.Format("15:04")
			}
			if meta != "" {
				meta += "  "
			}
			headW := lipgloss.Width(head)
			metaW := lipgloss.Width(meta)
			avail := innerW - headW - metaW - 1
			if avail < 6 {
				meta = ""
				metaW = 0
				avail = max(1, innerW-headW-1)
			}
			body := ansi.Truncate(pinnedMessageSummary(m), avail, "…")
			line := rowStyle.Render(head) + dimStyle.Render(meta) + rowStyle.Render(body)
			if rem := innerW - lipgloss.Width(line); rem > 0 {
				line += rowStyle.Width(rem).Render("")
			}
			lines = append(lines, line)
		}
	}

	title := fmt.Sprintf("Pinned messages (%d)", len(p.msgs))
	hint := OverlayHint([][2]string{{"↑/↓", "move"}, {"enter", "jump"}, {"esc", "close"}}, nil)
	content := strings.Join(lines, "\n")
	return RenderBox(content, title, "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(lines)+2)
}
