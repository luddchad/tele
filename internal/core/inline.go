package core

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
	internaltg "github.com/sorokin-vladimir/tele/internal/tg"
)

const (
	inlineBotCacheTTL   = 10 * time.Minute
	inlineBotCacheCap   = 256
	inlineThumbCacheCap = 400
)

type inlineBotCacheEntry struct {
	info      internaltg.InlineBotInfo
	expiresAt time.Time
}

// inlineBotCache remembers resolved @usernames (including negative hits for
// non-bots or bots with inline mode disabled) so typing every character of a
// query does not repeat contacts.resolveUsername.
type inlineBotCache struct {
	mu      sync.Mutex
	entries map[string]inlineBotCacheEntry
}

func newInlineBotCache() *inlineBotCache {
	return &inlineBotCache{entries: make(map[string]inlineBotCacheEntry)}
}

func (c *inlineBotCache) get(username string, now time.Time) (internaltg.InlineBotInfo, bool) {
	key := strings.ToLower(strings.TrimPrefix(username, "@"))
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.entries[key]
	if !ok || now.After(ent.expiresAt) {
		if ok {
			delete(c.entries, key)
		}
		return internaltg.InlineBotInfo{}, false
	}
	return ent.info, true
}

func (c *inlineBotCache) put(username string, info internaltg.InlineBotInfo, now time.Time) {
	key := strings.ToLower(strings.TrimPrefix(username, "@"))
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, ent := range c.entries {
		if now.After(ent.expiresAt) {
			delete(c.entries, k)
		}
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= inlineBotCacheCap {
		for k := range c.entries {
			delete(c.entries, k)
			if len(c.entries) < inlineBotCacheCap {
				break
			}
		}
	}
	c.entries[key] = inlineBotCacheEntry{
		info:      info,
		expiresAt: now.Add(inlineBotCacheTTL),
	}
}

type inlineThumbKey struct {
	queryID  int64
	resultID string
}

// inlineThumbCache is a bounded FIFO map remembering server-side thumbnail
// references returned by GetInlineBotResults so FetchInlineResultThumb can
// resolve a client-held (queryID, resultID) pair back to its Telegram address.
type inlineThumbCache struct {
	mu    sync.Mutex
	refs  map[inlineThumbKey]internaltg.InlineThumbRef
	order []inlineThumbKey
}

func newInlineThumbCache() *inlineThumbCache {
	return &inlineThumbCache{
		refs: make(map[inlineThumbKey]internaltg.InlineThumbRef),
	}
}

func (c *inlineThumbCache) remember(queryID int64, thumbs map[string]internaltg.InlineThumbRef) {
	if len(thumbs) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, ref := range thumbs {
		k := inlineThumbKey{queryID: queryID, resultID: id}
		if _, exists := c.refs[k]; !exists {
			c.order = append(c.order, k)
		}
		c.refs[k] = ref
	}
	for len(c.order) > inlineThumbCacheCap {
		old := c.order[0]
		c.order[0] = inlineThumbKey{}
		c.order = c.order[1:]
		delete(c.refs, old)
	}
}

func (c *inlineThumbCache) get(queryID int64, resultID string) (internaltg.InlineThumbRef, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ref, ok := c.refs[inlineThumbKey{queryID: queryID, resultID: resultID}]
	return ref, ok
}

// QueryInlineBot resolves botUsername (cached) and asks it for inline results
// in chatID. When the username is not a bot or has inline mode disabled, it
// returns NotInlineBot: true with a nil error.
func (o *Owner) QueryInlineBot(ctx context.Context, chatID int64, botUsername, query, offset string) (domain.InlineBotResults, error) {
	uname := strings.TrimPrefix(strings.TrimSpace(botUsername), "@")
	if uname == "" {
		return domain.InlineBotResults{NotInlineBot: true}, nil
	}
	now := o.now()
	var info internaltg.InlineBotInfo
	var hit bool
	if o.inlineBots != nil {
		info, hit = o.inlineBots.get(uname, now)
	}
	if !hit {
		var err error
		info, err = o.client.ResolveInlineBot(ctx, uname)
		if err != nil {
			return domain.InlineBotResults{}, err
		}
		if o.inlineBots != nil {
			o.inlineBots.put(uname, info, now)
		}
	}
	if !info.IsBot {
		return domain.InlineBotResults{BotUsername: uname, NotInlineBot: true}, nil
	}
	if info.Peer.ID != 0 && info.Peer.AccessHash != 0 {
		o.state.RememberAddress(info.Peer)
	}
	peer, err := o.peer(chatID)
	if err != nil {
		return domain.InlineBotResults{}, err
	}
	res, err := o.client.GetInlineBotResults(ctx, info.Peer, peer, query, offset)
	if err != nil {
		return domain.InlineBotResults{}, err
	}
	out := res.Results
	out.BotUsername = info.Username
	if out.BotUsername == "" {
		out.BotUsername = uname
	}
	out.Placeholder = info.Placeholder
	if out.NotInlineBot {
		info.IsBot = false
		info.SupportsInline = false
		if o.inlineBots != nil {
			o.inlineBots.put(uname, info, now)
		}
		return out, nil
	}
	if o.inlineThumbs != nil {
		o.inlineThumbs.remember(out.QueryID, res.Thumbs)
	}
	return out, nil
}

// SendInlineBotResult sends a selected inline bot result into chatID.
func (o *Owner) SendInlineBotResult(ctx context.Context, chatID int64, queryID int64, resultID string, replyToMsgID, topicID int) error {
	peer, err := o.peer(chatID)
	if err != nil {
		return err
	}
	_, err = o.client.SendInlineBotResult(ctx, peer, queryID, resultID, replyToMsgID, topicID)
	return err
}

// FetchInlineResultThumb downloads one inline bot result's thumbnail into the
// owner's media cache and returns its local file path.
func (o *Owner) FetchInlineResultThumb(ctx context.Context, queryID int64, resultID string) (string, error) {
	if o.inlineThumbs == nil {
		return "", &telerr.Error{Kind: telerr.NotFound, Op: "fetch inline thumb"}
	}
	ref, ok := o.inlineThumbs.get(queryID, resultID)
	if !ok {
		return "", &telerr.Error{Kind: telerr.NotFound, Op: "fetch inline thumb", Detail: "inline result expired"}
	}
	key := "inlinethumb_" + strconv.FormatInt(queryID, 10) + "_" + sanitizeCacheToken(resultID)
	return o.media.FetchInlineThumb(ctx, key, ref)
}

func sanitizeCacheToken(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
