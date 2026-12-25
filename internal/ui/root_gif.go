package ui

import (
	"context"
	"image"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	vmedia "github.com/sorokin-vladimir/tele/internal/media"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
)

// gifFPS is the inline GIF playback rate. gifFrameInterval is the tick period.
const gifFPS = 12

var gifFrameInterval = time.Second / gifFPS

// gifMaxFrames bounds decode memory for a single looping GIF.
const gifMaxFrames = 300

// gifFramesCacheCap bounds how many decoded GIF frame sets stay in memory
// within a single chat session.
const gifFramesCacheCap = 4

func (m *RootModel) touchGifFramesOrder(docID int64) {
	m.gifFramesOrder = touchID(m.gifFramesOrder, docID)
}

func (m *RootModel) cacheGifFrames(docID int64, frames []image.Image) {
	if m.gifFrames == nil {
		m.gifFrames = make(map[int64][]image.Image)
	}
	m.gifFrames[docID] = frames
	m.touchGifFramesOrder(docID)
	for len(m.gifFrames) > gifFramesCacheCap {
		evicted := false
		for i, id := range m.gifFramesOrder {
			if id == docID || id == m.gifActiveID {
				continue
			}
			delete(m.gifFrames, id)
			m.gifFramesOrder = append(m.gifFramesOrder[:i], m.gifFramesOrder[i+1:]...)
			evicted = true
			break
		}
		if !evicted {
			break
		}
	}
}

// gifSpinnerFrames is the braille spinner shown in a GIF badge while it downloads
// and decodes.
var gifSpinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// updateGifLoadingSpinner advances the loading-spinner glyph and tells the chat
// which GIF (if any) is still being fetched. A GIF is "loading" while it is the
// active selection but its frames are not decoded yet. Driven off the existing
// SpinnerTickMsg cadence — no dedicated ticker.
func (m *RootModel) updateGifLoadingSpinner() {
	if m.chat == nil {
		return
	}
	loadingID := int64(0)
	if m.gifActiveID != 0 && len(m.gifFrames[m.gifActiveID]) == 0 {
		loadingID = m.gifActiveID
	}
	if loadingID == 0 {
		m.chat.SetGifLoading(0, "")
		return
	}
	m.gifSpinnerIdx++
	glyph := gifSpinnerFrames[m.gifSpinnerIdx%len(gifSpinnerFrames)]
	m.chat.SetGifLoading(loadingID, glyph)
}

// saveGifFileCmd fetches a GIF's (or video sticker's) full file into the
// persistent media cache (deduplicated via singleflight) and reports its path
// for decoding.
func saveGifFileCmd(ctx context.Context, o Owner, chatID int64, msgID int, docID int64, _ string, isSticker bool, docW, docH int) tea.Cmd {
	return func() tea.Msg {
		path, err := o.FetchMedia(ctx, chatID, msgID, domain.DocFull)
		if err != nil {
			return gifLoadFailedMsg{docID: docID}
		}
		return gifFileReadyMsg{docID: docID, msgID: msgID, path: path, cached: true, isSticker: isSticker, w: docW, h: docH}
	}
}

// decodeGifCmd decodes a downloaded GIF temp file into frames sized to w×h px
// and removes the temp file afterwards.
func decodeGifCmd(ctx context.Context, docID int64, path string, w, h int) tea.Cmd {
	return decodeGifFileCmd(ctx, docID, path, w, h, true, false)
}

func decodeGifFileCmd(ctx context.Context, docID int64, path string, w, h int, removeAfter, isSticker bool) tea.Cmd {
	return func() tea.Msg {
		if removeAfter {
			defer func() { _ = os.Remove(path) }()
		}
		var (
			frames []image.Image
			err    error
		)
		if isSticker {
			frames, err = vmedia.DecodeStickerFrames(ctx, path, w, h, gifFPS, gifMaxFrames)
		} else {
			frames, err = vmedia.DecodeAllFrames(ctx, path, w, h, gifFPS, gifMaxFrames)
		}
		if err != nil || len(frames) == 0 {
			return gifLoadFailedMsg{docID: docID}
		}
		return gifFramesReadyMsg{docID: docID, frames: frames}
	}
}

// gifTickCmd schedules the next animation frame, tagged with the current gen.
func gifTickCmd(gen int) tea.Cmd {
	return tea.Tick(gifFrameInterval, func(time.Time) tea.Msg {
		return gifTickMsg{gen: gen}
	})
}

