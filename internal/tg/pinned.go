package tg

import (
	"context"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// GetPinnedMessages fetches up to limit pinned messages for peer (and one
// forum topic when topicID is non-zero), returned newest first.
func (c *GotdClient) GetPinnedMessages(ctx context.Context, peer domain.Peer, topicID, limit int) ([]domain.Message, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	var msgs []domain.Message
	err = WithRetry(ctx, func() error {
		req := buildPinnedSearchRequest(peerToInput(peer), topicID, limit)
		res, err := api.MessagesSearch(ctx, req)
		if err != nil {
			c.log.Error("pinned messages fetch failed", zap.Int64("peer_id", peer.ID), zap.Int("topic", topicID), zap.Error(err))
			return err
		}
		msgs = parsePinnedMessages(res, peer.ID)
		for _, m := range msgs {
			c.senderNames.put(m.SenderID, m.SenderName)
		}
		return nil
	})
	return msgs, err
}

func buildPinnedSearchRequest(peer tg.InputPeerClass, topicID, limit int) *tg.MessagesSearchRequest {
	req := &tg.MessagesSearchRequest{
		Peer:   peer,
		Q:      "",
		Filter: &tg.InputMessagesFilterPinned{},
		Limit:  limit,
	}
	if topicID != 0 {
		req.SetTopMsgID(topicID)
	}
	return req
}

func parsePinnedMessages(res tg.MessagesMessagesClass, chatID int64) []domain.Message {
	rawMsgs, rawUsers, rawChats, ok := unpackMessages(res)
	if !ok {
		return nil
	}
	return convertMessages(rawMsgs, rawUsers, rawChats, func(tg.MessageClass) int64 { return chatID })
}
