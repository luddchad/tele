package core

import (
	"sync"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// stickerDocCache remembers sticker documents by id, keyed as they are
// fetched by StickerSetStickers/RecentStickers/FavedStickers, so SendSticker
// and FetchStickerDocument can resolve a client-held id back to the
// document's Telegram address (AccessHash/FileReference).
//
// This exists because those addresses never reach a client: everything that
// crosses an attachment has them stripped (#209, protocol.StripAddresses), the
// same rule that keeps file references out of a client's hands for ordinary
// message media (ADR 0007, media.go's mediaFetcher). A sticker has no message
// to re-resolve them from, so the owner holds them here instead, against the
// id — not itself an address — that the client does get to keep.
//
// Unbounded by design: a sticker's document is a few hundred bytes, and a
// session is not going to browse enough distinct stickers to make that add up.
type stickerDocCache struct {
	mu   sync.Mutex
	docs map[int64]domain.DocumentRef
}

func newStickerDocCache() *stickerDocCache {
	return &stickerDocCache{docs: make(map[int64]domain.DocumentRef)}
}

// remember records every sticker's document, keyed by its id.
func (c *stickerDocCache) remember(stickers []domain.Sticker) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range stickers {
		c.docs[s.Document.ID] = s.Document
	}
}

// get answers the document remembered for id, if any.
func (c *stickerDocCache) get(id int64) (domain.DocumentRef, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.docs[id]
	return d, ok
}

// rememberStickerDocs is a nil-safe convenience for the query methods: a
// failed fetch may still have decoded some stickers before the error, worth
// keeping; an owner with no cache (should not happen outside a test double)
// no-ops instead of panicking.
func (o *Owner) rememberStickerDocs(stickers []domain.Sticker) {
	if o.stickerDocs == nil {
		return
	}
	o.stickerDocs.remember(stickers)
}

// stickerDoc resolves a client-held sticker id back to its document.
func (o *Owner) stickerDoc(id int64) (domain.DocumentRef, bool) {
	if o.stickerDocs == nil {
		return domain.DocumentRef{}, false
	}
	return o.stickerDocs.get(id)
}
