package tg

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
)

// InlineThumbRef holds the server-side reference needed to download a
// thumbnail for one inline bot result. It stays inside the owner and never
// crosses into a client (it may carry AccessHash/FileReference).
type InlineThumbRef struct {
	Doc         *domain.DocumentRef
	Photo       *domain.PhotoRef
	WebURL      string
	CachedBytes []byte
}

// InlineBotInfo describes a resolved @username for inline bot querying.
type InlineBotInfo struct {
	Peer           domain.Peer
	Username       string
	Placeholder    string
	IsBot          bool
	SupportsInline bool
}

// InlineBotQueryResult bundles the client-safe inline bot results with their
// server-side thumbnail references keyed by result ID.
type InlineBotQueryResult struct {
	Results domain.InlineBotResults
	Thumbs  map[string]InlineThumbRef
}

// ResolveInlineBot resolves username (without @) and reports whether it is a
// bot and its inline placeholder if any. Channels, unknown usernames, and
// invalid usernames answer IsBot: false with a nil error so typing an ordinary
// mention like "@alice hi" never surfaces an error.
func (c *GotdClient) ResolveInlineBot(ctx context.Context, username string) (InlineBotInfo, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return InlineBotInfo{}, err
	}
	var res *tg.ContactsResolvedPeer
	err = WithRetry(ctx, func() error {
		var rerr error
		res, rerr = api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{
			Username: strings.TrimPrefix(username, "@"),
		})
		return rerr
	})
	if err != nil {
		if isUsernameMissErr(err) {
			return InlineBotInfo{Username: username, IsBot: false}, nil
		}
		return InlineBotInfo{}, err
	}
	return inlineBotInfoFromResolved(res, username), nil
}

func isUsernameMissErr(err error) bool {
	if err == nil {
		return false
	}
	var te *telerr.Error
	if errors.As(err, &te) && te.Kind == telerr.PeerNotFound {
		return true
	}
	return tgerr.Is(err, "USERNAME_NOT_OCCUPIED") ||
		tgerr.Is(err, "USERNAME_INVALID") ||
		tgerr.Is(err, "USERNAME_OCCUPIED")
}

func inlineBotInfoFromResolved(res *tg.ContactsResolvedPeer, fallbackUsername string) InlineBotInfo {
	if res == nil {
		return InlineBotInfo{Username: fallbackUsername, IsBot: false}
	}
	p, ok := res.Peer.(*tg.PeerUser)
	if !ok {
		return InlineBotInfo{Username: fallbackUsername, IsBot: false}
	}
	for _, u := range res.Users {
		user, ok := u.(*tg.User)
		if !ok || user.ID != p.UserID {
			continue
		}
		uname := user.Username
		if uname == "" {
			uname = fallbackUsername
		}
		placeholder, hasPlaceholder := user.GetBotInlinePlaceholder()
		return InlineBotInfo{
			Peer: domain.Peer{
				ID:         user.ID,
				Type:       domain.PeerUser,
				AccessHash: user.AccessHash,
			},
			Username:       uname,
			Placeholder:    placeholder,
			IsBot:          user.Bot,
			SupportsInline: user.Bot && (hasPlaceholder || user.BotChatHistory || user.BotInlinePlaceholder != ""),
		}
	}
	return InlineBotInfo{Username: fallbackUsername, IsBot: false}
}

// GetInlineBotResults queries an inline bot in the context of peer
// (messages.getInlineBotResults). When Telegram answers BOT_INLINE_DISABLED,
// it returns NotInlineBot: true with a nil error.
func (c *GotdClient) GetInlineBotResults(ctx context.Context, bot domain.Peer, peer domain.Peer, query, offset string) (InlineBotQueryResult, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return InlineBotQueryResult{}, err
	}
	req := &tg.MessagesGetInlineBotResultsRequest{
		Bot:    &tg.InputUser{UserID: bot.ID, AccessHash: bot.AccessHash},
		Peer:   peerToInput(peer),
		Query:  query,
		Offset: offset,
	}
	var res *tg.MessagesBotResults
	err = WithRetry(ctx, func() error {
		var rerr error
		res, rerr = api.MessagesGetInlineBotResults(ctx, req)
		return rerr
	})
	if err != nil {
		if tgerr.Is(err, "BOT_INLINE_DISABLED") ||
			tgerr.Is(err, "BOT_INVALID") ||
			tgerr.Is(err, "PEER_ID_INVALID") {
			return InlineBotQueryResult{
				Results: domain.InlineBotResults{NotInlineBot: true},
			}, nil
		}
		c.log.Error("MessagesGetInlineBotResults failed", zap.Error(err))
		return InlineBotQueryResult{}, err
	}
	return convertInlineBotResults(res, ""), nil
}

