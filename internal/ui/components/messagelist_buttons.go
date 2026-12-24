package components

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

func botButtonLabel(btn domain.BotButton) string {
	switch btn.Kind {
	case domain.BotButtonURL:
		return btn.Text + " ↗"
	case domain.BotButtonCopy:
		return btn.Text + " ⎘"
	default:
		return btn.Text
	}
}

func botButtonChipText(btn domain.BotButton, maxW int) string {
	text := "[ " + botButtonLabel(btn) + " ]"
	if maxW > 0 && lipgloss.Width(text) > maxW {
		return TruncateText(text, maxW)
	}
	return text
}

// measureBotButtonsWidth returns the widest visual row width across rows,
// capped at maxW.
func measureBotButtonsWidth(rows []domain.BotButtonRow, maxW int) int {
	best := 0
	for _, row := range rows {
		rowW := 0
		for i, btn := range row.Buttons {
			cw := lipgloss.Width(botButtonChipText(btn, 0))
			if i > 0 {
				rowW++
			}
			rowW += cw
		}
		if rowW > best {
			best = rowW
		}
	}
	if maxW > 0 && best > maxW {
		return maxW
	}
	return best
}

// ButtonHit records the screen rectangle (local to MessageList.View) of one
// rendered actionable bot button chip.
type ButtonHit struct {
	Rect   Rect
	Target OpenTarget
}

type botButtonSpan struct {
	lineIdx int
	left    int
	width   int
	btn     domain.BotButton
}

func botButtonTarget(msgID int, btn domain.BotButton) (OpenTarget, bool) {
	switch btn.Kind {
	case domain.BotButtonCallback, domain.BotButtonURL, domain.BotButtonCopy, domain.BotButtonReply:
		btnCopy := btn
		if len(btn.Data) > 0 {
			btnCopy.Data = append([]byte(nil), btn.Data...)
		}
		return OpenTarget{
			Kind:   OpenTargetBotButton,
			Label:  botButtonLabel(btnCopy),
			URL:    btnCopy.URL,
			Button: &btnCopy,
			MsgID:  msgID,
		}, true
	default:
		return OpenTarget{}, false
	}
}

// layoutBotButtonLines lays out bot keyboard rows as styled inline button chips
// and records each chip's local (lineIdx, left, width) span. Each row packs
// chips side-by-side separated by one canvas cell, wrapping to a new line if
// adding the next chip exceeds maxW.
func layoutBotButtonLines(rows []domain.BotButtonRow, maxW int) ([]string, []botButtonSpan) {
	if len(rows) == 0 {
		return nil, nil
	}
	if maxW < 1 {
		maxW = 1
	}
	btnStyle := theme.NewStyle().
		Background(OverlayMenuBg()).
		Foreground(theme.T().AccentOnSurface).
		Inline(true)

	var out []string
	var spans []botButtonSpan
	for _, row := range rows {
		if len(row.Buttons) == 0 {
			continue
		}
		cur := ""
		curW := 0
		for _, btn := range row.Buttons {
			chipText := botButtonChipText(btn, maxW)
			chipW := lipgloss.Width(chipText)
			rendered := btnStyle.Render(chipText)
			if curW == 0 {
				spans = append(spans, botButtonSpan{lineIdx: len(out), left: 0, width: chipW, btn: btn})
				cur = rendered
				curW = chipW
				continue
			}
			if curW+1+chipW <= maxW {
				spans = append(spans, botButtonSpan{lineIdx: len(out), left: curW + 1, width: chipW, btn: btn})
				cur += theme.Pad(1) + rendered
				curW += 1 + chipW
				continue
			}
			out = append(out, cur)
			spans = append(spans, botButtonSpan{lineIdx: len(out), left: 0, width: chipW, btn: btn})
			cur = rendered
			curW = chipW
		}
		if curW > 0 {
			out = append(out, cur)
		}
	}
	return out, spans
}

// renderBotButtonLines lays out bot keyboard rows as styled inline button chips.
func renderBotButtonLines(rows []domain.BotButtonRow, maxW int) []string {
	lines, _ := layoutBotButtonLines(rows, maxW)
	return lines
}

// renderButtonDivider renders a subtle horizontal rule between message content
// and attached bot buttons.
func renderButtonDivider(width int) string {
	if width < 1 {
		width = 1
	}
	return theme.S().Separator.Render(strings.Repeat("─", width))
}
