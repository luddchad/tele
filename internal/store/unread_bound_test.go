package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestApplyUnreadMessage_FoldsBeyondCapAndKeepsCount(t *testing.T) {
	s := NewMemory().(*SQLiteStore)
	s.SetChat(domain.Chat{ID: 10, Title: "Busy", ReadInboxMaxID: 0})

	total := maxTrackedUnreadIDs + 200
	for id := 1; id <= total; id++ {
		require.True(t, s.ApplyUnreadMessage(10, id))
	}
	assert.False(t, s.ApplyUnreadMessage(10, 1))
	assert.False(t, s.ApplyUnreadMessage(10, total))

	s.mu.Lock()
	trackedLen := len(s.unreadMsgs[10])
	floor := s.unreadFloor[10]
	s.mu.Unlock()
	assert.LessOrEqual(t, trackedLen, maxTrackedUnreadIDs)
	assert.Greater(t, floor, 0)

	c, ok := s.GetChat(10)
	require.True(t, ok)
	assert.Equal(t, total, c.UnreadCount)
}

func TestTopicCounter_FoldsBeyondCapAndKeepsCount(t *testing.T) {
	var c topicCounter
	total := maxTrackedUnreadIDs + 200
	got := 0
	for id := 1; id <= total; id++ {
		got = c.add(id)
	}
	assert.Equal(t, total, got)
	assert.LessOrEqual(t, len(c.seen), maxTrackedUnreadIDs)
	assert.Equal(t, total, c.add(1), "replaying folded ID must not inflate count")
}
