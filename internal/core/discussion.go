package core

import (
	"context"
	"crypto/rand"
	"encoding/binary"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func randomSendID() int64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 1
	}
	return int64(binary.LittleEndian.Uint64(buf[:]))
}

// GetDiscussion resolves a channel post's linked discussion supergroup,
// remembers its peer address for future comment fetches/sends, and returns the
// root post plus the newest page of comments.
func (o *Owner) GetDiscussion(ctx context.Context, chatID int64, msgID int, limit int) (domain.DiscussionThread, error) {
	peer, err := o.peer(chatID)
	if err != nil {
		return domain.DiscussionThread{}, err
	}
	res, err := o.client.GetDiscussion(ctx, peer, msgID, limit)
	if err != nil {
		return domain.DiscussionThread{}, err
	}
	o.state.RememberAddress(res.Chat.Peer)
	return domain.DiscussionThread{
		DiscussionChatID: res.Chat.ID,
		DiscussionTitle:  res.Chat.Title,
		RootMsgID:        res.RootMsgID,
		RootPost:         res.RootPost,
		Comments:         res.Comments,
		HasMore:          res.HasMore,
	}, nil
}

// GetDiscussionComments fetches older comments in a discussion thread.
func (o *Owner) GetDiscussionComments(ctx context.Context, discussionChatID int64, rootMsgID int, offsetID int, limit int) ([]domain.Message, error) {
	peer, err := o.peer(discussionChatID)
	if err != nil {
		return nil, err
	}
	return o.client.GetReplies(ctx, peer, rootMsgID, offsetID, limit)
}

// SendDiscussionComment sends a comment (optionally replying to a specific
// comment) inside a channel post's linked discussion thread.
func (o *Owner) SendDiscussionComment(ctx context.Context, discussionChatID int64, rootMsgID int, replyToMsgID int, text string, entities []domain.MessageEntity) (domain.Message, error) {
	peer, err := o.peer(discussionChatID)
	if err != nil {
		return domain.Message{}, err
	}
	return o.client.SendMessage(ctx, peer, text, replyToMsgID, rootMsgID, entities, randomSendID())
}

func (s *seat) GetDiscussion(ctx context.Context, chatID int64, msgID int, limit int) (domain.DiscussionThread, error) {
	return s.Owner.GetDiscussion(ctx, chatID, msgID, limit)
}

func (s *seat) GetDiscussionComments(ctx context.Context, discussionChatID int64, rootMsgID int, offsetID int, limit int) ([]domain.Message, error) {
	return s.Owner.GetDiscussionComments(ctx, discussionChatID, rootMsgID, offsetID, limit)
}

func (s *seat) SendDiscussionComment(ctx context.Context, discussionChatID int64, rootMsgID int, replyToMsgID int, text string, entities []domain.MessageEntity) (domain.Message, error) {
	return s.Owner.SendDiscussionComment(ctx, discussionChatID, rootMsgID, replyToMsgID, text, entities)
}
