package ui

import (
	"strings"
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

func TestBotButtons_MouseClickInvokesCallbackAndStatusHint(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 42, Title: "HomeBot", IsBot: true, Peer: domain.Peer{ID: 42, Type: domain.PeerUser}})
	st.SetMessages(42, []domain.Message{
		{
			ID:       20,
			ChatID:   42,
			SenderID: 42,
			Text:     "Control panel",
			Date:     time.Unix(1700000200, 0),
			Buttons: []domain.BotButtonRow{
				{Buttons: []domain.BotButton{
					{Text: "Toggle Light", Kind: domain.BotButtonCallback, Data: []byte("light:toggle")},
					{Text: "Status", Kind: domain.BotButtonCallback, Data: []byte("status")},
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

	// Render so MessageList populates button hitboxes.
	_ = m.View()

	// Status bar shows the buttons hint when a button message is selected.
	assert.Contains(t, m.statusBar.View(), "buttons")

	// Find the screen coordinates of "[ Toggle Light ]" inside the messages region.
	lay := m.currentLayout()
	clickX, clickY := -1, -1
	for y := 0; y < lay.messages.Height && clickX == -1; y++ {
		for x := 0; x < lay.messages.Width; x++ {
			if tgt, ok := m.chat.BotButtonAt(x, y); ok && strings.Contains(tgt.Label, "Toggle Light") {
				clickX = lay.messages.Left + x
				clickY = lay.messages.Top + y
				break
			}
		}
	}
	require.NotEqual(t, -1, clickX, "could not locate rendered Toggle Light button chip")

	// Clicking the chip invokes ClickBotButton.
	next, cmd = m.Update(tea.MouseClickMsg(tea.Mouse{X: clickX, Y: clickY, Button: tea.MouseLeft}))
	m = next.(RootModel)
	require.NotNil(t, cmd)

	// tea.Batch returns a BatchMsg; run sub-cmds to find botCallbackAnswerMsg.
	var cb botCallbackAnswerMsg
	found := false
	var collect func(tea.Cmd)
	collect = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				collect(sub)
			}
		case botCallbackAnswerMsg:
			cb = msg
			found = true
		}
	}
	collect(cmd)
	require.True(t, found, "expected botCallbackAnswerMsg from clicking button")
	assert.Equal(t, "Clicked light:toggle", cb.ans.Message)
}