// convertInlineBotResults transforms TL messages.botResults into client-safe
// domain structs plus a side map of server-side thumbnail references.
func convertInlineBotResults(res *tg.MessagesBotResults, botUsername string) InlineBotQueryResult {
	if res == nil {
		return InlineBotQueryResult{
			Results: domain.InlineBotResults{BotUsername: botUsername},
		}
	}
	out := domain.InlineBotResults{
		QueryID:     res.QueryID,
		BotUsername: botUsername,
		Gallery:     res.Gallery,
		Results:     make([]domain.InlineBotResult, 0, len(res.Results)),
	}
	if off, ok := res.GetNextOffset(); ok {
		out.NextOffset = off
	}
	if pm, ok := res.GetSwitchPm(); ok {
		out.SwitchPMText = pm.Text
	}
	thumbs := make(map[string]InlineThumbRef, len(res.Results))

	for _, raw := range res.Results {
		switch r := raw.(type) {
		case *tg.BotInlineMediaResult:
			item := domain.InlineBotResult{
				ID:   r.ID,
				Type: r.Type,
			}
			if title, ok := r.GetTitle(); ok {
				item.Title = title
			}
			if desc, ok := r.GetDescription(); ok {
				item.Description = desc
			}
			if docRaw, ok := r.GetDocument(); ok {
				if doc, ok := docRaw.(*tg.Document); ok {
					ref := buildDocumentRef(doc)
					item.Width, item.Height = docDimensions(doc.Attributes)
					thumbType, cached := pickInlineThumb(doc.Thumbs)
					if thumbType != "" {
						ref.ThumbSize = thumbType
					}
					if len(cached) > 0 || ref.ThumbSize != "" || isStaticImageMIME(ref.MimeType) {
						thumbs[r.ID] = InlineThumbRef{Doc: ref, CachedBytes: cached}
						item.HasThumb = true
					}
				}
			} else if photoRaw, ok := r.GetPhoto(); ok {
				if photo, ok := photoRaw.(*tg.Photo); ok && len(photo.Sizes) > 0 {
					thumb, cached := pickInlineThumb(photo.Sizes)
					item.Width, item.Height = photoDimensions(photo.Sizes)
					if len(cached) > 0 || thumb != "" {
						var pRef *domain.PhotoRef
						if thumb != "" {
							pRef = &domain.PhotoRef{
								ID:            photo.ID,
								AccessHash:    photo.AccessHash,
								FileReference: photo.FileReference,
								DCID:          photo.DCID,
								ThumbSize:     thumb,
								FullThumbSize: pickFullThumbSize(photo.Sizes),
							}
						}
						thumbs[r.ID] = InlineThumbRef{Photo: pRef, CachedBytes: cached}
						item.HasThumb = true
					}
				}
			}
			out.Results = append(out.Results, item)

		case *tg.BotInlineResult:
			item := domain.InlineBotResult{
				ID:   r.ID,
				Type: r.Type,
			}
			if title, ok := r.GetTitle(); ok {
				item.Title = title
			}
			if desc, ok := r.GetDescription(); ok {
				item.Description = desc
			}
			if u, ok := r.GetURL(); ok {
				item.URL = u
			}
			if thumbRaw, ok := r.GetThumb(); ok {
				if url, w, h := webDocImageInfo(thumbRaw); url != "" {
					thumbs[r.ID] = InlineThumbRef{WebURL: url}
					item.HasThumb = true
					if item.Width == 0 {
						item.Width = w
					}
					if item.Height == 0 {
						item.Height = h
					}
				}
			}
			if item.Width == 0 || item.Height == 0 {
				if contentRaw, ok := r.GetContent(); ok {
					url, w, h := webDocImageInfo(contentRaw)
					if item.Width == 0 {
						item.Width = w
					}
					if item.Height == 0 {
						item.Height = h
					}
					if !item.HasThumb && url != "" && isHTTPImageURL(url) {
						thumbs[r.ID] = InlineThumbRef{WebURL: url}
						item.HasThumb = true
					}
				}
			}
			out.Results = append(out.Results, item)
		}
	}

	return InlineBotQueryResult{
		Results: out,
		Thumbs:  thumbs,
	}
}

