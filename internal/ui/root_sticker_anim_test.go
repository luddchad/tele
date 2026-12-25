package ui

import (
	"image"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
)

func TestIsVideoSticker(t *testing.T) {
	sticker := &domain.MediaRef{Kind: domain.MediaSticker}
	assert.True(t, domain.IsVideoSticker(sticker, &domain.DocumentRef{MimeType: "video/webm"}))
	assert.False(t, domain.IsVideoSticker(sticker, &domain.DocumentRef{MimeType: "image/webp"}))
	assert.False(t, domain.IsVideoSticker(sticker, &domain.DocumentRef{MimeType: "application/x-tgsticker"}))
	assert.False(t, domain.IsVideoSticker(&domain.MediaRef{Kind: domain.MediaGIF}, &domain.DocumentRef{MimeType: "video/webm"}))
	assert.False(t, domain.IsVideoSticker(nil, &domain.DocumentRef{MimeType: "video/webm"}))
}

func TestPendingDownloadCmds_StickersByKind(t *testing.T) {
	o := newOwnerStub(store.NewMemory())
	m := newRootInternal(store.NewMemory(), 50).WithOwner(o)
	m.imageMode = media.ModeKitty

	msgs := []domain.Message{
		{
			ID: 1, ChatID: 1, Date: time.Unix(1, 0),
			Media:    &domain.MediaRef{Kind: domain.MediaSticker},
			Document: &domain.DocumentRef{ID: 101, MimeType: "image/webp"},
		},
		{
			ID: 2, ChatID: 1, Date: time.Unix(2, 0),
			Media:    &domain.MediaRef{Kind: domain.MediaSticker},
			Document: &domain.DocumentRef{ID: 102, MimeType: "application/x-tgsticker", ThumbSize: "m"},
		},
		{
			ID: 3, ChatID: 1, Date: time.Unix(3, 0),
			Media:    &domain.MediaRef{Kind: domain.MediaSticker},
			Document: &domain.DocumentRef{ID: 103, MimeType: "video/webm", ThumbSize: "m"},
		},
	}

	cmd := m.pendingDownloadCmds(msgs)
	require.NotNil(t, cmd)
	runCmdTree(cmd)

	slots := map[int]domain.MediaSlot{}
	for _, fk := range o.fetched {
		slots[fk.msgID] = fk.slot
	}
	assert.Equal(t, domain.DocFull, slots[1], "static webp sticker fetches full doc")
	assert.Equal(t, domain.DocThumb, slots[2], "tgs sticker fetches thumb")
	assert.Equal(t, domain.DocThumb, slots[3], "webm sticker fetches thumb")
}

func TestSelectedMessageVideoSticker(t *testing.T) {
	ml := components.NewMessageList(60, 20)
	ml.SetMessages([]domain.Message{
		{
			ID: 10, ChatID: 1, Date: time.Unix(1, 0),
			Media:    &domain.MediaRef{Kind: domain.MediaSticker},
			Document: &domain.DocumentRef{ID: 55, MimeType: "video/webm"},
		},
	})
	ref, ok := ml.SelectedMessageVideoSticker()
	require.True(t, ok)
	assert.Equal(t, int64(55), ref.ID)

	ml.SetMessages([]domain.Message{
		{
			ID: 11, ChatID: 1, Date: time.Unix(2, 0),
			Media:    &domain.MediaRef{Kind: domain.MediaSticker},
			Document: &domain.DocumentRef{ID: 56, MimeType: "image/webp"},
		},
	})
	_, ok = ml.SelectedMessageVideoSticker()
	assert.False(t, ok)
}

func TestPreviewImageID_WebmStickerWithoutThumb(t *testing.T) {
	ml := components.NewMessageList(60, 20)
	ml.SetImageMode(media.ModeKitty)
	msg := domain.Message{
		ID: 1, ChatID: 1,
		Media:    &domain.MediaRef{Kind: domain.MediaSticker},
		Document: &domain.DocumentRef{ID: 77, MimeType: "video/webm"},
	}
	id, ok := ml.PreviewImageIDForTest(msg)
	require.True(t, ok)
	assert.Equal(t, int64(77), id)
}

func TestHandleGifFramesReady_SeedsFrameZeroAndStartsLoop(t *testing.T) {
	m := newRootInternal(store.NewMemory(), 50)
	m.chat.SetKnownImages(m.imageCache)
	m.gifActiveID = 99
	frame0 := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	frame1 := image.NewNRGBA(image.Rect(0, 0, 8, 8))

	m, cmd := m.handleGifFramesReady(gifFramesReadyMsg{
		docID:  99,
		frames: []image.Image{frame0, frame1},
	})
	require.NotNil(t, cmd)
	got, ok := m.imageCache.Get(99)
	require.True(t, ok)
	assert.Equal(t, frame0, got)
	assert.Len(t, m.gifFrames[99], 2)
}
