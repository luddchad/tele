package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// PollModalResult reports what the user did in PollModal.
type PollModalResult struct {
	Open    bool
	Submit  bool
	Retract bool
	Options [][]byte
}

// PollModal lets the user inspect a poll or quiz, toggle choices, vote, or
// retract a vote. Strictly canvas-guard compliant.
type PollModal struct {
	chatID   int64
	msgID    int
	poll     *domain.Poll
	cursor   int
	selected map[int]bool
	width    int
	height   int
}

func NewPollModal(chatID int64, msgID int, poll *domain.Poll, width, height int) *PollModal {
	sel := make(map[int]bool)
	if poll != nil {
		for i, o := range poll.Options {
			if o.Chosen {
				sel[i] = true
			}
		}
	}
	return &PollModal{
		chatID:   chatID,
		msgID:    msgID,
		poll:     poll,
		selected: sel,
		width:    width,
		height:   height,
	}
}

func (p *PollModal) ChatID() int64 { return p.chatID }
func (p *PollModal) MsgID() int    { return p.msgID }

func (p *PollModal) SetSize(w, h int) {
	p.width = w
	p.height = h
}

func (p *PollModal) SetPoll(poll *domain.Poll) {
	if poll == nil {
		return
	}
	p.poll = poll
	if p.cursor >= len(poll.Options) && len(poll.Options) > 0 {
		p.cursor = len(poll.Options) - 1
	}
	sel := make(map[int]bool)
	for i, o := range poll.Options {
		if o.Chosen {
			sel[i] = true
		}
	}
	p.selected = sel
}

func (p *PollModal) canVote() bool {
	return p.poll != nil && !p.poll.Closed && (!p.poll.Quiz || !pollHasVoted(p.poll))
}

func (p *PollModal) canRetract() bool {
	return p.poll != nil && !p.poll.Closed && !p.poll.Quiz && pollHasVoted(p.poll)
}

func (p *PollModal) Update(msg tea.KeyPressMsg) (*PollModal, PollModalResult) {
	k := keys.NormalizeKey(msg.String())
	if p.poll == nil {
		return p, PollModalResult{Open: false}
	}
	n := len(p.poll.Options)
	switch k {
	case "esc", "q":
		return p, PollModalResult{Open: false}
	case "j", "down", "ctrl+j":
		if n > 0 && p.cursor < n-1 {
			p.cursor++
		}
	case "k", "up", "ctrl+k":
		if p.cursor > 0 {
			p.cursor--
		}
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(k[0] - '1')
		if idx >= 0 && idx < n {
			p.cursor = idx
		}
	case "space", " ":
		if p.poll.MultipleChoice && p.canVote() && n > 0 {
			p.selected[p.cursor] = !p.selected[p.cursor]
		}
	case "r":
		if p.canRetract() {
			return p, PollModalResult{Open: false, Retract: true}
		}
	case "enter":
		if !p.canVote() || n == 0 {
			return p, PollModalResult{Open: false}
		}
		if p.poll.MultipleChoice {
			var opts [][]byte
			for i, o := range p.poll.Options {
				if p.selected[i] {
					opts = append(opts, append([]byte(nil), o.Option...))
				}
			}
			if len(opts) == 0 {
				return p, PollModalResult{Open: true}
			}
			return p, PollModalResult{Open: false, Submit: true, Options: opts}
		}
		opt := append([]byte(nil), p.poll.Options[p.cursor].Option...)
		return p, PollModalResult{Open: false, Submit: true, Options: [][]byte{opt}}
	}
	return p, PollModalResult{Open: true}
}

func (p *PollModal) View() string {
	boxW := min(64, max(32, p.width-6))
	innerW := boxW - 2
	s := theme.S()
	dim := s.MentionDim
	rowBg := s.PickerBg
	selBg := s.PickerSelected
	selDim := s.MentionSelDim

	var lines []string
	if p.poll != nil {
		qText := xansi.Wrap(p.poll.Question, max(8, innerW-2), "")
		for _, ql := range strings.Split(qText, "\n") {
			line := rowBg.Render(" " + ql)
			if rem := innerW - lipgloss.Width(line); rem > 0 {
				line += rowBg.Width(rem).Render("")
			}
			lines = append(lines, line)
		}
		lines = append(lines, rowBg.Width(innerW).Render(""))

		show := pollShowResults(p.poll)
		for i, opt := range p.poll.Options {
			rs := rowBg
			ds := dim
			if i == p.cursor {
				rs = selBg
				ds = selDim
			}
			chosen := opt.Chosen
			if p.poll.MultipleChoice && p.canVote() {
				chosen = p.selected[i]
			}
			tmp := opt
			tmp.Chosen = chosen
			marker := pollOptionMarker(p.poll, tmp)
			prefix := fmt.Sprintf(" %d. %s ", i+1, marker)
			suffix := ""
			if show {
				suffix = fmt.Sprintf(" %d%%", pollOptionPercent(p.poll, opt))
			}
			avail := max(4, innerW-lipgloss.Width(prefix)-lipgloss.Width(suffix)-1)
			body := TruncateText(opt.Text, avail)
			line := rs.Render(prefix+body) + ds.Render(suffix)
			if rem := innerW - lipgloss.Width(line); rem > 0 {
				line += rs.Width(rem).Render("")
			}
			lines = append(lines, line)
		}

		if show && p.poll.Solution != "" {
			lines = append(lines, rowBg.Width(innerW).Render(""))
			solText := xansi.Wrap("Note: "+p.poll.Solution, max(8, innerW-2), "")
			for _, sl := range strings.Split(solText, "\n") {
				line := dim.Render(" " + sl)
				if rem := innerW - lipgloss.Width(line); rem > 0 {
					line += rowBg.Width(rem).Render("")
				}
				lines = append(lines, line)
			}
		}
	}

	title := "Poll"
	if p.poll != nil && p.poll.Quiz {
		title = "Quiz"
	}
	if p.poll != nil {
		title = fmt.Sprintf("%s (%d votes)", title, p.poll.TotalVoters)
	}
	hints := [][2]string{{"↑/↓", "move"}}
	if p.poll != nil && p.poll.MultipleChoice && p.canVote() {
		hints = append(hints, [2]string{"space", "toggle"})
	}
	if p.canVote() {
		hints = append(hints, [2]string{"enter", "vote"})
	}
	if p.canRetract() {
		hints = append(hints, [2]string{"r", "retract"})
	}
	hints = append(hints, [2]string{"esc", "close"})
	hint := OverlayHint(hints, nil)

	content := strings.Join(lines, "\n")
	return RenderBox(content, title, "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(lines)+2)
}
