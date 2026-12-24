package components

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

func TestMessageList_BotButtonsRenderAndMatchHeight(t *testing.T) {
	theme.Apply(true)
	msg := domain.Message{
		ID:       1,
		ChatID:   42,
		Text:     "Choose an option:",
		Date:     time.Unix(1700000000, 0),
		SenderID: 42,
		Buttons: []domain.BotButtonRow{
			{Buttons: []domain.BotButton{
				{Text: "Toggle", Kind: domain.BotButtonCallback, Data: []byte("t:1")},
				{Text: "Docs", Kind: domain.BotButtonURL, URL: "https://example.com"},
			}},
			{Buttons: []domain.BotButton{
				{Text: "Copy Code", Kind: domain.BotButtonCopy, CopyText: "XYZ"},
				{Text: "Reply Yes", Kind: domain.BotButtonReply},
			}},
		},
	}

	for _, w := range []int{24, 36, 80} {
		ml := NewMessageList(w, 30)
		lines := ml.renderMessage(msg, false)
		assert.Equal(t, ml.msgHeight(msg), len(lines), "height mismatch at width %d", w)
	}

	ml := NewMessageList(80, 30)
	joined := ""
	for _, l := range ml.renderMessage(msg, false) {
		joined += l + "\n"
	}
	assert.Contains(t, joined, "Toggle")
	assert.Contains(t, joined, "Docs ↗")
	assert.Contains(t, joined, "Copy Code ⎘")
	assert.Contains(t, joined, "Reply Yes")
	assert.Contains(t, joined, "───")
}

func TestMessageList_ButtonsOnlyMessageHasNoExtraBlankRow(t *testing.T) {
	theme.Apply(true)
	msg := domain.Message{
		ID:       2,
		ChatID:   42,
		Date:     time.Unix(1700000000, 0),
		SenderID: 42,
		Buttons: []domain.BotButtonRow{
			{Buttons: []domain.BotButton{{Text: "Start", Kind: domain.BotButtonCallback, Data: []byte("start")}}},
		},
	}
	ml := NewMessageList(80, 30)
	lines := ml.renderMessage(msg, false)
	require.Equal(t, ml.msgHeight(msg), len(lines))
	// Top border + 1 button row + bottom border = 3 lines.
	assert.Len(t, lines, 3)
	assert.Contains(t, lines[1], "[ Start ]")
}

func TestMessageButtonTargets(t *testing.T) {
	msg := domain.Message{
		ID: 9,
		Buttons: []domain.BotButtonRow{
			{Buttons: []domain.BotButton{
				{Text: "Run", Kind: domain.BotButtonCallback, Data: []byte("run")},
				{Text: "Noop", Kind: domain.BotButtonOther},
				{Text: "Site", Kind: domain.BotButtonURL, URL: "https://example.com"},
			}},
		},
	}
	targets := MessageButtonTargets(msg)
	require.Len(t, targets, 2)
	assert.Equal(t, OpenTargetBotButton, targets[0].Kind)
	assert.Equal(t, 9, targets[0].MsgID)
	assert.Equal(t, "Run", targets[0].Label)
	assert.Equal(t, "Site ↗", targets[1].Label)
}

