package domain

import "time"

// EmojiKeyword maps a Telegram search keyword (e.g. "laugh", "thumbs up") to
// the ordered list of emojis Telegram associates with it.
type EmojiKeyword struct {
	Keyword   string   `json:"k"`
	Emoticons []string `json:"e"`
}

// EmojiKeywordsPack is the cached emoji keyword list for a language code.
type EmojiKeywordsPack struct {
	LangCode  string         `json:"lang_code"`
	Version   int            `json:"version"`
	FetchedAt time.Time      `json:"fetched_at"`
	Keywords  []EmojiKeyword `json:"keywords"`
}

// EmojiKeywordsDelta is the result of messages.getEmojiKeywords or
// messages.getEmojiKeywordsDifference.
type EmojiKeywordsDelta struct {
	LangCode    string
	FromVersion int
	Version     int
	Added       []EmojiKeyword
	Deleted     []EmojiKeyword
}
