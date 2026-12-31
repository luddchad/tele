package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
)

func TestConvertWrittenMessage_CommentsReplies(t *testing.T) {
	raw := &tg.Message{
		ID:      10,
		Message: "release post",
		Date:    1700000000,
	}
	raw.SetReplies(tg.MessageReplies{Comments: true, Replies: 7})
	msg := convertWrittenMessage(raw, 100)
	assert.True(t, msg.CommentsEnabled)
	assert.Equal(t, 7, msg.CommentCount)

	// Non-comment thread (e.g. basic replies) must not set CommentsEnabled.
	raw2 := &tg.Message{ID: 11, Message: "hi", Date: 1700000000}
	raw2.SetReplies(tg.MessageReplies{Comments: false, Replies: 3})
	msg2 := convertWrittenMessage(raw2, 100)
	assert.False(t, msg2.CommentsEnabled)
	assert.Equal(t, 0, msg2.CommentCount)
}