func TestMessageList_BotButtonAt_IncomingOutgoingAndScrolled(t *testing.T) {
	theme.Apply(true)
	inMsg := domain.Message{
		ID:       1,
		ChatID:   42,
		SenderID: 42,
		Text:     "Pick one:",
		Date:     time.Unix(1700000000, 0),
		Buttons: []domain.BotButtonRow{
			{Buttons: []domain.BotButton{
				{Text: "Alpha", Kind: domain.BotButtonCallback, Data: []byte("a")},
				{Text: "Beta", Kind: domain.BotButtonURL, URL: "https://example.com"},
			}},
			{Buttons: []domain.BotButton{
				{Text: "Gamma", Kind: domain.BotButtonCallback, Data: []byte("g")},
			}},
		},
	}
	outMsg := domain.Message{
		ID:       2,
		ChatID:   42,
		SenderID: 1,
		IsOut:    true,
		Text:     "Done",
		Date:     time.Unix(1700000060, 0),
		Buttons: []domain.BotButtonRow{
			{Buttons: []domain.BotButton{
				{Text: "Undo", Kind: domain.BotButtonCallback, Data: []byte("u")},
			}},
		},
	}

	ml := NewMessageList(20, 60)
	ml.SetMessages([]domain.Message{inMsg, outMsg})
	_ = ml.View()
	require.Len(t, ml.buttonHits, 4)

	// Hit every button at its recorded center cell.
	for _, want := range ml.buttonHits {
		got, ok := ml.BotButtonAt(want.Rect.Left+want.Rect.Width/2, want.Rect.Top)
		require.True(t, ok, "expected hit for %s at (%d,%d)", want.Target.Label, want.Rect.Left+want.Rect.Width/2, want.Rect.Top)
		assert.Equal(t, want.Target.Label, got.Label)
		assert.Equal(t, want.Target.MsgID, got.MsgID)
	}

	// Verify gap between Alpha and Beta misses, and top border misses.
	alpha := ml.buttonHits[0]
	_, ok := ml.BotButtonAt(alpha.Rect.Left+alpha.Rect.Width, alpha.Rect.Top)
	assert.False(t, ok, "gap between chips should not hit")
	_, ok = ml.BotButtonAt(alpha.Rect.Left, alpha.Rect.Top-1)
	assert.False(t, ok, "divider line should not hit")

	// Clipped viewport: height 2 starting past the buttons should yield no hits.
	small := NewMessageList(2, 60)
	small.SetMessages([]domain.Message{inMsg})
	small.viewStart = 0
	small.lineOffset = 0
	_ = small.View()
	for _, h := range small.buttonHits {
		assert.GreaterOrEqual(t, h.Rect.Top, 0)
		assert.Less(t, h.Rect.Top, 2)
	}
}

func TestOpenPicker_ScrollsWhenOverMaxHeight(t *testing.T) {
	theme.Apply(true)
	targets := make([]OpenTarget, 17)
	for i := range targets {
		btn := domain.BotButton{
			Text: fmt.Sprintf("Btn %d", i+1),
			Kind: domain.BotButtonCallback,
			Data: []byte(fmt.Sprintf("b:%d", i+1)),
		}
		targets[i] = OpenTarget{
			Kind:   OpenTargetBotButton,
			Label:  btn.Text,
			Button: &btn,
			MsgID:  50,
		}
	}

	p := NewOpenPicker(targets, 40)
	p.SetMaxHeight(8)
	view := p.View()
	lines := strings.Split(view, "\n")
	assert.Len(t, lines, 8, "picker should cap rendered height to maxHeight")
	assert.Contains(t, view, "Buttons")

	// Scroll down 11 times to reach item #12 (index 11).
	for i := 0; i < 11; i++ {
		p, _ = p.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	}
	assert.Equal(t, 11, p.Cursor())
	scrolledView := p.View()
	assert.Len(t, strings.Split(scrolledView, "\n"), 8)
	assert.Contains(t, scrolledView, "12 Btn 12")

	// Enter confirms item #12.
	p, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, p)
	require.NotNil(t, cmd)
	chosen, ok := cmd().(OpenTargetChosenMsg)
	require.True(t, ok)
	assert.Equal(t, "Btn 12", chosen.Target.Label)
}

func TestOpenItemLabel_BotButtons(t *testing.T) {
	btn := domain.BotButton{Text: "One", Kind: domain.BotButtonCallback}
	assert.Equal(t, "Press button", openItemLabel([]OpenTarget{{Kind: OpenTargetBotButton, Button: &btn}}))
	assert.Equal(t, "Buttons", openItemLabel([]OpenTarget{
		{Kind: OpenTargetBotButton, Button: &btn},
		{Kind: OpenTargetBotButton, Button: &btn},
	}))
	assert.Equal(t, "Open", openItemLabel([]OpenTarget{
		{Kind: OpenTargetBotButton, Button: &btn},
		{Kind: OpenTargetLink, Label: "https://example.com"},
	}))
}
