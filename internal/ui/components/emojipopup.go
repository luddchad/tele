package components

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// EmojiSelectedMsg is emitted when the user picks an emoji from the popup.
type EmojiSelectedMsg struct{ Emoji string }

// CloseEmojiPopupMsg is emitted when the popup is dismissed without a pick.
type CloseEmojiPopupMsg struct{}

const (
	emojiPopupMaxRows    = 6
	emojiPopupMinWidth   = 16
	emojiPopupMaxResults = 30
)

// EmojiCandidate is one autocomplete entry rendered by EmojiPopup.
type EmojiCandidate struct {
	Emoji   string
	Keyword string
}

// normalizeEmojiKey lowercases s, converts '_' and '-' into spaces, and
// collapses repeated whitespace so :thumbs_up: matches "thumbs up".
func normalizeEmojiKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "-", " ")
	return strings.Join(strings.Fields(s), " ")
}

// MatchExactEmoji returns the top emoji whose keyword matches query exactly
// (either normalized with spaces or spaceless, so :thumbsup: and :thumbs_up:
// both match "thumbs up").
func MatchExactEmoji(keywords []domain.EmojiKeyword, query string) (string, bool) {
	normQ := normalizeEmojiKey(query)
	if normQ == "" {
		return "", false
	}
	flatQ := strings.ReplaceAll(normQ, " ", "")

	for _, kw := range keywords {
		if len(kw.Emoticons) == 0 {
			continue
		}
		if normalizeEmojiKey(kw.Keyword) == normQ {
			return kw.Emoticons[0], true
		}
	}
	for _, kw := range keywords {
		if len(kw.Emoticons) == 0 {
			continue
		}
		if strings.ReplaceAll(normalizeEmojiKey(kw.Keyword), " ", "") == flatQ {
			return kw.Emoticons[0], true
		}
	}
	return "", false
}

// EmojiPopup is a keyboard-driven autocomplete overlay for composer :emoji:
// shortcodes backed by Telegram's official emoji keyword dictionary.
type EmojiPopup struct {
	all      []domain.EmojiKeyword
	filtered []EmojiCandidate
	cursor   int
	offset   int
	loading  bool
}

func NewEmojiPopup() *EmojiPopup { return &EmojiPopup{} }

func (p *EmojiPopup) SetLoading(v bool)                 { p.loading = v }
func (p *EmojiPopup) SetKeywords(all []domain.EmojiKeyword) { p.all = all }
func (p *EmojiPopup) Filtered() []EmojiCandidate        { return p.filtered }
func (p *EmojiPopup) Empty() bool                       { return len(p.filtered) == 0 }

func (p *EmojiPopup) clampScroll() {
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+emojiPopupMaxRows {
		p.offset = p.cursor - emojiPopupMaxRows + 1
	}
}

type rankedEmoji struct {
	cand EmojiCandidate
	rank int // 0 exact, 1 prefix, 2 substring
	klen int
	ord  int
}

