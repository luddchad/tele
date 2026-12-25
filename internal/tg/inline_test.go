package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertInlineBotResults(t *testing.T) {
	docRes := &tg.BotInlineMediaResult{
		ID:   "gif-1",
		Type: "gif",
	}
	docRes.SetDocument(&tg.Document{
		ID:            101,
		AccessHash:    202,
		FileReference: []byte{1, 2, 3},
		DCID:          2,
		MimeType:      "video/mp4",
		Size:          4096,
		Thumbs: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "m", W: 320, H: 180, Size: 500},
		},
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeVideo{W: 480, H: 270, Duration: 3},
		},
	})
	docRes.SetTitle("Dancing Cat")
	docRes.SetDescription("cute gif")

	photoRes := &tg.BotInlineMediaResult{
		ID:   "pic-1",
		Type: "photo",
	}
	photoRes.SetPhoto(&tg.Photo{
		ID:            303,
		AccessHash:    404,
		FileReference: []byte{4, 5, 6},
		DCID:          4,
		Sizes: []tg.PhotoSizeClass{
			&tg.PhotoSize{Type: "s", W: 100, H: 100, Size: 100},
			&tg.PhotoSize{Type: "x", W: 800, H: 600, Size: 2000},
		},
	})

	articleRes := &tg.BotInlineResult{
		ID:   "art-1",
		Type: "article",
	}
	articleRes.SetThumb(&tg.WebDocumentNoProxy{
		URL:      "https://example.com/thumb.jpg",
		MimeType: "image/jpeg",
		Attributes: []tg.DocumentAttributeClass{
			&tg.DocumentAttributeImageSize{W: 200, H: 150},
		},
	})
	articleRes.SetTitle("Wikipedia Article")
	articleRes.SetDescription("Summary text")
	articleRes.SetURL("https://example.com/article")

	raw := &tg.MessagesBotResults{
		QueryID: 999,
		Gallery: true,
		Results: []tg.BotInlineResultClass{docRes, photoRes, articleRes},
	}
	raw.SetNextOffset("page-2")
	raw.SetSwitchPm(tg.InlineBotSwitchPM{Text: "Sign in", StartParam: "login"})

	got := convertInlineBotResults(raw, "gif")
	assert.Equal(t, int64(999), got.Results.QueryID)
	assert.Equal(t, "gif", got.Results.BotUsername)
	assert.True(t, got.Results.Gallery)
	assert.Equal(t, "page-2", got.Results.NextOffset)
	assert.Equal(t, "Sign in", got.Results.SwitchPMText)
	require.Len(t, got.Results.Results, 3)

	assert.Equal(t, "gif-1", got.Results.Results[0].ID)
	assert.Equal(t, "Dancing Cat", got.Results.Results[0].Title)
	assert.Equal(t, 480, got.Results.Results[0].Width)
	assert.Equal(t, 270, got.Results.Results[0].Height)
	assert.True(t, got.Results.Results[0].HasThumb)
	require.NotNil(t, got.Thumbs["gif-1"].Doc)
	assert.Equal(t, int64(101), got.Thumbs["gif-1"].Doc.ID)
	assert.Equal(t, "m", got.Thumbs["gif-1"].Doc.ThumbSize)

	assert.Equal(t, "pic-1", got.Results.Results[1].ID)
	assert.Equal(t, 800, got.Results.Results[1].Width)
	assert.Equal(t, 600, got.Results.Results[1].Height)
	assert.True(t, got.Results.Results[1].HasThumb)
	require.NotNil(t, got.Thumbs["pic-1"].Photo)
	assert.Equal(t, int64(303), got.Thumbs["pic-1"].Photo.ID)

	assert.Equal(t, "art-1", got.Results.Results[2].ID)
	assert.Equal(t, "Wikipedia Article", got.Results.Results[2].Title)
	assert.Equal(t, "https://example.com/article", got.Results.Results[2].URL)
	assert.Equal(t, 200, got.Results.Results[2].Width)
	assert.Equal(t, 150, got.Results.Results[2].Height)
	assert.True(t, got.Results.Results[2].HasThumb)
	assert.Equal(t, "https://example.com/thumb.jpg", got.Thumbs["art-1"].WebURL)
}

func TestInlineBotInfoFromResolved(t *testing.T) {
	bot := &tg.User{
		ID:         77,
		AccessHash: 88,
		Username:   "gif",
		Bot:        true,
	}
	bot.SetBotInlinePlaceholder("Search GIFs")

	info := inlineBotInfoFromResolved(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerUser{UserID: 77},
		Users: []tg.UserClass{bot},
	}, "gif")
	assert.True(t, info.IsBot)
	assert.True(t, info.SupportsInline)
	assert.Equal(t, "Search GIFs", info.Placeholder)
	assert.Equal(t, int64(77), info.Peer.ID)

	human := &tg.User{ID: 55, AccessHash: 66, Username: "alice", Bot: false}
	infoHuman := inlineBotInfoFromResolved(&tg.ContactsResolvedPeer{
		Peer:  &tg.PeerUser{UserID: 55},
		Users: []tg.UserClass{human},
	}, "alice")
	assert.False(t, infoHuman.IsBot)
	assert.False(t, infoHuman.SupportsInline)

	infoChan := inlineBotInfoFromResolved(&tg.ContactsResolvedPeer{
		Peer: &tg.PeerChannel{ChannelID: 99},
	}, "chan")
	assert.False(t, infoChan.IsBot)
}

func TestPickInlineThumb_ProgressiveAndCached(t *testing.T) {
	// PhotoSizeProgressive ("m" preferred, else largest area).
	typ, cached := pickInlineThumb([]tg.PhotoSizeClass{
		&tg.PhotoSizeProgressive{Type: "x", W: 800, H: 600, Sizes: []int{1, 2, 3}},
		&tg.PhotoSizeProgressive{Type: "m", W: 320, H: 240, Sizes: []int{1, 2}},
	})
	assert.Equal(t, "m", typ)
	assert.Nil(t, cached)

	// Largest progressive when no "m" exists.
	typ2, cached2 := pickInlineThumb([]tg.PhotoSizeClass{
		&tg.PhotoSizeProgressive{Type: "s", W: 100, H: 100, Sizes: []int{1}},
		&tg.PhotoSizeProgressive{Type: "y", W: 640, H: 480, Sizes: []int{1, 2}},
	})
	assert.Equal(t, "y", typ2)
	assert.Nil(t, cached2)

	// PhotoCachedSize fallback when only cached bytes exist.
	typ3, cached3 := pickInlineThumb([]tg.PhotoSizeClass{
		&tg.PhotoCachedSize{Type: "i", W: 100, H: 100, Bytes: []byte{0xFF, 0xD8, 0xFF}},
	})
	assert.Equal(t, "", typ3)
	assert.Equal(t, []byte{0xFF, 0xD8, 0xFF}, cached3)
}
