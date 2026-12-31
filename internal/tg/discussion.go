package tg

import (
	"context"
	"fmt"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
)

// DiscussionResult is Telegram's answer to opening a channel post's comment
// thread: the linked discussion supergroup (with address hash), the root
// forwarded post message ID inside that supergroup, and the first page of
// comments (oldest first).
type DiscussionResult struct {
	Chat      domain.Chat
	RootMsgID int
	RootPost  domain.Message
	Comments  []domain.Message
	HasMore   bool
}

// GetDiscussion resolves the linked discussion thread for a channel post and
// loads the newest page of comments.
func (c *GotdClient) GetDiscussion(ctx context.Context, peer domain.Peer, msgID int, limit int) (DiscussionResult, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return DiscussionResult{}, err
	}
	var out DiscussionResult
	err = WithRetry(ctx, func() error {
		res, rerr := api.MessagesGetDiscussionMessage(ctx, &tg.MessagesGetDiscussionMessageRequest{
			Peer:  peerToInput(peer),
			MsgID: msgID,
		})
		if rerr != nil {
			c.log.Error("MessagesGetDiscussionMessage failed", zap.Int64("peer_id", peer.ID), zap.Int("msg_id", msgID), zap.Error(rerr))
			return rerr
		}
		if len(res.Messages) == 0 {
			return &telerr.Error{Kind: telerr.NotFound, Op: "discussion", Detail: "no comments thread for this post"}
		}

		// Lowest message ID in res.Messages is the root forwarded channel post.
		rootRaw := res.Messages[0]
		rootID := messageID(rootRaw)
		for _, raw := range res.Messages[1:] {
			if id := messageID(raw); id != 0 && (rootID == 0 || id < rootID) {
				rootID = id
				rootRaw = raw
			}
		}
		discPeerID := peerIDFromPeer(messagePeer(rootRaw))
		var discChat domain.Chat
		foundChat := false
		for _, ch := range res.Chats {
			switch v := ch.(type) {
			case *tg.Channel:
				if v.ID == discPeerID {
					discChat, foundChat = convertChannel(v)
				}
			case *tg.Chat:
				if v.ID == discPeerID {
					discChat, foundChat = convertGroupChat(v)
				}
			}
			if foundChat {
				break
			}
		}
		if !foundChat {
			return &telerr.Error{Kind: telerr.NotFound, Op: "discussion", Detail: fmt.Sprintf("discussion group %d not returned", discPeerID)}
		}
		parsedRoots := convertMessages([]tg.MessageClass{rootRaw}, res.Users, res.Chats, func(tg.MessageClass) int64 { return discChat.ID })
		var rootPost domain.Message
		if len(parsedRoots) > 0 {
			rootPost = parsedRoots[0]
		}
		out = DiscussionResult{
			Chat:      discChat,
			RootMsgID: rootID,
			RootPost:  rootPost,
		}
		return nil
	})
	if err != nil {
		return DiscussionResult{}, err
	}

	if limit <= 0 {
		limit = 30
	}
	comments, err := c.GetReplies(ctx, out.Chat.Peer, out.RootMsgID, 0, limit)
	if err != nil {
		return DiscussionResult{}, err
	}
	out.Comments = comments
	out.HasMore = len(comments) >= limit
	return out, nil
}
