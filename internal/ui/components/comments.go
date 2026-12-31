package components

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/markup"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// CommentsResult reports what the user did in CommentsModal.
type CommentsResult struct {
	Open             bool
	LoadOlder        bool
	OffsetID         int
	Send             bool
	DiscussionChatID int64
	RootMsgID        int
	ReplyToMsgID     int
	Text             string
	Entities         []domain.MessageEntity
}

// CommentsModal is a centered overlay showing a channel post's comment thread
// with reply and compose support. Strictly canvas-guard compliant.
type CommentsModal struct {
	channelChatID int64
	postMsgID     int
	thread        domain.DiscussionThread
	loaded        bool
	loadingOlder  bool
	sending       bool
	errMsg        string
	cursor        int
	scroll        int
	composing     bool
	replyToMsgID  int
	replyToAuthor string
	draft         string
	width         int
	height        int
}

func NewCommentsModal(channelChatID int64, postMsgID int, width, height int) *CommentsModal {
	return &CommentsModal{
		channelChatID: channelChatID,
		postMsgID:     postMsgID,
		width:         width,
		height:        height,
	}
}

func (m *CommentsModal) ChannelChatID() int64 { return m.channelChatID }
func (m *CommentsModal) PostMsgID() int       { return m.postMsgID }
func (m *CommentsModal) Loaded() bool         { return m.loaded }
func (m *CommentsModal) Composing() bool      { return m.composing }
func (m *CommentsModal) Cursor() int          { return m.cursor }

func (m *CommentsModal) SetThread(th domain.DiscussionThread) {
	m.thread = th
	m.loaded = true
	m.errMsg = ""
	if len(th.Comments) > 0 {
		m.cursor = len(th.Comments) - 1
	} else {
		m.cursor = 0
	}
	m.clamp()
}

func (m *CommentsModal) SetError(msg string) {
	m.loaded = true
	m.loadingOlder = false
	m.sending = false
	m.errMsg = msg
}

func (m *CommentsModal) PrependOlder(older []domain.Message, hasMore bool) {
	m.loadingOlder = false
	m.thread.HasMore = hasMore
	if len(older) == 0 {
		return
	}
	seen := make(map[int]bool, len(m.thread.Comments))
	for _, c := range m.thread.Comments {
		seen[c.ID] = true
	}
	var fresh []domain.Message
	for _, c := range older {
		if !seen[c.ID] {
			fresh = append(fresh, c)
		}
	}
	m.thread.Comments = append(fresh, m.thread.Comments...)
	m.cursor += len(fresh)
	m.scroll += len(fresh)
	m.clamp()
}

func (m *CommentsModal) AppendSent(msg domain.Message) {
	m.sending = false
	m.thread.Comments = append(m.thread.Comments, msg)
	m.cursor = len(m.thread.Comments) - 1
	m.clamp()
}

func (m *CommentsModal) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.clamp()
}

func (m *CommentsModal) boxDims() (boxW, innerW, vh int) {
	boxW = min(78, max(44, m.width-6))
	innerW = boxW - 2
	// Reserve rows for post preview + divider + composer + footer.
	vh = min(16, max(4, m.height-11))
	return boxW, innerW, vh
}

