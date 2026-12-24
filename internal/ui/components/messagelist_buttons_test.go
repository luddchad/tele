package components

import (
	"testing"
	"time"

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
