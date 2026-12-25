package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

type inlineCall struct {
	chatID       int64
	queryID      int64
	resultID     string
	replyToMsgID int
	topicID      int
}

type inlineOwnerStub struct {
	*ownerStub
	queryFn func(ctx context.Context, chatID int64, bot, query, offset string) (domain.InlineBotResults, error)
	sent    []inlineCall
}

func (o *inlineOwnerStub) QueryInlineBot(ctx context.Context, chatID int64, bot, query, offset string) (domain.InlineBotResults, error) {
	if o.queryFn != nil {
		return o.queryFn(ctx, chatID, bot, query, offset)
	}
	return domain.InlineBotResults{}, nil
}

func (o *inlineOwnerStub) SendInlineBotResult(_ context.Context, chatID int64, queryID int64, resultID string, replyToMsgID, topicID int) error {
	o.sent = append(o.sent, inlineCall{
		chatID:       chatID,
		queryID:      queryID,
		resultID:     resultID,
		replyToMsgID: replyToMsgID,
		topicID:      topicID,
	})
	return nil
}

func newInlineRoot(t *testing.T, owner *inlineOwnerStub) RootModel {
	t.Helper()
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 42, Title: "General", Peer: domain.Peer{ID: 42, Type: domain.PeerSuperGroup}})
	owner.ownerStub = newOwnerStub(st)
	m := NewRootModel(false).
		WithOwner(owner).
		WithKeyMap(keys.DefaultKeyMap()).
		WithScreen(ScreenMain)
	nm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = nm.(RootModel)
	m.currentChatID = 42
	m.currentTopicID = 7
	m.chat.SetHeader(screens.ChatHeader{ChatID: 42, TopicID: 7, Title: "General", IsGroup: true})
	m.focus = FocusChat
	m.vimState.Mode = keys.ModeInsert
	m.chat.SetReply(99, "original", "Alice")
	return m
}

func TestInlineBotFlow_QueryNavigateSendAndClear(t *testing.T) {
	base := newOwnerStub(store.NewMemory())
	owner := &inlineOwnerStub{
		ownerStub: base,
		queryFn: func(_ context.Context, chatID int64, bot, query, offset string) (domain.InlineBotResults, error) {
			assert.Equal(t, int64(42), chatID)
			assert.Equal(t, "gif", bot)
			assert.Equal(t, "cat", query)
			return domain.InlineBotResults{
				QueryID:     777,
				BotUsername: "gif",
				Results: []domain.InlineBotResult{
					{ID: "r1", Type: "gif", Title: "First Cat"},
					{ID: "r2", Type: "gif", Title: "Second Cat"},
				},
			}, nil
		},
	}
	m := newInlineRoot(t, owner)
	m.chat.SetComposerValue("@gif cat")

	cmd := m.syncInlinePopup()
	require.NotNil(t, cmd)
	// Deliver debounce message directly without waiting 250ms.
	nm, next := m.Update(inlineDebounceMsg{seq: m.inlineQuerySeq, chatID: 42, bot: "gif", query: "cat"})
	m = nm.(RootModel)
	require.NotNil(t, next)
	nm, _ = m.Update(next())
	m = nm.(RootModel)

	require.NotNil(t, m.inlinePopup)
	sel, ok := m.inlinePopup.Selected()
	require.True(t, ok)
	assert.Equal(t, "r1", sel.ID)

	// Move down to r2.
	nm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = nm.(RootModel)
	sel, ok = m.inlinePopup.Selected()
	require.True(t, ok)
	assert.Equal(t, "r2", sel.ID)

	// Enter emits InlineResultSelectedMsg; handle it to send and clear composer.
	nm, enterCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = nm.(RootModel)
	require.NotNil(t, enterCmd)
	nm, sendCmd := m.Update(enterCmd())
	m = nm.(RootModel)
	require.NotNil(t, sendCmd)
	for _, msg := range unpackBatch(sendCmd) {
		if msg != nil {
			m.Update(msg)
		}
	}

	assert.Nil(t, m.inlinePopup)
	assert.Equal(t, "", m.chat.ComposerValue())
	assert.Equal(t, 0, m.chat.ReplyToMsgID())
	require.Len(t, owner.sent, 1)
	assert.Equal(t, inlineCall{
		chatID:       42,
		queryID:      777,
		resultID:     "r2",
		replyToMsgID: 99,
		topicID:      7,
	}, owner.sent[0])
}

