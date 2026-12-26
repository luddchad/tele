package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

type emojiStubClient struct {
	stubClient
	calls       int
	lastLang    string
	lastFromVer int
	delta       domain.EmojiKeywordsDelta
	err         error
}

func (c *emojiStubClient) GetEmojiKeywords(_ context.Context, langCode string, fromVersion int) (domain.EmojiKeywordsDelta, error) {
	c.calls++
	c.lastLang = langCode
	c.lastFromVer = fromVersion
	if c.err != nil {
		return domain.EmojiKeywordsDelta{}, c.err
	}
	return c.delta, nil
}

func TestGetEmojiKeywords_CachesInMemoryAndSQLite(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	c := &emojiStubClient{
		delta: domain.EmojiKeywordsDelta{
			LangCode:    "en",
			FromVersion: 0,
			Version:     10,
			Added: []domain.EmojiKeyword{
				{Keyword: "laugh", Emoticons: []string{"😂", "🤣"}},
			},
		},
	}
	o, st := newOwnerWithClient(t, c)
	o.now = func() time.Time { return now }

	// First call hits Telegram and persists to SQLite.
	got1, err := o.GetEmojiKeywords(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, 1, c.calls)
	assert.Equal(t, "en", c.lastLang)
	assert.Equal(t, 0, c.lastFromVer)
	require.Len(t, got1, 1)
	assert.Equal(t, "laugh", got1[0].Keyword)

	// Second call hits in-memory cache (zero API calls).
	got2, err := o.GetEmojiKeywords(context.Background(), "en")
	require.NoError(t, err)
	assert.Equal(t, 1, c.calls)
	assert.Equal(t, got1, got2)

	// Verify SQLite persisted it and a fresh Owner serves from SQLite without API calls.
	pack, ok := st.Store().EmojiKeywords("en")
	require.True(t, ok)
	assert.Equal(t, 10, pack.Version)

	c.calls = 0
	o.emojiMu.Lock()
	o.emojiCache = nil
	o.emojiMu.Unlock()

	got3, err := o.GetEmojiKeywords(context.Background(), "en")
	require.NoError(t, err)
	assert.Equal(t, 0, c.calls)
	assert.Equal(t, got1, got3)
}

func TestGetEmojiKeywords_RefreshesDiffAndFallsBackOffline(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	c := &emojiStubClient{
		delta: domain.EmojiKeywordsDelta{
			LangCode:    "en",
			FromVersion: 0,
			Version:     10,
			Added: []domain.EmojiKeyword{
				{Keyword: "laugh", Emoticons: []string{"😂", "🤣"}},
				{Keyword: "fire", Emoticons: []string{"🔥"}},
			},
		},
	}
	o, _ := newOwnerWithClient(t, c)
	o.now = func() time.Time { return now }

	_, err := o.GetEmojiKeywords(context.Background(), "en")
	require.NoError(t, err)
	assert.Equal(t, 1, c.calls)

	// Advance past 7-day TTL and simulate an incremental diff.
	now = now.Add(8 * 24 * time.Hour)
	c.delta = domain.EmojiKeywordsDelta{
		LangCode:    "en",
		FromVersion: 10,
		Version:     12,
		Added: []domain.EmojiKeyword{
			{Keyword: "skull", Emoticons: []string{"💀"}},
		},
		Deleted: []domain.EmojiKeyword{
			{Keyword: "laugh", Emoticons: []string{"🤣"}},
			{Keyword: "fire", Emoticons: []string{"🔥"}},
		},
	}

	got, err := o.GetEmojiKeywords(context.Background(), "en")
	require.NoError(t, err)
	assert.Equal(t, 2, c.calls)
	assert.Equal(t, 10, c.lastFromVer)
	assert.Equal(t, []domain.EmojiKeyword{
		{Keyword: "laugh", Emoticons: []string{"😂"}},
		{Keyword: "skull", Emoticons: []string{"💀"}},
	}, got)

	// Advance past TTL again with network failure -> serve stale cache.
	now = now.Add(8 * 24 * time.Hour)
	c.err = errors.New("offline")
	gotOffline, err := o.GetEmojiKeywords(context.Background(), "en")
	require.NoError(t, err)
	assert.Equal(t, 3, c.calls)
	assert.Equal(t, got, gotOffline)
}
