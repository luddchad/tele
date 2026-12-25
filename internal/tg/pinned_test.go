package tg

import (
	"context"
	"testing"
	"time"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/store"
)

func TestBuildPinnedSearchRequest(t *testing.T) {
	peer := &tg.InputPeerChannel{ChannelID: 123, AccessHash: 456}
	req := buildPinnedSearchRequest(peer, 0, 50)
	_, ok := req.Filter.(*tg.InputMessagesFilterPinned)
	require.True(t, ok, "filter must be InputMessagesFilterPinned")
	assert.Equal(t, 50, req.Limit)
	assert.Equal(t, "", req.Q)
	_, hasTop := req.GetTopMsgID()
	assert.False(t, hasTop, "non-topic request must omit TopMsgID")

	topicReq := buildPinnedSearchRequest(peer, 77, 25)
	top, hasTop := topicReq.GetTopMsgID()
	assert.True(t, hasTop)
	assert.Equal(t, 77, top)
	assert.Equal(t, 25, topicReq.Limit)
}

func TestParsePinnedMessages_PreservesNewestFirstOrder(t *testing.T) {
	res := &tg.MessagesChannelMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 20, Date: 1700000200, Message: "newer pin", PeerID: &tg.PeerChannel{ChannelID: 123}},
			&tg.Message{ID: 10, Date: 1700000100, Message: "older pin", PeerID: &tg.PeerChannel{ChannelID: 123}},
		},
		Users: []tg.UserClass{
			&tg.User{ID: 1, FirstName: "Alice"},
		},
		Chats: []tg.ChatClass{
			&tg.Channel{ID: 123, Title: "Club"},
		},
	}
	msgs := parsePinnedMessages(res, 123)
	require.Len(t, msgs, 2)
	assert.Equal(t, 20, msgs[0].ID)
	assert.Equal(t, "newer pin", msgs[0].Text)
	assert.Equal(t, int64(123), msgs[0].ChatID)
	assert.Equal(t, 10, msgs[1].ID)
	assert.Equal(t, "older pin", msgs[1].Text)
}

func TestDispatcher_PinnedUpdatesEmitEventPinnedChanged(t *testing.T) {
	must := make(chan store.Event, 4)
	drop := make(chan store.Event, 4)
	d := tg.NewUpdateDispatcher()
	setupDispatcher(&d, must, drop, zap.NewNop(), func(int) bool { return false }, newNameCache(), time.Now)

	err := d.Handle(context.Background(), &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdatePinnedMessages{Peer: &tg.PeerChat{ChatID: 42}, Messages: []int{5}, Pts: 1, PtsCount: 1},
			&tg.UpdatePinnedChannelMessages{ChannelID: 99, Messages: []int{8}, Pts: 2, PtsCount: 1},
		},
	})
	require.NoError(t, err)

	evt1 := <-must
	assert.Equal(t, store.EventPinnedChanged, evt1.Kind)
	assert.Equal(t, int64(42), evt1.ChatID)

	evt2 := <-must
	assert.Equal(t, store.EventPinnedChanged, evt2.Kind)
	assert.Equal(t, int64(99), evt2.ChatID)
}