func TestInlineBotFlow_NonInlineUserStaysClosedAndEscClosesWithoutLeavingInsert(t *testing.T) {
	base := newOwnerStub(store.NewMemory())
	owner := &inlineOwnerStub{
		ownerStub: base,
		queryFn: func(_ context.Context, _ int64, bot, _ string, _ string) (domain.InlineBotResults, error) {
			if bot == "alice" {
				return domain.InlineBotResults{BotUsername: "alice", NotInlineBot: true}, nil
			}
			return domain.InlineBotResults{
				QueryID:     55,
				BotUsername: bot,
				Results:     []domain.InlineBotResult{{ID: "x", Type: "article", Title: "Result"}},
			}, nil
		},
	}
	m := newInlineRoot(t, owner)
	m.chat.SetComposerValue("@alice hi")
	_ = m.syncInlinePopup()
	nm, next := m.Update(inlineDebounceMsg{seq: m.inlineQuerySeq, chatID: 42, bot: "alice", query: "hi"})
	m = nm.(RootModel)
	nm, _ = m.Update(next())
	m = nm.(RootModel)

	assert.Nil(t, m.inlinePopup)
	assert.False(t, m.inlineKnownBots["alice"])
	// Subsequent edits with @alice do not schedule another debounce.
	m.chat.SetComposerValue("@alice how are you")
	assert.Nil(t, m.syncInlinePopup())

	// Esc closes an open popup while keeping Insert mode active.
	m.inlinePopup = components.NewInlinePopup("gif", "dog")
	nm, escCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = nm.(RootModel)
	require.NotNil(t, escCmd)
	for _, msg := range unpackBatch(escCmd) {
		if msg != nil {
			nm, _ = m.Update(msg)
			m = nm.(RootModel)
		}
	}
	assert.Nil(t, m.inlinePopup)
	assert.Equal(t, keys.ModeInsert, m.vimState.Mode)
}

func TestInlineBotGallery_GridNavThumbsAndSend(t *testing.T) {
	base := newOwnerStub(store.NewMemory())
	owner := &inlineOwnerStub{
		ownerStub: base,
		queryFn: func(_ context.Context, _ int64, bot, query, _ string) (domain.InlineBotResults, error) {
			return domain.InlineBotResults{
				QueryID:     900,
				BotUsername: bot,
				Gallery:     true,
				Results: []domain.InlineBotResult{
					{ID: "g1", Type: "gif", HasThumb: true},
					{ID: "g2", Type: "gif", HasThumb: true},
					{ID: "g3", Type: "gif", HasThumb: true},
					{ID: "g4", Type: "gif", HasThumb: true},
					{ID: "g5", Type: "gif", HasThumb: true},
					{ID: "g6", Type: "gif", HasThumb: true},
				},
			}, nil
		},
	}
	m := newInlineRoot(t, owner)
	// Width 100 -> chatBoxW ~70 -> 4 columns.
	m.chat.SetComposerValue("@gif dance")
	_ = m.syncInlinePopup()
	nm, next := m.Update(inlineDebounceMsg{seq: m.inlineQuerySeq, chatID: 42, bot: "gif", query: "dance"})
	m = nm.(RootModel)
	nm, _ = m.Update(next())
	m = nm.(RootModel)

	require.NotNil(t, m.inlinePopup)
	assert.True(t, m.inlinePopup.IsGallery())
	assert.Equal(t, 4, m.inlinePopup.GridCols())

	// Populate a thumbnail into cell 5 (g6).
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	nm, _ = m.Update(inlineThumbReadyMsg{queryID: 900, resultID: "g6", img: img})
	m = nm.(RootModel)
	assert.NotNil(t, m.inlineThumbs["900:g6"])

	// Navigate 2D: right (0->1), down (1->5), left (5->4), up (4->0), right (0->1), down (1->5).
	for _, code := range []rune{tea.KeyRight, tea.KeyDown, tea.KeyLeft, tea.KeyUp, tea.KeyRight, tea.KeyDown} {
		nm, _ = m.Update(tea.KeyPressMsg{Code: code})
		m = nm.(RootModel)
	}
	sel, ok := m.inlinePopup.Selected()
	require.True(t, ok)
	assert.Equal(t, "g6", sel.ID)

	// View renders without panicking and shows gallery counter.
	view := m.inlinePopupView("base", 30, 70)
	assert.Contains(t, view, "6/6")
	assert.Contains(t, view, "#6 · GIF")

	// Enter sends g6.
	nm, enterCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = nm.(RootModel)
	require.NotNil(t, enterCmd)
	nm, sendCmd := m.Update(enterCmd())
	m = nm.(RootModel)
	for _, msg := range unpackBatch(sendCmd) {
		if msg != nil {
			m.Update(msg)
		}
	}
	require.Len(t, owner.sent, 1)
	assert.Equal(t, "g6", owner.sent[0].resultID)
}