// stopGifAnim halts the active animation, resets the active gif to its first
// frame (so it doesn't freeze mid-loop), and bumps the generation so any
// in-flight tick is ignored.
func (m *RootModel) stopGifAnim() {
	if m.gifActiveID != 0 {
		if frames := m.gifFrames[m.gifActiveID]; len(frames) > 0 {
			m.imageCache.Add(m.gifActiveID, frames[0])
		}
	}
	m.gifActiveID = 0
	m.gifIdx = 0
	m.gifGen++
	// A frame still on its way belongs to the GIF stopped: the next one to
	// start must not wait for it.
	m.gifInFlight = false
	m.gifPayloads = nil
	m.gifPayloadDocID = 0
	m.gifPayloadCols = 0
	m.gifPayloadRows = 0
}

// selectedAnimatedMedia returns the selected GIF or WebM video sticker.
func (m RootModel) selectedAnimatedMedia() (doc domain.DocumentRef, isSticker bool, ok bool) {
	if m.chat == nil {
		return domain.DocumentRef{}, false, false
	}
	if ref, ok := m.chat.SelectedMessageGIF(); ok {
		return ref, false, true
	}
	if ref, ok := m.chat.SelectedMessageVideoSticker(); ok {
		return ref, true, true
	}
	return domain.DocumentRef{}, false, false
}

// reconcileGifAnim is called whenever the selected message changes. It stops any
// running animation and, if the new selection is a GIF or video sticker (Kitty
// + ffmpeg), starts (or kicks off downloading/decoding) its loop.
func (m RootModel) reconcileGifAnim() (RootModel, tea.Cmd) {
	m.stopGifAnim()

	if m.imageMode != media.ModeKitty || !vmedia.HasFFmpeg() || m.chat == nil {
		return m, nil
	}
	ref, isSticker, ok := m.selectedAnimatedMedia()
	if !ok {
		return m, nil
	}
	// GIFs with a static thumbnail wait until it is cached to size the decode
	// (and confirm the placement exists). Video stickers and GIFs lacking a
	// thumbnail decode from their document dimensions or a default size.
	if !isSticker && ref.ThumbSize != "" && !m.imageCache.Contains(ref.ID) {
		return m, nil
	}

	// Already decoded: start looping immediately.
	if frames, ok := m.gifFrames[ref.ID]; ok && len(frames) > 0 {
		m.touchGifFramesOrder(ref.ID)
		m.gifActiveID = ref.ID
		m.gifIdx = 0
		m.gifGen++
		return m, gifTickCmd(m.gifGen)
	}

	// Otherwise download the full file, then decode (handled by the msg chain).
	m.gifActiveID = ref.ID
	m.gifGen++
	return m, saveGifFileCmd(m.ctx, m.owner, m.currentChatID, m.chat.SelectedMessageID(), ref.ID, m.tmpDir, isSticker, ref.Width, ref.Height)
}

// ensureGifAnimForSelection starts the GIF or video sticker animation for the
// currently-selected message when it isn't already active. Unlike
// reconcileGifAnim it is idempotent for the active animation, so it is safe to
// call when a chat opens or a thumbnail arrives — cases where the newest media
// is selected by default but no key event fired.
func (m RootModel) ensureGifAnimForSelection() (RootModel, tea.Cmd) {
	if m.chat == nil {
		return m, nil
	}
	ref, _, ok := m.selectedAnimatedMedia()
	if !ok || m.gifActiveID == ref.ID {
		return m, nil
	}
	return m.reconcileGifAnim()
}

// handleGifFileReady decodes a freshly fetched GIF or video sticker at its
// display pixel size (avoiding per-frame CPU scaling on playback), unless the
// selection has already moved on.
func (m RootModel) handleGifFileReady(msg gifFileReadyMsg) (RootModel, tea.Cmd) {
	if m.gifActiveID != msg.docID {
		if !msg.cached {
			_ = os.Remove(msg.path) // selection moved on; drop temp file
		}
		return m, nil
	}
	w, h := 256, 256
	if thumb, ok := m.imageCache.Get(msg.docID); ok {
		b := thumb.Bounds()
		w, h = b.Dx(), b.Dy()
	} else if !msg.isSticker {
		w, h = gifPosterSize(msg.w, msg.h)
	}
	if m.chat != nil {
		cols, rows := m.chat.MediaBoxForID(msg.docID, w, h)
		if cw, ch := media.CellPx(); cw > 0 && ch > 0 && cols > 0 && rows > 0 {
			tw := int(float64(cols)*cw + 0.5)
			th := int(float64(rows)*ch + 0.5)
			if tw > 0 && th > 0 && tw <= 640 && th <= 640 {
				w, h = tw, th
			}
		}
	}
	return m, decodeGifFileCmd(m.ctx, msg.docID, msg.path, w, h, !msg.cached, msg.isSticker)
}

