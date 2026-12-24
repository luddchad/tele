package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestConvertReplyMarkup_Inline(t *testing.T) {
	rm := &tg.ReplyInlineMarkup{
		Rows: []tg.KeyboardInlineButtonRow{
			{Buttons: []tg.KeyboardInlineButton{
				{Text: "Toggle", Type: &tg.InlineButtonTypeCallback{Data: []byte("toggle:1")}},
				{Text: "Open", Type: &tg.InlineButtonTypeURL{URL: "https://example.com"}},
			}},
			{Buttons: []tg.KeyboardInlineButton{
				{Text: "Auth", Type: &tg.InlineButtonTypeURLAuth{URL: "https://auth.example.com"}},
				{Text: "App", Type: &tg.InlineButtonTypeWebView{URL: "https://app.example.com"}},
				{Text: "Copy", Type: &tg.InlineButtonTypeCopy{CopyText: "ABC123"}},
				{Text: "Game", Type: &tg.InlineButtonTypeGame{}},
			}},
			{}, // empty row skipped
		},
	}

	got := convertReplyMarkup(rm)
	require.Len(t, got, 2)
	require.Len(t, got[0].Buttons, 2)
	assert.Equal(t, domain.BotButton{Text: "Toggle", Kind: domain.BotButtonCallback, Data: []byte("toggle:1")}, got[0].Buttons[0])
	assert.Equal(t, domain.BotButton{Text: "Open", Kind: domain.BotButtonURL, URL: "https://example.com"}, got[0].Buttons[1])

	require.Len(t, got[1].Buttons, 4)
	assert.Equal(t, domain.BotButton{Text: "Auth", Kind: domain.BotButtonURL, URL: "https://auth.example.com"}, got[1].Buttons[0])
	assert.Equal(t, domain.BotButton{Text: "App", Kind: domain.BotButtonURL, URL: "https://app.example.com"}, got[1].Buttons[1])
	assert.Equal(t, domain.BotButton{Text: "Copy", Kind: domain.BotButtonCopy, CopyText: "ABC123"}, got[1].Buttons[2])
	assert.Equal(t, domain.BotButton{Text: "Game", Kind: domain.BotButtonOther}, got[1].Buttons[3])
}

func TestConvertReplyMarkup_ReplyKeyboard(t *testing.T) {
	rm := &tg.ReplyKeyboardMarkup{
		Rows: []tg.KeyboardButtonRow{
			{Buttons: []tg.KeyboardButton{
				{Text: "Yes", Type: &tg.ButtonTypeDefault{}},
				{Text: "No"},
				{Text: "Mini", Type: &tg.ButtonTypeSimpleWebView{URL: "https://mini.example.com"}},
				{Text: "Phone", Type: &tg.ButtonTypeRequestPhone{}},
			}},
		},
	}

	got := convertReplyMarkup(rm)
	require.Len(t, got, 1)
	require.Len(t, got[0].Buttons, 4)
	assert.Equal(t, domain.BotButton{Text: "Yes", Kind: domain.BotButtonReply}, got[0].Buttons[0])
	assert.Equal(t, domain.BotButton{Text: "No", Kind: domain.BotButtonReply}, got[0].Buttons[1])
	assert.Equal(t, domain.BotButton{Text: "Mini", Kind: domain.BotButtonURL, URL: "https://mini.example.com"}, got[0].Buttons[2])
	assert.Equal(t, domain.BotButton{Text: "Phone", Kind: domain.BotButtonOther}, got[0].Buttons[3])
}

func TestConvertReplyMarkup_NilAndOther(t *testing.T) {
	assert.Nil(t, convertReplyMarkup(nil))
	assert.Nil(t, convertReplyMarkup(&tg.ReplyKeyboardHide{}))
}
