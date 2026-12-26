package components_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func TestEmojiQueryAndClosedShortcode(t *testing.T) {
	c := components.NewComposer(40)

	// Single char after ':' does not trigger.
	c.SetValue(":l")
	_, active := c.EmojiQuery()
	assert.False(t, active)

	// Timestamps and URLs do not trigger.
	for _, s := range []string{"10:30", "https://example.com", "foo:bar", "word:ab:"} {
		c.SetValue(s)
		_, active = c.EmojiQuery()
		assert.False(t, active, "EmojiQuery should be false for %q", s)
		_, closed := c.ClosedEmojiShortcode()
		assert.False(t, closed, "ClosedEmojiShortcode should be false for %q", s)
	}

	// Active query at start or after whitespace / punctuation.
	for _, tc := range []struct {
		in   string
		want string
	}{
		{":la", "la"},
		{"hi :laugh", "laugh"},
		{"(:fire", "fire"},
		{"\":thumbs_up", "thumbs_up"},
		{"word:thumbs_up", ""},
	} {
		c.SetValue(tc.in)
		q, ok := c.EmojiQuery()
		if tc.want == "" {
			assert.False(t, ok, "input %q", tc.in)
		} else {
			assert.True(t, ok, "input %q", tc.in)
			assert.Equal(t, tc.want, q, "input %q", tc.in)
		}
	}

	// Closed shortcode detection.
	c.SetValue("hey :laugh:")
	kw, closed := c.ClosedEmojiShortcode()
	assert.True(t, closed)
	assert.Equal(t, "laugh", kw)
}

func TestComposerApplyEmojiMidLinePreservesCursor(t *testing.T) {
	c := components.NewComposer(40)
	c.SetValue("hi :laugh: bye")
	// Cursor sits right after "hi :laugh:" (col 10).
	c.SetCursorForTest(0, 10)

	c.ApplyEmoji("😂")

	assert.Equal(t, "hi 😂 bye", c.Value())
	assert.Equal(t, 4, c.Column()) // "hi 😂" -> 4 runes
}

func TestMatchExactEmojiAndPopupRanking(t *testing.T) {
	kws := []domain.EmojiKeyword{
		{Keyword: "laughing out loud", Emoticons: []string{"😆"}},
		{Keyword: "laugh", Emoticons: []string{"😂", "🤣"}},
		{Keyword: "thumbs up", Emoticons: []string{"👍"}},
		{Keyword: "playful", Emoticons: []string{"😜"}},
	}

	em, ok := components.MatchExactEmoji(kws, "laugh")
	require.True(t, ok)
	assert.Equal(t, "😂", em)

	em, ok = components.MatchExactEmoji(kws, "thumbs_up")
	require.True(t, ok)
	assert.Equal(t, "👍", em)

	em, ok = components.MatchExactEmoji(kws, "thumbsup")
	require.True(t, ok)
	assert.Equal(t, "👍", em)

	_, ok = components.MatchExactEmoji(kws, "nope")
	assert.False(t, ok)

	p := components.NewEmojiPopup()
	p.SetKeywords(kws)
	p.Filter("la")
	got := p.Filtered()
	require.Len(t, got, 4)
	// Exact/shortest prefix "laugh" wins over "laughing out loud", substring "playful" last.
	assert.Equal(t, "😂", got[0].Emoji)
	assert.Equal(t, ":laugh:", got[0].Keyword)
	assert.Equal(t, "🤣", got[1].Emoji)
	assert.Equal(t, "😆", got[2].Emoji)
	assert.Equal(t, "😜", got[3].Emoji)

	// Navigate down and confirm with enter.
	p, _ = p.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	sel, ok := cmd().(components.EmojiSelectedMsg)
	require.True(t, ok)
	assert.Equal(t, "🤣", sel.Emoji)

	// Esc closes popup.
	_, cmd = p.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd)
	_, ok = cmd().(components.CloseEmojiPopupMsg)
	assert.True(t, ok)
}
