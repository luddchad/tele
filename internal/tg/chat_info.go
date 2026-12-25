package tg

import (
	"context"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// GetChatInfo fetches metadata (description, member/online counts, invite link,
// and members when accessible) for a group, supergroup, or channel.
func (c *GotdClient) GetChatInfo(ctx context.Context, peer domain.Peer) (domain.ChatInfo, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return domain.ChatInfo{}, err
	}
	var info domain.ChatInfo
	err = WithRetry(ctx, func() error {
		if isChannelPeer(peer) {
			full, err := api.ChannelsGetFullChannel(ctx, inputChannel(peer))
			if err != nil {
				c.log.Error("ChannelsGetFullChannel failed", zap.Int64("peer_id", peer.ID), zap.Error(err))
				return err
			}
			info = parseChannelFullInfo(peer, full)
			return nil
		}
		full, err := api.MessagesGetFullChat(ctx, peer.ID)
		if err != nil {
			c.log.Error("MessagesGetFullChat failed", zap.Int64("peer_id", peer.ID), zap.Error(err))
			return err
		}
		info = parseChatFullInfo(peer, full)
		return nil
	})
	if err != nil {
		return domain.ChatInfo{}, err
	}
	if isChannelPeer(peer) {
		// Broadcast channels forbid participant listing; ignore errors best-effort.
		if members, merr := c.GetParticipants(ctx, peer); merr == nil {
			info.Members = members
		}
	}
	return info, nil
}

func parseChannelFullInfo(peer domain.Peer, full *tg.MessagesChatFull) domain.ChatInfo {
	info := domain.ChatInfo{ChatID: peer.ID, PeerType: peer.Type}
	if full == nil {
		return info
	}
	for _, cc := range full.Chats {
		if ch, ok := cc.(*tg.Channel); ok && ch.ID == peer.ID {
			info.Title = ch.Title
			info.Username = ch.Username
			info.IsForum = ch.Forum
			if ch.Megagroup {
				info.PeerType = domain.PeerSuperGroup
			} else if ch.Broadcast {
				info.PeerType = domain.PeerChannel
			}
			break
		}
	}
	if cf, ok := full.FullChat.(*tg.ChannelFull); ok {
		info.Description = cf.About
		info.MembersCount = cf.ParticipantsCount
		info.OnlineCount = cf.OnlineCount
		if inv, ok := cf.ExportedInvite.(*tg.ChatInviteExported); ok {
			info.InviteLink = inv.Link
		}
	}
	return info
}

func parseChatFullInfo(peer domain.Peer, full *tg.MessagesChatFull) domain.ChatInfo {
	info := domain.ChatInfo{ChatID: peer.ID, PeerType: peer.Type}
	if full == nil {
		return info
	}
	for _, cc := range full.Chats {
		if ch, ok := cc.(*tg.Chat); ok && ch.ID == peer.ID {
			info.Title = ch.Title
			info.MembersCount = ch.ParticipantsCount
			break
		}
	}
	info.Members = buildChatMembers(full.Users)
	if cf, ok := full.FullChat.(*tg.ChatFull); ok {
		info.Description = cf.About
		if inv, ok := cf.ExportedInvite.(*tg.ChatInviteExported); ok {
			info.InviteLink = inv.Link
		}
		if cp, ok := cf.Participants.(*tg.ChatParticipants); ok && len(cp.Participants) > 0 {
			info.MembersCount = len(cp.Participants)
		}
	}
	if info.MembersCount == 0 {
		info.MembersCount = len(info.Members)
	}
	return info
}
