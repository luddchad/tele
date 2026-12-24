package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

func TestBotButtons_EnterSingleCallbackAndMultiPicker(t *testing.T) {
	var openedURL string
	restore := SetURLOpenerForTest(func(u string) { openedURL = u })
	defer restore()

	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 42, Title: "HomeBot", IsBot: true, Peer: domain.Peer{ID: 42, Type: domain.PeerUser}})
	st.SetMessages(42, []domain.Message{
		{
			ID:       10,
			ChatID:   42,
			SenderID: 42,
			Text:     "Single button",
			Date:     time.Unix(1700000000, 0),
			Buttons: []domain.BotButtonRow{
				{Buttons: []domain.BotButton{
					{Text: "Run", Kind: domain.BotButtonCallback, Data: []byte("run:1")},
				}},
			},
		},
	})

	m := newRootInternal(st, 50)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = next.(RootModel)
	next, cmd := m.Update(screens.TransitionToMainMsg{})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)

	next, cmd = m.Update(screens.OpenChatMsg{ChatID: 42, Title: "HomeBot"})
	m = next.(RootModel)
	m = runPickerCmd(t, m, cmd)
	m = drainOwner(t, m)
	require.Equal(t, FocusChat, m.focus)

	// Enter on single callback button invokes ClickBotButton and returns toast.
	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	require.NotNil(t, cmd)
	ansMsg := cmd()
	cb, ok := ansMsg.(botCallbackAnswerMsg)
	require.True(t, ok)
	assert.Equal(t, "Clicked run:1", cb.ans.Message)

	next, cmd = m.Update(cb)
	m = next.(RootModel)
	require.NotNil(t, cmd)
	status, ok := cmd().(StatusErrMsg)
	require.True(t, ok)
	assert.Equal(t, "Clicked run:1", status.Text)

	// Now replace with a multi-button message -> Enter opens Buttons picker, '2' opens URL.
	st.SetMessages(42, []domain.Message{
		{
			ID:       11,
			ChatID:   42,
			SenderID: 42,
			Text:     "Pick one",
			Date:     time.Unix(1700000100, 0),
			Buttons: []domain.BotButtonRow{
				{Buttons: []domain.BotButton{
					{Text: "Run", Kind: domain.BotButtonCallback, Data: []byte("run:2")},
					{Text: "Docs", Kind: domain.BotButtonURL, URL: "https://example.com/docs"},
				}},
			},
		},
	})
	m.owner.(*ownerStub).Refresh()
	m = drainOwner(t, m)

	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(RootModel)
	require.True(t, m.OpenPickerOpen())
	assert.Contains(t, m.openPicker.View(), "Buttons")

	next, cmd = m.handleMainKey(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = next.(RootModel)
	require.NotNil(t, cmd)
	chosen := cmd()
	next, cmd = m.Update(chosen)
	m = next.(RootModel)
	require.NotNil(t, cmd)
	_ = cmd()
	assert.Equal(t, "https://example.com/docs", openedURL)
}