// Filter ranks matching emojis by exact match, prefix, then substring,
// deduplicating by emoji while keeping the best-matching keyword label.
func (p *EmojiPopup) Filter(query string) {
	normQ := normalizeEmojiKey(query)
	flatQ := strings.ReplaceAll(normQ, " ", "")
	if normQ == "" {
		p.filtered = nil
		p.cursor = 0
		p.offset = 0
		return
	}

	best := make(map[string]rankedEmoji)
	ord := 0
	for _, kw := range p.all {
		if len(kw.Emoticons) == 0 {
			continue
		}
		normK := normalizeEmojiKey(kw.Keyword)
		flatK := strings.ReplaceAll(normK, " ", "")
		rank := -1
		switch {
		case normK == normQ || flatK == flatQ:
			rank = 0
		case strings.HasPrefix(normK, normQ) || strings.HasPrefix(flatK, flatQ):
			rank = 1
		case strings.Contains(normK, normQ) || strings.Contains(flatK, flatQ):
			rank = 2
		}
		if rank < 0 {
			continue
		}
		klen := len(normK)
		for _, em := range kw.Emoticons {
			if em == "" {
				continue
			}
			cur, exists := best[em]
			if !exists || rank < cur.rank || (rank == cur.rank && klen < cur.klen) {
				label := ":" + strings.ReplaceAll(normK, " ", "_") + ":"
				best[em] = rankedEmoji{
					cand: EmojiCandidate{Emoji: em, Keyword: label},
					rank: rank,
					klen: klen,
					ord:  ord,
				}
			}
			ord++
		}
	}

	ranked := make([]rankedEmoji, 0, len(best))
	for _, r := range best {
		ranked = append(ranked, r)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].rank != ranked[j].rank {
			return ranked[i].rank < ranked[j].rank
		}
		if ranked[i].klen != ranked[j].klen {
			return ranked[i].klen < ranked[j].klen
		}
		return ranked[i].ord < ranked[j].ord
	})
	if len(ranked) > emojiPopupMaxResults {
		ranked = ranked[:emojiPopupMaxResults]
	}

	out := make([]EmojiCandidate, len(ranked))
	for i, r := range ranked {
		out[i] = r.cand
	}
	p.filtered = out
	p.cursor = 0
	p.offset = 0
}

func (p *EmojiPopup) Update(msg tea.Msg) (*EmojiPopup, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	switch keys.NormalizeKey(kp.String()) {
	case "esc":
		return p, func() tea.Msg { return CloseEmojiPopupMsg{} }
	case "k", "up", "ctrl+k":
		if p.cursor > 0 {
			p.cursor--
			p.clampScroll()
		}
	case "j", "down", "ctrl+j":
		if p.cursor < len(p.filtered)-1 {
			p.cursor++
			p.clampScroll()
		}
	case "enter", "tab":
		if p.cursor >= 0 && p.cursor < len(p.filtered) {
			em := p.filtered[p.cursor].Emoji
			return p, func() tea.Msg { return EmojiSelectedMsg{Emoji: em} }
		}
	}
	return p, nil
}

func (p *EmojiPopup) View() string {
	if p.loading {
		text := "loading emojis…"
		return p.box([]string{theme.S().MentionStatus.Render(" " + text + " ")}, lipgloss.Width(text)+2)
	}
	if len(p.filtered) == 0 {
		text := "no matches"
		return p.box([]string{theme.S().MentionStatus.Render(" " + text + " ")}, lipgloss.Width(text)+2)
	}

	start := p.offset
	end := start + emojiPopupMaxRows
	if end > len(p.filtered) {
		end = len(p.filtered)
	}
	rows := p.filtered[start:end]
	innerW := emojiPopupMinWidth
	for _, r := range rows {
		w := 1 + lipgloss.Width(r.Emoji) + 2 + lipgloss.Width(r.Keyword) + 1
		if w > innerW {
			innerW = w
		}
	}

	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = p.renderRow(r, start+i == p.cursor, innerW)
	}
	return p.box(lines, innerW)
}

func (p *EmojiPopup) renderRow(r EmojiCandidate, selected bool, innerW int) string {
	base, dim := theme.S().MentionRow, theme.S().MentionDim
	if selected {
		base, dim = theme.S().MentionSel, theme.S().MentionSelDim
	}
	used := 1 + lipgloss.Width(r.Emoji) + 2 + lipgloss.Width(r.Keyword)
	pad := innerW - used - 1
	if pad < 0 {
		pad = 0
	}
	var b strings.Builder
	b.WriteString(base.Render(" " + r.Emoji + "  "))
	b.WriteString(dim.Render(r.Keyword))
	// canvas:ok rendered through base, which paints the popup surface.
	b.WriteString(base.Render(strings.Repeat(" ", pad+1)))
	return b.String()
}

func (p *EmojiPopup) box(lines []string, innerW int) string {
	content := strings.Join(lines, "\n")
	return RenderBox(content, "", "", "", "", lipgloss.RoundedBorder(), theme.T().SurfaceSelected, innerW+2, len(lines)+2)
}
