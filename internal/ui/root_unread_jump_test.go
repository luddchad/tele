package ui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

func TestChatList_JumpNextUnread_WrapsAndChecksAllBadges(t *testing.T) {
	cl := screens.NewChatListModel()
	cl.SetSize(40, 10)
	cl.SetWindow(0, 5, []project.ChatRow{
		{ID: 1, Title: "Read1"},
		{ID: 2, Title: "Unread", Unread: 3},
		{ID: 3, Title: "Read2"},
		{ID: 4, Title: "Marked", UnreadMark: true},
		{ID: 5, Title: "Mention", Mentions: 1},
	})
	cl.SetCursor(0)

	require.True(t, cl.JumpNextUnread())
	assert.Equal(t, 1, cl.Cursor())
	require.True(t, cl.JumpNextUnread())
	assert.Equal(t, 3, cl.Cursor())
	require.True(t, cl.JumpNextUnread())
	assert.Equal(t, 4, cl.Cursor())
	require.True(t, cl.JumpNextUnread())
	assert.Equal(t, 1, cl.Cursor())
}

func TestChatList_JumpNextUnread_None(t *testing.T) {
	cl := screens.NewChatListModel()
	cl.SetWindow(0, 2, []project.ChatRow{
		{ID: 1, Title: "A"},
		{ID: 2, Title: "B"},
	})
	assert.False(t, cl.JumpNextUnread())
}

func TestTopicList_JumpNextUnread_Wraps(t *testing.T) {
	tl := screens.NewTopicListModel(100, "Forum")
	tl.SetWindow(0, 3, []project.TopicRow{
		{ID: 1, Title: "General"},
		{ID: 2, Title: "Dev", Unread: 2},
		{ID: 3, Title: "Random", Reactions: 1},
	})
	tl.SetCursor(0)

	require.True(t, tl.JumpNextUnread())
	assert.Equal(t, 1, tl.Cursor())
	require.True(t, tl.JumpNextUnread())
	assert.Equal(t, 2, tl.Cursor())
	require.True(t, tl.JumpNextUnread())
	assert.Equal(t, 1, tl.Cursor())
}

func TestRoot_FetchThenReadMentions_CapturesIDsBeforeReading(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Group", Peer: domain.Peer{ID: 1, Type: domain.PeerGroup}, UnreadMentionsCount: 2})
	o := newOwnerStub(st)
	o.unreadMentions = []int{10, 20}
	m := newRootInternal(st, 50).WithOwner(o).WithScreen(ScreenMain)

	nm, cmd := m.Update(screens.OpenChatMsg{ChatID: 1, Title: "Group"})
	m = nm.(RootModel)
	runCmdTree(cmd)

	m, cmd = m.handleChatDelta(&project.HistoryDelta{
		Kind: project.HistoryReset,
		Contents: project.HistoryContents{
			ChatID:         1,
			IsGroup:        true,
			UnreadMentions: 2,
			Messages: []domain.Message{
				{ID: 5, ChatID: 1, Text: "hi", Date: time.Unix(1, 0)},
				{ID: 10, ChatID: 1, Text: "@me first", Date: time.Unix(2, 0)},
				{ID: 20, ChatID: 1, Text: "@me second", Date: time.Unix(3, 0)},
			},
		},
	})
	o.calls = nil
	direct := m.fetchThenReadMentionsCmd(domain.HistoryKey{ChatID: 1})
	require.NotNil(t, direct)
	got := direct()
	l, ok := got.(unreadMentionsLoadedMsg)
	require.True(t, ok, "expected unreadMentionsLoadedMsg, got %T", got)
	assert.Equal(t, []int{10, 20}, l.ids)
	require.Len(t, o.calls, 2)
	assert.Equal(t, "UnreadMentions", o.calls[0].name)
	assert.Equal(t, "ReadMentions", o.calls[1].name)

	m, _ = m.handleUnreadMentionsLoaded(l)
	assert.Equal(t, []int{10, 20}, m.unreadMentionIDs)

	// Cycle through captured mentions with handleJumpUnread.
	m, _ = m.handleJumpUnread()
	assert.Equal(t, 10, m.chat.SelectedMessageID())
	m, _ = m.handleJumpUnread()
	assert.Equal(t, 20, m.chat.SelectedMessageID())
	m, _ = m.handleJumpUnread()
	assert.Equal(t, 10, m.chat.SelectedMessageID())
}

func TestRoot_JumpUnread_FallbackToMentionedThenUnread(t *testing.T) {
	_, m := openTestChat(t, project.HistoryContents{
		IsGroup:        true,
		ReadInboxMaxID: 10,
		Messages: []domain.Message{
			{ID: 5, ChatID: 1, Text: "read", Date: time.Unix(1, 0)},
			{ID: 12, ChatID: 1, Text: "unread 1", Date: time.Unix(2, 0)},
			{ID: 15, ChatID: 1, Text: "unread @me", Mentioned: true, Date: time.Unix(3, 0)},
		},
	})
	m, _ = m.handleJumpUnread()
	assert.Equal(t, 15, m.chat.SelectedMessageID())

	// Without mentions, falls back to first unread (ID > ReadInboxMaxID).
	_, m2 := openTestChat(t, project.HistoryContents{
		IsGroup:        true,
		ReadInboxMaxID: 10,
		Messages: []domain.Message{
			{ID: 5, ChatID: 1, Text: "read", Date: time.Unix(1, 0)},
			{ID: 12, ChatID: 1, Text: "unread 1", Date: time.Unix(2, 0)},
			{ID: 15, ChatID: 1, Text: "unread 2", Date: time.Unix(3, 0)},
		},
	})
	m2, _ = m2.handleJumpUnread()
	assert.Equal(t, 12, m2.chat.SelectedMessageID())
}
