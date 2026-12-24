package tg

import (
	"context"
	"crypto/rand"
	"encoding/binary"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// GetAllStickers fetches every sticker set installed on the account
// (messages.getAllStickers). Hash is always sent as 0: the picker always wants
// the current list, and there is nowhere in this client that caches the
// previous hash to make conditional fetching worthwhile.
func (c *GotdClient) GetAllStickers(ctx context.Context) ([]domain.StickerSetInfo, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	var sets []tg.StickerSet
	err = WithRetry(ctx, func() error {
		res, err := api.MessagesGetAllStickers(ctx, 0)
		if err != nil {
			c.log.Error("MessagesGetAllStickers failed", zap.Error(err))
			return err
		}
		all, ok := res.(*tg.MessagesAllStickers)
		if !ok {
			return nil // NotModified against hash 0 never happens in practice
		}
		sets = all.Sets
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.StickerSetInfo, len(sets))
	for i, s := range sets {
		out[i] = domain.StickerSetInfo{
			ID:         s.ID,
			AccessHash: s.AccessHash,
			Title:      s.Title,
			ShortName:  s.ShortName,
			Count:      s.Count,
		}
	}
	return out, nil
}

// stickersFromPacksAndDocs pairs each document with the emoji its pack lists it
// under, in document order. A document absent from every pack (should not
// happen server-side) is still returned, with an empty emoji.
func stickersFromPacksAndDocs(packs []tg.StickerPack, docs []tg.DocumentClass) []domain.Sticker {
	emojiByDocID := make(map[int64]string, len(docs))
	for _, pack := range packs {
		for _, id := range pack.Documents {
			emojiByDocID[id] = pack.Emoticon
		}
	}
	out := make([]domain.Sticker, 0, len(docs))
	for _, d := range docs {
		doc, ok := d.(*tg.Document)
		if !ok {
			continue
		}
		ref := buildDocumentRef(doc)
		out = append(out, domain.Sticker{Document: *ref, Emoji: emojiByDocID[doc.ID]})
	}
	return out
}

// GetStickerSet fetches every sticker in one set (messages.getStickerSet).
//
// It addresses the set by short name rather than by id/access hash:
// messages.getAllStickers answers every installed set's AccessHash as 0 (not
// a real hash Telegram will accept), so inputStickerSetID is refused with
// STICKERSET_INVALID. ShortName has no such hash to carry and is always
// present on an installed set, so it is the reliable address here.
func (c *GotdClient) GetStickerSet(ctx context.Context, set domain.StickerSetInfo) ([]domain.Sticker, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	var result *tg.MessagesStickerSet
	err = WithRetry(ctx, func() error {
		res, err := api.MessagesGetStickerSet(ctx, &tg.MessagesGetStickerSetRequest{
			Stickerset: &tg.InputStickerSetShortName{ShortName: set.ShortName},
		})
		if err != nil {
			c.log.Error("MessagesGetStickerSet failed", zap.Error(err))
			return err
		}
		full, ok := res.(*tg.MessagesStickerSet)
		if !ok {
			return nil
		}
		result = full
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return stickersFromPacksAndDocs(result.Packs, result.Documents), nil
}

// GetRecentStickers fetches the account's recently-used stickers
// (messages.getRecentStickers), newest first.
func (c *GotdClient) GetRecentStickers(ctx context.Context) ([]domain.Sticker, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	var result *tg.MessagesRecentStickers
	err = WithRetry(ctx, func() error {
		res, err := api.MessagesGetRecentStickers(ctx, &tg.MessagesGetRecentStickersRequest{})
		if err != nil {
			c.log.Error("MessagesGetRecentStickers failed", zap.Error(err))
			return err
		}
		recent, ok := res.(*tg.MessagesRecentStickers)
		if !ok {
			return nil
		}
		result = recent
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return stickersFromPacksAndDocs(result.Packs, result.Stickers), nil
}

// GetFavedStickers fetches the account's favorited stickers
// (messages.getFavedStickers).
func (c *GotdClient) GetFavedStickers(ctx context.Context) ([]domain.Sticker, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	var result *tg.MessagesFavedStickers
	err = WithRetry(ctx, func() error {
		res, err := api.MessagesGetFavedStickers(ctx, 0)
		if err != nil {
			c.log.Error("MessagesGetFavedStickers failed", zap.Error(err))
			return err
		}
		faved, ok := res.(*tg.MessagesFavedStickers)
		if !ok {
			return nil
		}
		result = faved
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, nil
	}
	return stickersFromPacksAndDocs(result.Packs, result.Stickers), nil
}

// SendSticker sends an already-known sticker document (messages.sendMedia with
// InputMediaDocument) by its reference alone — no upload, since the server
// already holds the file. Mirrors ForwardMessages: a synchronous client call,
// not the durable upload outbox, because there is no local file for it to
// persist or retry (#sticker-picker).
//
// It calls sendMediaRPC rather than SendMedia: nothing here inserts an
// optimistic bubble first, so the sent message's only route onto the screen
// is the live update SendMedia would otherwise suppress as an assumed echo of
// one.
func (c *GotdClient) SendSticker(ctx context.Context, peer domain.Peer, doc domain.DocumentRef, replyToMsgID, topicID int) (int, error) {
	media := &tg.InputMediaDocument{ID: &tg.InputDocument{
		ID:            doc.ID,
		AccessHash:    doc.AccessHash,
		FileReference: doc.FileReference,
	}}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0, err
	}
	randomID := int64(binary.LittleEndian.Uint64(buf[:]))
	return c.sendMediaRPC(ctx, SendMediaParams{
		Peer:         peer,
		Media:        media,
		ReplyToMsgID: replyToMsgID,
		TopicID:      topicID,
		RandomID:     randomID,
	})
}
