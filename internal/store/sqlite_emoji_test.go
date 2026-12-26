package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestSQLite_EmojiKeywords_PersistsSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	log := zap.NewNop()

	s, err := NewSQLite(path, log)
	require.NoError(t, err)

	_, ok := s.EmojiKeywords("en")
	assert.False(t, ok)

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	pack := domain.EmojiKeywordsPack{
		LangCode:  "EN",
		Version:   42,
		FetchedAt: now,
		Keywords: []domain.EmojiKeyword{
			{Keyword: "laugh", Emoticons: []string{"😂", "🤣"}},
			{Keyword: "thumbs up", Emoticons: []string{"👍"}},
		},
	}
	s.SetEmojiKeywords(pack)
	require.NoError(t, s.Close())

	s2, err := NewSQLite(path, log)
	require.NoError(t, err)
	defer func() { _ = s2.Close() }()

	got, ok := s2.EmojiKeywords("en")
	require.True(t, ok)
	assert.Equal(t, "en", got.LangCode)
	assert.Equal(t, 42, got.Version)
	assert.True(t, got.FetchedAt.Equal(now))
	assert.Equal(t, pack.Keywords, got.Keywords)
}
