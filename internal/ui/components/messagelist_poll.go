package components

import (
	"fmt"
	"strings"

	xansi "github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

const pollBarWidth = 10

func pollHasVoted(p *domain.Poll) bool {
	if p == nil {
		return false
	}
	for _, o := range p.Options {
		if o.Chosen {
			return true
		}
	}
	return false
}

func pollShowResults(p *domain.Poll) bool {
	return p != nil && (p.Closed || pollHasVoted(p))
}

func pollHeaderText(p *domain.Poll) string {
	kind := "📊 Poll"
	if p.Quiz {
		kind = "🧠 Quiz"
	}
	var tags []string
	if p.Closed {
		tags = append(tags, "closed")
	} else if p.MultipleChoice {
		tags = append(tags, "multiple")
	}
	if len(tags) > 0 {
		return kind + " · " + strings.Join(tags, ", ")
	}
	return kind
}

func pollFooterText(p *domain.Poll) string {
	votes := fmt.Sprintf("%d vote", p.TotalVoters)
	if p.TotalVoters != 1 {
		votes += "s"
	}
	if p.Closed {
		return votes + " · closed"
	}
	return votes + " · enter to vote"
}

func pollOptionMarker(p *domain.Poll, opt domain.PollOption) string {
	show := pollShowResults(p)
	if p.Quiz && show {
		if opt.Correct {
			return "✓"
		}
		if opt.Chosen {
			return "✗"
		}
	}
	if p.MultipleChoice {
		if opt.Chosen {
			return "☑"
		}
		return "☐"
	}
	if opt.Chosen {
		return "◉"
	}
	return "○"
}

func pollOptionPercent(p *domain.Poll, opt domain.PollOption) int {
	if p.TotalVoters <= 0 || opt.Voters <= 0 {
		return 0
	}
	pct := (opt.Voters*100 + p.TotalVoters/2) / p.TotalVoters
	if pct > 100 {
		return 100
	}
	return pct
}

func pollBar(pct int) string {
	filled := (pct*pollBarWidth + 50) / 100
	if filled < 0 {
		filled = 0
	}
	if filled > pollBarWidth {
		filled = pollBarWidth
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", pollBarWidth-filled)
}

func measurePollWidth(p *domain.Poll, maxW int) int {
	if p == nil {
		return 0
	}
	best := xansi.StringWidth(pollHeaderText(p))
	if w := xansi.StringWidth(p.Question); w > best {
		best = w
	}
	if w := xansi.StringWidth(pollFooterText(p)); w > best {
		best = w
	}
	show := pollShowResults(p)
	for _, opt := range p.Options {
		w := 2 + xansi.StringWidth(opt.Text)
		if show {
			w = max(w, 2+pollBarWidth+5)
		}
		if w > best {
			best = w
		}
	}
	if show && p.Solution != "" {
		if w := xansi.StringWidth("Note: " + p.Solution); w > best {
			best = w
		}
	}
	if best < 22 {
		best = 22
	}
	if maxW > 0 && best > maxW {
		return maxW
	}
	return best
}

// renderPollLines returns styled lines (each fitting within maxW cells) for a
// Telegram poll or quiz bubble. Strictly canvas-guard compliant.
func renderPollLines(p *domain.Poll, maxW int) []string {
	if p == nil {
		return nil
	}
	if maxW < 4 {
		maxW = 4
	}
	dim := theme.NewStyle().Foreground(theme.T().TextMuted).Inline(true)
	bold := theme.S().BodyBold.Inline(true)
	body := theme.S().Body.Inline(true)
	accent := theme.NewStyle().Foreground(theme.T().AccentOnSurface).Inline(true)
	correctStyle := theme.NewStyle().Foreground(theme.T().StatusOnline).Inline(true)
	wrongStyle := theme.NewStyle().Foreground(theme.T().UnreadReaction).Inline(true)

	var out []string
	out = append(out, dim.Render(TruncateText(pollHeaderText(p), maxW)))
	for _, ql := range strings.Split(xansi.Wrap(p.Question, maxW, ""), "\n") {
		out = append(out, bold.Render(ql))
	}

	show := pollShowResults(p)
	for _, opt := range p.Options {
		marker := pollOptionMarker(p, opt)
		markerStyle := dim
		if p.Quiz && show {
			if opt.Correct {
				markerStyle = correctStyle
			} else if opt.Chosen {
				markerStyle = wrongStyle
			}
		} else if opt.Chosen {
			markerStyle = accent
		}
		textW := max(1, maxW-2)
		optText := TruncateText(opt.Text, textW)
		optLine := markerStyle.Render(marker) + theme.Pad(1) + body.Render(optText)
		out = append(out, optLine)

		if show {
			pct := pollOptionPercent(p, opt)
			bar := pollBar(pct)
			barStyle := dim
			if opt.Chosen || (p.Quiz && opt.Correct) {
				barStyle = markerStyle
			}
			pctStr := fmt.Sprintf(" %d%%", pct)
			if maxW >= 2+pollBarWidth+len(pctStr) {
				out = append(out, theme.Pad(2)+barStyle.Render(bar)+dim.Render(pctStr))
			} else {
				out = append(out, theme.Pad(2)+dim.Render(fmt.Sprintf("%d%%", pct)))
			}
		}
	}

	if show && p.Solution != "" {
		for _, sl := range strings.Split(xansi.Wrap("Note: "+p.Solution, maxW, ""), "\n") {
			out = append(out, dim.Render(sl))
		}
	}
	out = append(out, dim.Render(TruncateText(pollFooterText(p), maxW)))
	return out
}