// handleGifFramesReady caches decoded frames and, if the gif is still the active
// selection, starts the loop.
func (m RootModel) handleGifFramesReady(msg gifFramesReadyMsg) (RootModel, tea.Cmd) {
	m.cacheGifFrames(msg.docID, msg.frames)
	if len(msg.frames) > 0 && !m.imageCache.Contains(msg.docID) && m.chat != nil {
		m.chat.SetImage(msg.docID, msg.frames[0])
	}
	if m.gifActiveID != msg.docID {
		return m, nil
	}
	m.gifIdx = 0
	m.gifGen++
	return m, gifTickCmd(m.gifGen)
}

// handleGifTick shows the frame written behind on the last tick, sends the
// next one behind, and re-arms. A frame is never written under the id on
// screen: Ghostty drops the image under an id as soon as new data for it
// arrives and draws nothing until that data is decoded, which blanked the GIF
// at every frame (#331). Stale ticks (older gen) are ignored.
func (m RootModel) handleGifTick(msg gifTickMsg) (RootModel, tea.Cmd) {
	if msg.gen != m.gifGen || m.gifActiveID == 0 {
		return m, nil
	}
	frames := m.gifFrames[m.gifActiveID]
	if len(frames) == 0 {
		return m, nil
	}
	// The terminal is given a frame's time after the write to decode it.
	if m.kittyStore.BackReady(m.gifActiveID) && m.gifBehind != nil &&
		m.clock().Sub(m.gifWrittenAt) >= gifFrameInterval {
		m.kittyStore.Swap(m.gifActiveID)
		m.imageCache.Add(m.gifActiveID, m.gifBehind)
	}
	m.gifIdx = (m.gifIdx + 1) % len(frames)
	// One frame at a time, as in the video modal: while the back id is taken
	// this frame is dropped, and the GIF keeps time (#331).
	if m.gifInFlight || m.kittyStore.BackReady(m.gifActiveID) {
		return m, gifTickCmd(m.gifGen)
	}
	frame := frames[m.gifIdx]
	frameIdx := m.gifIdx
	m.gifInFlight = true
	m.gifBehind = frame
	transmit := m.transmitGifFrameBehindCmd(m.gifActiveID, frameIdx, frame)
	return m, tea.Batch(transmit, gifTickCmd(m.gifGen))
}

func (m RootModel) transmitGifFrameBehindCmd(photoID int64, frameIdx int, img image.Image) tea.Cmd {
	if m.imageMode != media.ModeKitty || img == nil {
		return nil
	}
	id := m.kittyStore.BackIDFor(photoID)
	b := img.Bounds()
	cols, rows := m.chat.MediaBoxForID(photoID, b.Dx(), b.Dy())
	if m.gifPayloadDocID == photoID && m.gifPayloadCols == cols && m.gifPayloadRows == rows &&
		frameIdx >= 0 && frameIdx < len(m.gifPayloads) && m.gifPayloads[frameIdx] != "" {
		payload := m.gifPayloads[frameIdx]
		return func() tea.Msg {
			seq := media.WrapFramePayload(id, payload, cols, rows)
			return kittyEncodedMsg{photoID: photoID, id: id, cols: cols, rows: rows, seq: seq, behind: true, frameIdx: -1}
		}
	}
	return func() tea.Msg {
		payload, err := media.EncodeFramePayload(img, cols)
		if err != nil {
			return gifFrameFailedMsg{photoID: photoID}
		}
		seq := media.WrapFramePayload(id, payload, cols, rows)
		return kittyEncodedMsg{photoID: photoID, id: id, cols: cols, rows: rows, seq: seq, behind: true, payload: payload, frameIdx: frameIdx}
	}
}

// GifFileReadyForTest runs saveGifFileCmd and returns the resulting document id
// and saved path (ok=false if it did not produce a gifFileReadyMsg).
func GifFileReadyForTest(o Owner, chatID int64, msgID int, docID int64, tmpDir string) (int64, string, bool) {
	msg := saveGifFileCmd(context.Background(), o, chatID, msgID, docID, tmpDir, false, 0, 0)()
	r, ok := msg.(gifFileReadyMsg)
	if !ok {
		return 0, "", false
	}
	return r.docID, r.path, true
}
