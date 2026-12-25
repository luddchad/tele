package core

import (
	"context"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
)

// GetChatInfo fetches full metadata for a group, supergroup, or channel,
// filling missing basic fields from the stored chat row.
func (o *Owner) GetChatInfo(ctx context.Context, chatID int64) (domain.ChatInfo, error) {
	chat, ok := o.state.Store().GetChat(chatID)
	if !ok {
		return domain.ChatInfo{}, &telerr.Error{Kind: telerr.PeerNotFound, Op: "chat info"}
	}
	info, err := o.client.GetChatInfo(ctx, chat.Peer)
	if err != nil {
		return domain.ChatInfo{}, err
	}
	if info.ChatID == 0 {
		info.ChatID = chat.ID
	}
	if info.Title == "" {
		info.Title = chat.Title
	}
	if info.Username == "" {
		info.Username = chat.Username
	}
	if info.PeerType == 0 {
		info.PeerType = chat.Peer.Type
	}
	info.IsMuted = chat.IsMuted
	info.IsForum = info.IsForum || chat.IsForum
	return info, nil
}

func (s *seat) GetChatInfo(ctx context.Context, chatID int64) (domain.ChatInfo, error) {
	return s.Owner.GetChatInfo(ctx, chatID)
}
