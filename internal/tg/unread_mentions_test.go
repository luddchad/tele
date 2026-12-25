package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildUnreadMentionsRequest(t *testing.T) {
	peer := &tg.InputPeerChannel{ChannelID: 123, AccessHash: 456}
	req := buildUnreadMentionsRequest(peer, 0, 25)
	assert.Equal(t, 25, req.Limit)
	_, hasTopic := req.GetTopMsgID()
	assert.False(t, hasTopic)

	topicReq := buildUnreadMentionsRequest(peer, 77, 10)
	topID, hasTopic := topicReq.GetTopMsgID()
	assert.True(t, hasTopic)
	assert.Equal(t, 77, topID)
}

func TestParseUnreadMentionIDs_SortsOldestFirst(t *testing.T) {
	res := &tg.MessagesMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 42},
			&tg.Message{ID: 10},
			&tg.MessageEmpty{ID: 0},
			&tg.Message{ID: 25},
		},
	}
	ids := parseUnreadMentionIDs(res)
	require.Equal(t, []int{10, 25, 42}, ids)
}