func (m *CommentsModal) clamp() {
	n := len(m.thread.Comments)
	if n == 0 {
		m.cursor = 0
		m.scroll = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	_, _, vh := m.boxDims()
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+vh {
		m.scroll = m.cursor - vh + 1
	}
	if maxOff := max(0, n-vh); m.scroll > maxOff {
		m.scroll = maxOff
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

func (m *CommentsModal) Update(msg tea.KeyPressMsg) (*CommentsModal, CommentsResult) {
	k := msg.String()
	if m.composing {
		switch msg.Code {
		case tea.KeyEsc:
			m.composing = false
			m.replyToMsgID = 0
			m.replyToAuthor = ""
			return m, CommentsResult{Open: true}
		case tea.KeyEnter:
			src := strings.TrimSpace(m.draft)
			if src == "" || !m.loaded || m.sending {
				return m, CommentsResult{Open: true}
			}
			text, ents := markup.Parse(src)
			replyTo := m.replyToMsgID
			m.draft = ""
			m.composing = false
			m.replyToMsgID = 0
			m.replyToAuthor = ""
			m.sending = true
			return m, CommentsResult{
				Open:             true,
				Send:             true,
				DiscussionChatID: m.thread.DiscussionChatID,
				RootMsgID:        m.thread.RootMsgID,
				ReplyToMsgID:     replyTo,
				Text:             text,
				Entities:         ents,
			}
		case tea.KeyBackspace:
			rs := []rune(m.draft)
			if len(rs) > 0 {
				m.draft = string(rs[:len(rs)-1])
			}
			return m, CommentsResult{Open: true}
		default:
			if msg.Text != "" {
				m.draft += msg.Text
			}
			return m, CommentsResult{Open: true}
		}
	}

	_, _, vh := m.boxDims()
	switch keys.NormalizeKey(k) {
	case "esc", "q", "C":
		return m, CommentsResult{Open: false}
	case "j", "down", "ctrl+j":
		if m.cursor+1 < len(m.thread.Comments) {
			m.cursor++
			m.clamp()
		}
	case "k", "up", "ctrl+k":
		if m.cursor > 0 {
			m.cursor--
			m.clamp()
		}
	case "ctrl+d", "pgdown":
		m.cursor += max(1, vh/2)
		m.clamp()
	case "ctrl+u", "pgup":
		m.cursor -= max(1, vh/2)
		m.clamp()
	case "g":
		m.cursor = 0
		m.clamp()
	case "G":
		m.cursor = max(0, len(m.thread.Comments)-1)
		m.clamp()
	case "u":
		if m.loaded && m.thread.HasMore && !m.loadingOlder && len(m.thread.Comments) > 0 {
			m.loadingOlder = true
			return m, CommentsResult{
				Open:             true,
				LoadOlder:        true,
				DiscussionChatID: m.thread.DiscussionChatID,
				RootMsgID:        m.thread.RootMsgID,
				OffsetID:         m.thread.Comments[0].ID,
			}
		}
	case "r":
		if m.loaded && len(m.thread.Comments) > 0 {
			c := m.thread.Comments[m.cursor]
			m.replyToMsgID = c.ID
			m.replyToAuthor = c.SenderName
			if m.replyToAuthor == "" {
				m.replyToAuthor = "comment"
			}
			m.composing = true
		}
	case "i", "a":
		if m.loaded {
			m.replyToMsgID = 0
			m.replyToAuthor = ""
			m.composing = true
		}
	}
	return m, CommentsResult{Open: true}
}

func (m *CommentsModal) View() string {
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

	var rows []string
	if m.loaded && m.thread.RootPost.Text != "" {
		postPreview := TruncateText(strings.Join(strings.Fields(m.thread.RootPost.Text), " "), contentW)
		rows = append(rows, padRow(postPreview, rowBg.Bold(true), rowBg))
		rows = append(rows, dim.Render(strings.Repeat("─", innerW)))
	}

	switch {
	case !m.loaded:
		rows = append(rows, padRow("Loading comments…", dim, rowBg))
	case m.errMsg != "" && len(m.thread.Comments) == 0:
		rows = append(rows, padRow(TruncateText(m.errMsg, contentW), dim, rowBg))
	case len(m.thread.Comments) == 0:
		rows = append(rows, padRow("No comments yet — press i to write the first one", dim, rowBg))
	default:
		if m.thread.HasMore {
			label := "↑ press u to load older comments"
			if m.loadingOlder {
				label = "Loading older comments…"
			}
			rows = append(rows, padRow(label, dim, rowBg))
		}
		end := min(len(m.thread.Comments), m.scroll+vh)
		for i := m.scroll; i < end; i++ {
			c := m.thread.Comments[i]
			author := c.SenderName
			if author == "" {
				if c.IsOut {
					author = "You"
				} else {
					author = "User"
				}
			}
			body := strings.Join(strings.Fields(c.Text), " ")
			if body == "" && c.Media != nil {
				body = "[" + c.Media.Label() + "]"
			}
			ts := ""
			if !c.Date.IsZero() {
				ts = c.Date.Format("15:04")
			}
			st, fill := rowBg, rowBg
			if i == m.cursor {
				st, fill = selBg, selBg
			}
			prefix := author + ": "
			rightW := lipgloss.Width(ts)
			if rightW > 0 {
				rightW += 2
			}
			line := xansi.Truncate(prefix+body, max(4, contentW-rightW), "…")
			if ts != "" {
				left := st.Render(" " + line)
				gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(ts)-1)
				metaSt := dim
				if i == m.cursor {
					metaSt = selBg
				}
				rows = append(rows, left+fill.Width(gap).Render("")+metaSt.Render(ts+" "))
			} else {
				rows = append(rows, padRow(line, st, fill))
			}
		}
	}

	if m.loaded {
		rows = append(rows, dim.Render(strings.Repeat("─", innerW)))
		if m.composing {
			prompt := "> "
			if m.replyToAuthor != "" {
				prompt = "Reply " + TruncateText(m.replyToAuthor, 12) + "> "
			}
			input := prompt + m.draft + "█"
			rows = append(rows, padRow(TruncateText(input, contentW), selBg, selBg))
		} else if m.sending {
			rows = append(rows, padRow("Sending comment…", dim, rowBg))
		} else {
			rows = append(rows, padRow("Press i to comment · r to reply", dim, rowBg))
		}
	}

	hints := [][2]string{}
	if m.composing {
		hints = append(hints, [2]string{"enter", "send"}, [2]string{"esc", "cancel"})
	} else {
		if len(m.thread.Comments) > 0 {
			hints = append(hints, [2]string{"j/k", "move"}, [2]string{"r", "reply"})
		}
		hints = append(hints, [2]string{"i", "write"}, [2]string{"esc", "close"})
	}
	hint := OverlayHint(hints, nil)

	title := "Comments"
	if m.loaded {
		title = fmt.Sprintf("Comments (%d)", len(m.thread.Comments))
		if m.thread.DiscussionTitle != "" {
			title = TruncateText(m.thread.DiscussionTitle, max(10, innerW-14)) + fmt.Sprintf(" · %d", len(m.thread.Comments))
		}
	}
	content := strings.Join(rows, "\n")
	return RenderBox(content, title, "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(rows)+2)
}
