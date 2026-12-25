package tg

import (
	"context"
	"sort"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// GetUnreadMentions fetches up to limit unread mention message IDs for peer
// (scoped to one forum topic when topicID is non-zero), returned oldest first.
func (c *GotdClient) GetUnreadMentions(ctx context.Context, peer domain.Peer, topicID, limit int) ([]int, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	var ids []int
	err = WithRetry(ctx, func() error {
		req := buildUnreadMentionsRequest(peerToInput(peer), topicID, limit)
		res, err := api.MessagesGetUnreadMentions(ctx, req)
		if err != nil {
			c.log.Error("unread mentions fetch failed", zap.Int64("peer_id", peer.ID), zap.Int("topic", topicID), zap.Error(err))
			return err
		}
		ids = parseUnreadMentionIDs(res)
		return nil
	})
	return ids, err
}

func buildUnreadMentionsRequest(peer tg.InputPeerClass, topicID, limit int) *tg.MessagesGetUnreadMentionsRequest {
	req := &tg.MessagesGetUnreadMentionsRequest{
		Peer:  peer,
		Limit: limit,
	}
	if topicID != 0 {
		req.SetTopMsgID(topicID)
	}
	return req
}

func parseUnreadMentionIDs(res tg.MessagesMessagesClass) []int {
	rawMsgs, _, _, ok := unpackMessages(res)
	if !ok {
		return nil
	}
	ids := make([]int, 0, len(rawMsgs))
	for _, rm := range rawMsgs {
		if m, ok := rm.(interface{ GetID() int }); ok {
			if id := m.GetID(); id > 0 {
				ids = append(ids, id)
			}
		}
	}
	sort.Ints(ids)
	return ids
}
