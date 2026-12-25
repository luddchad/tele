package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestParseChannelFullInfo(t *testing.T) {
	peer := domain.Peer{ID: 555, Type: domain.PeerChannel, AccessHash: 99}
	full := &tg.MessagesChatFull{
		Chats: []tg.ChatClass{
			&tg.Channel{ID: 555, Title: "News", Username: "news_chan", Broadcast: true},
		},
		FullChat: &tg.ChannelFull{
			About:             "Daily updates",
			ParticipantsCount: 1200,
			OnlineCount:       45,
			ExportedInvite:    &tg.ChatInviteExported{Link: "https://t.me/+abc"},
		},
	}
	info := parseChannelFullInfo(peer, full)
	assert.Equal(t, int64(555), info.ChatID)
	assert.Equal(t, "News", info.Title)
	assert.Equal(t, "news_chan", info.Username)
	assert.Equal(t, domain.PeerChannel, info.PeerType)
	assert.Equal(t, "Daily updates", info.Description)
	assert.Equal(t, 1200, info.MembersCount)
	assert.Equal(t, 45, info.OnlineCount)
	assert.Equal(t, "https://t.me/+abc", info.InviteLink)
}

func TestParseChatFullInfo_BasicGroup(t *testing.T) {
	peer := domain.Peer{ID: 42, Type: domain.PeerGroup}
	full := &tg.MessagesChatFull{
		Chats: []tg.ChatClass{
			&tg.Chat{ID: 42, Title: "Friends", ParticipantsCount: 2},
		},
		FullChat: &tg.ChatFull{
			About:          "Hangout",
			ExportedInvite: &tg.ChatInviteExported{Link: "https://t.me/+grp"},
			Participants: &tg.ChatParticipants{
				Participants: []tg.ChatParticipantClass{
					&tg.ChatParticipant{UserID: 1},
					&tg.ChatParticipant{UserID: 2},
				},
			},
		},
		Users: []tg.UserClass{
			&tg.User{ID: 1, FirstName: "Alice", Username: "alice"},
			&tg.User{ID: 2, FirstName: "Bob"},
		},
	}
	info := parseChatFullInfo(peer, full)
	assert.Equal(t, "Friends", info.Title)
	assert.Equal(t, "Hangout", info.Description)
	assert.Equal(t, 2, info.MembersCount)
	assert.Equal(t, "https://t.me/+grp", info.InviteLink)
	assert.Len(t, info.Members, 2)
}