func TestInlineBotGallery_KittyWaitsForTransmitAndSequencesDelete(t *testing.T) {
	base := newOwnerStub(store.NewMemory())
	owner := &inlineOwnerStub{
		ownerStub: base,
		queryFn: func(_ context.Context, _ int64, bot, _ string, _ string) (domain.InlineBotResults, error) {
			return domain.InlineBotResults{
				QueryID:     901,
				BotUsername: bot,
				Gallery:     true,
				Results: []domain.InlineBotResult{
					{ID: "g1", Type: "gif", HasThumb: true},
					{ID: "g2", Type: "gif", HasThumb: true},
				},
			}, nil
		},
	}
	m := newInlineRoot(t, owner).WithImageMode(media.ModeKitty)
	m.chat.SetComposerValue("@gif hi")
	_ = m.syncInlinePopup()
	nm, next := m.Update(inlineDebounceMsg{seq: m.inlineQuerySeq, chatID: 42, bot: "gif", query: "hi"})
	m = nm.(RootModel)
	require.NotNil(t, next)

	nm, loadCmd := m.Update(next())
	m = nm.(RootModel)
	require.NotNil(t, loadCmd)
	seqMsg := loadCmd()
	_, isBatch := seqMsg.(tea.BatchMsg)
	assert.False(t, isBatch, "clear and update must be sequenced, not batched")
	v := reflect.ValueOf(seqMsg)
	require.Equal(t, reflect.Slice, v.Kind(), "clear and update must return tea.Sequence")
	require.Equal(t, cmdType, v.Type().Elem())
	require.Equal(t, 2, v.Len())
	firstMsg, ok := v.Index(0).Interface().(tea.Cmd)().(tea.RawMsg)
	require.True(t, ok, "first sequenced step must emit DeleteSeq via tea.Raw")
	assert.Contains(t, firstMsg.Msg.(string), "a=d")

	// Deliver decoded thumbnail for g1 (cell 0). Placeholders must not be emitted yet.
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	img.Set(0, 0, color.RGBA{0, 255, 0, 255})
	nm, encCmd := m.Update(inlineThumbReadyMsg{queryID: 901, resultID: "g1", img: img})
	m = nm.(RootModel)
	require.NotNil(t, encCmd)
	viewBefore := m.inlinePopupView("base", 30, 70)
	assert.NotContains(t, viewBefore, string(kitty.Placeholder), "must not paint placeholder before transmit")
	assert.Contains(t, viewBefore, "…")

	// Run encode command -> inlineThumbEncodedMsg -> returns sequence of Raw(a=T) then inlineThumbTransmittedMsg.
	encMsg, ok := encCmd().(inlineThumbEncodedMsg)
	require.True(t, ok)
	assert.Contains(t, encMsg.seq, "a=T")
	nm, txCmd := m.Update(encMsg)
	m = nm.(RootModel)
	require.NotNil(t, txCmd)
	txSeq := txCmd()
	tv := reflect.ValueOf(txSeq)
	require.Equal(t, reflect.Slice, tv.Kind())
	require.Equal(t, 2, tv.Len())
	rawTx, ok := tv.Index(0).Interface().(tea.Cmd)().(tea.RawMsg)
	require.True(t, ok)
	assert.Contains(t, rawTx.Msg.(string), "a=T")
	assert.NotContains(t, m.inlinePopupView("base", 30, 70), string(kitty.Placeholder))

	doneMsg, ok := tv.Index(1).Interface().(tea.Cmd)().(inlineThumbTransmittedMsg)
	require.True(t, ok)
	nm, _ = m.Update(doneMsg)
	m = nm.(RootModel)
	assert.Contains(t, m.inlinePopupView("base", 30, 70), string(kitty.Placeholder), "must paint placeholder after transmit")

	// Moving cursor within the same page must not delete or re-encode cell 0.
	nm, moveCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = nm.(RootModel)
	for _, msg := range unpackBatch(moveCmd) {
		if raw, ok := msg.(tea.RawMsg); ok {
			assert.NotContains(t, raw.Msg.(string), "a=d", "moving within the same page must not delete cell 0")
		}
		if enc, ok := msg.(inlineThumbEncodedMsg); ok {
			assert.NotEqual(t, 0, enc.cell, "moving within the same page must not re-encode cell 0")
		}
	}
	assert.Equal(t, "901:g1", m.inlineTransmitted[0])
}

func TestHandleInlineThumbReady_CapsMemoryCache(t *testing.T) {
	base := newOwnerStub(store.NewMemory())
	owner := &inlineOwnerStub{ownerStub: base}
	m := newInlineRoot(t, owner).WithImageMode(media.ModeKitty)
	m.inlinePopup = components.NewInlinePopup("gif", "cat")
	m.inlinePopup.SetResults(domain.InlineBotResults{
		QueryID:     950,
		BotUsername: "gif",
		Gallery:     true,
		Results: []domain.InlineBotResult{
			{ID: "keep0", Type: "gif", HasThumb: true},
		},
	})
	m.inlineThumbs = make(map[string]image.Image)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	m.inlineThumbs["950:keep0"] = img
	for i := 0; i < inlineThumbMemCap+10; i++ {
		m, _ = m.handleInlineThumbReady(inlineThumbReadyMsg{
			queryID:  950,
			resultID: fmt.Sprintf("old-%d", i),
			img:      img,
		})
	}
	assert.LessOrEqual(t, len(m.inlineThumbs), inlineThumbMemCap)
	assert.NotNil(t, m.inlineThumbs["950:keep0"], "visible page thumb must be preserved")
}

func unpackBatch(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if bm, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range bm {
			out = append(out, unpackBatch(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}
