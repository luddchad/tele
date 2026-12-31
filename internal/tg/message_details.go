package tg

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/tg"
	"github.com/sorokin-vladimir/tele/internal/domain"
)

// GetMessageDetails fetches the peers who reacted to msgID and (for groups /
// supergroups) the members who have read it. Non-fatal API errors (e.g. large
// groups, expired read receipts, unavailable reaction list) are turned into
// empty lists or ReadByErr rather than failing the whole modal.
func (c *GotdClient) GetMessageDetails(ctx context.Context, peer domain.Peer, msgID int, isOut bool) (domain.MessageDetails, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return domain.MessageDetails{}, err
	}
	details := domain.MessageDetails{
		ChatID: peer.ID,
		MsgID:  msgID,
	}

	inputPeer := peerToInput(peer)
	_ = WithRetry(ctx, func() error {
		res, rerr := api.MessagesGetMessageReactionsList(ctx, &tg.MessagesGetMessageReactionsListRequest{
			Peer:  inputPeer,
			ID:    msgID,
			Limit: 100,
		})
		if rerr != nil {
			return rerr
		}
		details.TotalReacts = res.Count
		userNames := make(map[int64]string, len(res.Users))
		userUsernames := make(map[int64]string, len(res.Users))
		for _, u := range res.Users {
			user, ok := u.(*tg.User)
			if !ok {
				continue
			}
			name := strings.TrimSpace(user.FirstName + " " + user.LastName)
			if name == "" {
				name = fmt.Sprintf("User %d", user.ID)
			}
			userNames[user.ID] = name
			userUsernames[user.ID] = user.Username
			c.senderNames.put(user.ID, name)
		}
		chatNames := buildChatNameMap(res.Chats)
		for _, r := range res.Reactions {
			pid := peerIDFromPeer(r.PeerID)
			entry := domain.MessageReactionEntry{
				UserID:   pid,
				Name:     userNames[pid],
				Username: userUsernames[pid],
				Date:     time.Unix(int64(r.Date), 0),
			}
			if entry.Name == "" {
				if cn := chatNames[pid]; cn != "" {
					entry.Name = cn
				} else if pid != 0 {
					entry.Name = fmt.Sprintf("User %d", pid)
				} else {
					entry.Name = "Anonymous"
				}
			}
			switch rx := r.Reaction.(type) {
			case *tg.ReactionEmoji:
				entry.Emoji = domain.EmojiPresentation(rx.Emoticon)
			case *tg.ReactionCustomEmoji:
				entry.Emoji = "✦"
			default:
				entry.Emoji = "·"
			}
			details.Reactions = append(details.Reactions, entry)
		}
		return nil
	})

	if peer.IsGroup() {
		var readErr error
		readErr = WithRetry(ctx, func() error {
			res, rerr := api.MessagesGetMessageReadParticipants(ctx, &tg.MessagesGetMessageReadParticipantsRequest{
				Peer:  inputPeer,
				MsgID: msgID,
			})
			if rerr != nil {
				return rerr
			}
			for _, rp := range res {
				name := c.senderNames.get(rp.UserID)
				details.ReadBy = append(details.ReadBy, domain.ReadReceipt{
					UserID: rp.UserID,
					Name:   name,
					Date:   time.Unix(int64(rp.Date), 0),
				})
			}
			return nil
		})
		if readErr != nil {
			details.ReadByErr = friendlyReadByErr(readErr, isOut)
		}
	} else if peer.IsChannel() {
		details.ReadByErr = "Read receipts are not available in broadcast channels"
	} else {
		details.ReadByErr = "Use ✓✓ ticks for private chats"
	}

	return details, nil
}

func friendlyReadByErr(err error, isOut bool) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "USER_PRIVACY_RESTRICTED"):
		return "Hidden by read-receipt privacy settings"
	case strings.Contains(msg, "CHAT_ID_INVALID"), strings.Contains(msg, "MSG_ID_INVALID"):
		return "Read receipts unavailable for this message"
	case strings.Contains(msg, "MESSAGE_ID_INVALID"):
		return "Read receipts expired or unavailable"
	case !isOut:
		return "Seen-by is only shown for your own messages in small groups"
	default:
		return "Unavailable (group too large or receipts expired)"
	}
}
