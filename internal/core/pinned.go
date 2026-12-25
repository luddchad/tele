package core

import (
	"context"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
)

const defaultPinnedLimit = 50

// PinnedMessages fetches up to defaultPinnedLimit pinned messages for the chat
// or forum topic named by h, newest first.
func (o *Owner) PinnedMessages(ctx context.Context, h domain.HistoryKey) ([]domain.Message, error) {
	chat, ok := o.state.Store().GetChat(h.ChatID)
	if !ok {
		return nil, &telerr.Error{Kind: telerr.PeerNotFound, Op: "pinned messages"}
	}
	return o.client.GetPinnedMessages(ctx, chat.Peer, h.TopicID, defaultPinnedLimit)
}

func (s *seat) PinnedMessages(ctx context.Context, h domain.HistoryKey) ([]domain.Message, error) {
	return s.Owner.PinnedMessages(ctx, h)
}
