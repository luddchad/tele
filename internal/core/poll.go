package core

import (
	"context"

	"github.com/sorokin-vladimir/tele/internal/telerr"
)

// VotePoll casts or retracts a vote in the poll message at (chatID, msgID).
// Passing an empty options slice retracts a non-quiz vote.
func (o *Owner) VotePoll(ctx context.Context, chatID int64, msgID int, options [][]byte) error {
	chat, ok := o.state.Store().GetChat(chatID)
	if !ok {
		return &telerr.Error{Kind: telerr.PeerNotFound, Op: "vote poll"}
	}
	updated, err := o.client.SendVote(ctx, chat.Peer, msgID, options)
	if err != nil {
		return err
	}
	if updated != nil && updated.ID != 0 {
		o.state.ApplyPollUpdate(updated.ID, updated)
	}
	return nil
}

func (s *seat) VotePoll(ctx context.Context, chatID int64, msgID int, options [][]byte) error {
	return s.Owner.VotePoll(ctx, chatID, msgID, options)
}