// pickInlineThumb picks the best preview thumbnail from sizes, supporting
// PhotoSize, PhotoSizeProgressive (used by modern Telegram GIF/photo results),
// and PhotoCachedSize (inline bytes requiring no extra download). Prefers "m"
// (~320px), then largest area.
func pickInlineThumb(sizes []tg.PhotoSizeClass) (thumbType string, cachedBytes []byte) {
	bestArea := 0
	for _, raw := range sizes {
		switch s := raw.(type) {
		case *tg.PhotoSize:
			if s.Type == "m" {
				return "m", nil
			}
			if area := s.W * s.H; area > bestArea {
				bestArea = area
				thumbType = s.Type
			}
		case *tg.PhotoSizeProgressive:
			if s.Type == "m" {
				return "m", nil
			}
			if area := s.W * s.H; area > bestArea {
				bestArea = area
				thumbType = s.Type
			}
		case *tg.PhotoCachedSize:
			if len(s.Bytes) > 0 && len(cachedBytes) == 0 {
				cachedBytes = append([]byte(nil), s.Bytes...)
			}
		}
	}
	if thumbType != "" {
		return thumbType, nil
	}
	return "", cachedBytes
}

func isStaticImageMIME(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/webp", "image/jpeg", "image/jpg", "image/png":
		return true
	default:
		return false
	}
}

func docDimensions(attrs []tg.DocumentAttributeClass) (int, int) {
	for _, a := range attrs {
		switch v := a.(type) {
		case *tg.DocumentAttributeVideo:
			if v.W > 0 || v.H > 0 {
				return v.W, v.H
			}
		case *tg.DocumentAttributeImageSize:
			if v.W > 0 || v.H > 0 {
				return v.W, v.H
			}
		}
	}
	return 0, 0
}

func photoDimensions(sizes []tg.PhotoSizeClass) (int, int) {
	var bestW, bestH int
	for _, raw := range sizes {
		switch s := raw.(type) {
		case *tg.PhotoSize:
			if s.W*s.H > bestW*bestH {
				bestW, bestH = s.W, s.H
			}
		case *tg.PhotoSizeProgressive:
			if s.W*s.H > bestW*bestH {
				bestW, bestH = s.W, s.H
			}
		}
	}
	return bestW, bestH
}

func webDocImageInfo(doc tg.WebDocumentClass) (url string, w, h int) {
	switch d := doc.(type) {
	case *tg.WebDocumentNoProxy:
		w, h = docDimensions(d.Attributes)
		if isHTTPImageURL(d.URL) && (d.MimeType == "" || strings.HasPrefix(strings.ToLower(d.MimeType), "image/")) {
			return d.URL, w, h
		}
		return "", w, h
	case *tg.WebDocument:
		w, h = docDimensions(d.Attributes)
		if isHTTPImageURL(d.URL) && (d.MimeType == "" || strings.HasPrefix(strings.ToLower(d.MimeType), "image/")) {
			return d.URL, w, h
		}
		return "", w, h
	default:
		return "", 0, 0
	}
}

func isHTTPImageURL(u string) bool {
	lu := strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(lu, "https://") || strings.HasPrefix(lu, "http://")
}

// SendInlineBotResult sends the inline bot result chosen from
// GetInlineBotResults (messages.sendInlineBotResult). Like SendSticker and
// ForwardMessages, no optimistic bubble is inserted and no echo suppression is
// registered, so the new message arrives through the live update path.
func (c *GotdClient) SendInlineBotResult(ctx context.Context, peer domain.Peer, queryID int64, resultID string, replyToMsgID, topicID int) (int, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return 0, err
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0, err
	}
	randomID := int64(binary.LittleEndian.Uint64(buf[:]))
	req := &tg.MessagesSendInlineBotResultRequest{
		Peer:       peerToInput(peer),
		RandomID:   randomID,
		QueryID:    queryID,
		ID:         resultID,
		ClearDraft: true,
	}
	if r := replyHeader(replyToMsgID, topicID); r != nil {
		req.SetReplyTo(r)
	}
	var realID int
	err = WithRetry(ctx, func() error {
		updates, err := api.MessagesSendInlineBotResult(ctx, req)
		if err != nil {
			c.log.Error("MessagesSendInlineBotResult failed", zap.Error(err))
			return err
		}
		realID = extractSentMessageID(updates, randomID)
		c.traceLog.Debug("SendInlineBotResult ok", zap.Int64("peer_id", peer.ID), zap.Int("real_id", realID))
		return nil
	})
	return realID, err
}
