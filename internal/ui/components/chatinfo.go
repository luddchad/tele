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

// ChatInfoResult reports what the user did in the ChatInfo overlay.
type ChatInfoResult struct {
	Open     bool
	OpenChat bool
	Mute     bool
	Muted    bool
	CopyText string
}

// ChatInfo is a centered overlay displaying metadata and members for a group,
// supergroup, or channel. Strictly canvas-guard compliant.
type ChatInfo struct {
	info        domain.ChatInfo
	full        bool
	canOpenChat bool
	scroll      int
	width       int
	height      int
}

func NewChatInfo(info domain.ChatInfo, canOpenChat bool, width, height int) *ChatInfo {
	return &ChatInfo{
		info:        info,
		canOpenChat: canOpenChat,
		width:       width,
		height:      height,
	}
}

func (c *ChatInfo) ChatID() int64 { return c.info.ChatID }
func (c *ChatInfo) Title() string { return c.info.Title }

func (c *ChatInfo) SetInfo(info domain.ChatInfo) {
	c.info = info
	c.full = true
	c.clampScroll()
}

func (c *ChatInfo) SetMuted(muted bool) {
	c.info.IsMuted = muted
}

func (c *ChatInfo) SetSize(w, h int) {
	c.width = w
	c.height = h
	c.clampScroll()
}

func (c *ChatInfo) typeBadge() string {
	switch c.info.PeerType {
	case domain.PeerChannel:
		return "Channel"
	case domain.PeerSuperGroup:
		if c.info.IsForum {
			return "Forum"
		}
		return "Supergroup"
	default:
		return "Group"
	}
}

func (c *ChatInfo) copyTarget() string {
	if c.info.Username != "" {
		return "@" + strings.TrimPrefix(c.info.Username, "@")
	}
	return c.info.InviteLink
}

func (c *ChatInfo) bodyLines(innerW int) []string {
	s := theme.S()
	rowBg := s.PickerBg
	dim := s.MentionDim
	padLine := func(txt string, st lipgloss.Style) string {
		l := st.Render(" " + txt)
		if rem := innerW - lipgloss.Width(l); rem > 0 {
			l += rowBg.Width(rem).Render("")
		}
		return l
	}
	var lines []string
	contentW := max(8, innerW-2)

	title := c.info.Title
	if title == "" {
		title = "Chat info"
	}
	badge := " [" + c.typeBadge() + "]"
	titleTxt := TruncateText(title, max(4, contentW-lipgloss.Width(badge)))
	header := rowBg.Render(" "+titleTxt) + dim.Render(badge)
	if rem := innerW - lipgloss.Width(header); rem > 0 {
		header += rowBg.Width(rem).Render("")
	}
	lines = append(lines, header)

	if c.info.Username != "" {
		lines = append(lines, padLine("@"+strings.TrimPrefix(c.info.Username, "@"), dim))
	}

	var stats []string
	if c.info.MembersCount > 0 {
		label := "members"
		if c.info.PeerType == domain.PeerChannel {
			label = "subscribers"
		}
		stats = append(stats, fmt.Sprintf("%d %s", c.info.MembersCount, label))
	}
	if c.info.OnlineCount > 0 {
		stats = append(stats, fmt.Sprintf("%d online", c.info.OnlineCount))
	}
	if c.info.IsMuted {
		stats = append(stats, "muted")
	}
	if len(stats) > 0 {
		lines = append(lines, padLine(strings.Join(stats, " · "), dim))
	}

	if !c.full {
		lines = append(lines, rowBg.Width(innerW).Render(""))
		lines = append(lines, padLine("Loading details…", dim))
		return lines
	}

	if desc := strings.TrimSpace(c.info.Description); desc != "" {
		lines = append(lines, rowBg.Width(innerW).Render(""))
		for _, dl := range strings.Split(xansi.Wrap(desc, contentW, ""), "\n") {
			lines = append(lines, padLine(dl, rowBg))
		}
	}

	if c.info.InviteLink != "" {
		lines = append(lines, rowBg.Width(innerW).Render(""))
		lines = append(lines, padLine("Invite: "+TruncateText(c.info.InviteLink, max(4, contentW-8)), dim))
	}

	if len(c.info.Members) > 0 {
		lines = append(lines, rowBg.Width(innerW).Render(""))
		lines = append(lines, padLine(fmt.Sprintf("Members (%d)", len(c.info.Members)), dim))
		for _, mem := range c.info.Members {
			name := mem.DisplayName
			if name == "" {
				name = mem.Username
			}
			if name == "" {
				continue
			}
			entry := name
			if mem.Username != "" && mem.Username != name {
				entry += " (@" + mem.Username + ")"
			}
			lines = append(lines, padLine(TruncateText(entry, contentW), rowBg))
		}
	}
	return lines
}

func (c *ChatInfo) boxDims() (boxW, innerW, vh int) {
	boxW = min(68, max(32, c.width-6))
	innerW = boxW - 2
	vh = min(20, max(4, c.height-6))
	return boxW, innerW, vh
}

func (c *ChatInfo) clampScroll() {
	_, innerW, vh := c.boxDims()
	total := len(c.bodyLines(innerW))
	maxOff := max(0, total-vh)
	if c.scroll > maxOff {
		c.scroll = maxOff
	}
	if c.scroll < 0 {
		c.scroll = 0
	}
}

func (c *ChatInfo) Update(msg tea.KeyPressMsg) (*ChatInfo, ChatInfoResult) {
	_, _, vh := c.boxDims()
	switch keys.NormalizeKey(msg.String()) {
	case "esc", "space", " ", "q":
		return c, ChatInfoResult{Open: false}
	case "j", "down", "ctrl+j":
		c.scroll++
		c.clampScroll()
	case "k", "up", "ctrl+k":
		c.scroll--
		c.clampScroll()
	case "ctrl+d", "pgdown":
		c.scroll += max(1, vh/2)
		c.clampScroll()
	case "ctrl+u", "pgup":
		c.scroll -= max(1, vh/2)
		c.clampScroll()
	case "o":
		if c.canOpenChat {
			return c, ChatInfoResult{Open: false, OpenChat: true}
		}
	case "m":
		return c, ChatInfoResult{Open: true, Mute: true, Muted: !c.info.IsMuted}
	case "y":
		if target := c.copyTarget(); target != "" {
			return c, ChatInfoResult{Open: true, CopyText: target}
		}
	}
	return c, ChatInfoResult{Open: true}
}

func (c *ChatInfo) View() string {
	boxW, innerW, vh := c.boxDims()
	all := c.bodyLines(innerW)
	c.clampScroll()
	end := min(len(all), c.scroll+vh)
	visible := all[c.scroll:end]
	if len(visible) == 0 {
		visible = []string{theme.S().PickerBg.Width(innerW).Render("")}
	}

	hints := [][2]string{}
	if len(all) > vh {
		hints = append(hints, [2]string{"j/k", "scroll"})
	}
	if c.canOpenChat {
		hints = append(hints, [2]string{"o", "open"})
	}
	muteLabel := "mute"
	if c.info.IsMuted {
		muteLabel = "unmute"
	}
	hints = append(hints, [2]string{"m", muteLabel})
	if c.copyTarget() != "" {
		hints = append(hints, [2]string{"y", "copy"})
	}
	hints = append(hints, [2]string{"esc", "close"})
	hint := OverlayHint(hints, nil)

	content := strings.Join(visible, "\n")
	return RenderBox(content, c.typeBadge()+" info", "", hint, "", lipgloss.RoundedBorder(), theme.T().BorderPaneActive, boxW, len(visible)+2)
}
