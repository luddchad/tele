package tg

import (
	"context"
	"strings"

	"github.com/gotd/td/tg"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"go.uber.org/zap"
)

// GetEmojiKeywords fetches Telegram's official emoji keyword dictionary (full
// list when fromVersion <= 0, incremental diff otherwise).
func (c *GotdClient) GetEmojiKeywords(ctx context.Context, langCode string, fromVersion int) (domain.EmojiKeywordsDelta, error) {
	lang := strings.ToLower(strings.TrimSpace(langCode))
	if lang == "" {
		lang = "en"
	}
	api, err := c.acquireAPI()
	if err != nil {
		return domain.EmojiKeywordsDelta{}, err
	}
	var delta domain.EmojiKeywordsDelta
	err = WithRetry(ctx, func() error {
		var (
			res *tg.EmojiKeywordsDifference
			err error
		)
		if fromVersion > 0 {
			res, err = api.MessagesGetEmojiKeywordsDifference(ctx, &tg.MessagesGetEmojiKeywordsDifferenceRequest{
				LangCode:    lang,
				FromVersion: fromVersion,
			})
		} else {
			res, err = api.MessagesGetEmojiKeywords(ctx, lang)
		}
		if err != nil {
			c.log.Error("MessagesGetEmojiKeywords failed", zap.String("lang", lang), zap.Int("from_version", fromVersion), zap.Error(err))
			return err
		}
		delta = domain.EmojiKeywordsDelta{
			LangCode:    res.LangCode,
			FromVersion: res.FromVersion,
			Version:     res.Version,
		}
		for _, kw := range res.Keywords {
			switch v := kw.(type) {
			case *tg.EmojiKeyword:
				if v.Keyword == "" || len(v.Emoticons) == 0 {
					continue
				}
				delta.Added = append(delta.Added, domain.EmojiKeyword{
					Keyword:   v.Keyword,
					Emoticons: append([]string(nil), v.Emoticons...),
				})
			case *tg.EmojiKeywordDeleted:
				if v.Keyword == "" {
					continue
				}
				delta.Deleted = append(delta.Deleted, domain.EmojiKeyword{
					Keyword:   v.Keyword,
					Emoticons: append([]string(nil), v.Emoticons...),
				})
			}
		}
		return nil
	})
	return delta, err
}
