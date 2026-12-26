package core

import (
	"context"
	"strings"
	"time"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

const emojiKeywordsTTL = 7 * 24 * time.Hour

func normalizeEmojiLang(langCode string) string {
	lang := strings.ToLower(strings.TrimSpace(langCode))
	if lang == "" {
		return "en"
	}
	return lang
}

// GetEmojiKeywords returns Telegram's official emoji keyword dictionary for
// langCode, cached persistently in SQLite and in memory so repeated lookups
// never hit the Telegram API. Packs older than 7 days refresh incrementally
// via getEmojiKeywordsDifference; if offline, the stale cache is returned.
func (o *Owner) GetEmojiKeywords(ctx context.Context, langCode string) ([]domain.EmojiKeyword, error) {
	lang := normalizeEmojiLang(langCode)

	if pack, ok := o.cachedEmojiPack(lang); ok && len(pack.Keywords) > 0 && o.now().Sub(pack.FetchedAt) < emojiKeywordsTTL {
		return cloneEmojiKeywords(pack.Keywords), nil
	}

	// Serialize upstream fetches so concurrent callers share a single API call.
	o.emojiFetchMu.Lock()
	defer o.emojiFetchMu.Unlock()

	stale, hasStale := o.cachedEmojiPack(lang)
	if hasStale && len(stale.Keywords) > 0 && o.now().Sub(stale.FetchedAt) < emojiKeywordsTTL {
		return cloneEmojiKeywords(stale.Keywords), nil
	}

	fromVersion := 0
	if hasStale && len(stale.Keywords) > 0 && stale.Version > 0 {
		fromVersion = stale.Version
	}

	delta, err := o.client.GetEmojiKeywords(ctx, lang, fromVersion)
	if err != nil {
		if hasStale && len(stale.Keywords) > 0 {
			return cloneEmojiKeywords(stale.Keywords), nil
		}
		return nil, err
	}

	updated := applyEmojiKeywordsDelta(stale, lang, delta, o.now().UTC())
	o.state.Store().SetEmojiKeywords(updated)

	o.emojiMu.Lock()
	if o.emojiCache == nil {
		o.emojiCache = make(map[string]domain.EmojiKeywordsPack)
	}
	o.emojiCache[lang] = updated
	o.emojiMu.Unlock()

	return cloneEmojiKeywords(updated.Keywords), nil
}

func (o *Owner) cachedEmojiPack(lang string) (domain.EmojiKeywordsPack, bool) {
	o.emojiMu.Lock()
	if pack, ok := o.emojiCache[lang]; ok {
		o.emojiMu.Unlock()
		return pack, true
	}
	o.emojiMu.Unlock()

	pack, ok := o.state.Store().EmojiKeywords(lang)
	if !ok {
		return domain.EmojiKeywordsPack{}, false
	}
	o.emojiMu.Lock()
	if o.emojiCache == nil {
		o.emojiCache = make(map[string]domain.EmojiKeywordsPack)
	}
	if _, exists := o.emojiCache[lang]; !exists {
		o.emojiCache[lang] = pack
	}
	out := o.emojiCache[lang]
	o.emojiMu.Unlock()
	return out, true
}

func applyEmojiKeywordsDelta(existing domain.EmojiKeywordsPack, lang string, delta domain.EmojiKeywordsDelta, now time.Time) domain.EmojiKeywordsPack {
	if delta.FromVersion == 0 || existing.Version == 0 || len(existing.Keywords) == 0 {
		return domain.EmojiKeywordsPack{
			LangCode:  lang,
			Version:   delta.Version,
			FetchedAt: now,
			Keywords:  cloneEmojiKeywords(delta.Added),
		}
	}

	byKey := make(map[string][]string, len(existing.Keywords)+len(delta.Added))
	order := make([]string, 0, len(existing.Keywords)+len(delta.Added))
	for _, kw := range existing.Keywords {
		if _, seen := byKey[kw.Keyword]; !seen {
			order = append(order, kw.Keyword)
		}
		byKey[kw.Keyword] = append([]string(nil), kw.Emoticons...)
	}

	for _, del := range delta.Deleted {
		cur, ok := byKey[del.Keyword]
		if !ok {
			continue
		}
		if len(del.Emoticons) == 0 {
			delete(byKey, del.Keyword)
			continue
		}
		drop := make(map[string]struct{}, len(del.Emoticons))
		for _, em := range del.Emoticons {
			drop[em] = struct{}{}
		}
		kept := cur[:0]
		for _, em := range cur {
			if _, rm := drop[em]; !rm {
				kept = append(kept, em)
			}
		}
		if len(kept) == 0 {
			delete(byKey, del.Keyword)
		} else {
			byKey[del.Keyword] = kept
		}
	}

	for _, add := range delta.Added {
		if _, seen := byKey[add.Keyword]; !seen {
			order = append(order, add.Keyword)
		}
		byKey[add.Keyword] = append([]string(nil), add.Emoticons...)
	}

	merged := make([]domain.EmojiKeyword, 0, len(byKey))
	for _, key := range order {
		ems, ok := byKey[key]
		if !ok || len(ems) == 0 {
			continue
		}
		merged = append(merged, domain.EmojiKeyword{
			Keyword:   key,
			Emoticons: ems,
		})
	}
	return domain.EmojiKeywordsPack{
		LangCode:  lang,
		Version:   delta.Version,
		FetchedAt: now,
		Keywords:  merged,
	}
}

func cloneEmojiKeywords(in []domain.EmojiKeyword) []domain.EmojiKeyword {
	if len(in) == 0 {
		return nil
	}
	out := make([]domain.EmojiKeyword, len(in))
	for i, kw := range in {
		out[i] = domain.EmojiKeyword{
			Keyword:   kw.Keyword,
			Emoticons: append([]string(nil), kw.Emoticons...),
		}
	}
	return out
}
