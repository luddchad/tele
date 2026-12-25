package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	vmedia "github.com/sorokin-vladimir/tele/internal/media"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/keys"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// useInAppVideoPlayer reports whether a video should open in the in-app modal
// (Kitty graphics + ffmpeg available) rather than the external system player.
func useInAppVideoPlayer(mode media.Mode, hasFFmpeg bool) bool {
	return mode == media.ModeKitty && hasFFmpeg
}

// videoPlayer owns the modal's playback context, source, double-buffered
// Kitty frame state (#331), and progressive stream lifecycle.
type videoPlayer struct {
	docID       int64
	streamSeq   uint64
	path        string // local file or private loopback URL
	ctx         context.Context
	cancel      context.CancelFunc
	release     func()
	chatID      int64
	msgID       int
	progressive bool
	readPending bool
	durSecs     int
	title       string // sender name, shown on the top border
	frame       image.Image
	cols        int
	rows        int

	// behind is the frame sent under the back id, shown at a later tick once
	// it is written (#331). inFlight says it is being encoded or written, and
	// writtenAt when it was written.
	behind    image.Image
	inFlight  bool
	writtenAt time.Time

	source     frameSource
	playing    bool
	posFrames  int // frames shown since the loop's start (position = posFrames/videoFPS)
	gen        int // bumped on (re)open/close to drop stale ticks
	spinnerIdx int // loading-spinner glyph index while no frame has been shown
	// album is the full set of media parts when this video belongs to an album,
	// empty for a lone video; albumIdx is the index of the shown part. They drive
	// left/right paging across the album.
	album    []components.GroupMediaRef
	albumIdx int
}

// frameSource is where the modal takes its frames from: ffmpeg decoding the
// file or stream (vmedia.FrameSource), or a test's own.
type frameSource interface {
	// Next is the next frame; false at the end of the stream.
	Next() (image.Image, bool)
	Err() error
	Close() error
}

// videoFPS is the modal playback rate. videoFrameInterval is the tick period.
const videoFPS = 15

var videoFrameInterval = time.Second / videoFPS

func videoTickCmd(gen int) tea.Cmd {
	return tea.Tick(videoFrameInterval, func(time.Time) tea.Msg { return videoTickMsg{gen: gen} })
}

// fmtClock renders whole seconds as m:ss.
func fmtClock(secs int) string {
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// modalImageBox sizes a modal image to fit ~90% of the terminal while keeping the
// source aspect ratio. Unlike PhotoBox (tuned for inline chat photos with a
// 2/3-pane and long-side cap) it fills the modal area, and rows come from
// PhotoRows so a transmitted frame exactly fills the cols×rows placement (no
// empty band, correct portrait/landscape aspect). reservedRows subtracts extra
// content rows from the height budget (e.g. the video progress bar) beyond the
// two borders.
func (m RootModel) modalImageBox(imgW, imgH, reservedRows int) (int, int) {
	if imgW <= 0 || imgH <= 0 {
		return 0, 0
	}
	aspect := media.CellAspect()
	maxCols := m.width*9/10 - 2 // leave room for the side borders
	if maxCols < 1 {
		maxCols = 1
	}
	maxRows := m.height*9/10 - 2 - reservedRows // top + bottom border + reserved
	if maxRows < 1 {
		maxRows = 1
	}
	cols := maxCols
	rows := media.PhotoRows(imgW, imgH, cols, aspect)
	if rows > maxRows {
		// rows is linear in cols; shrink cols to land within the height budget.
		cols = cols * maxRows / rows
		if cols < 1 {
			cols = 1
		}
		rows = media.PhotoRows(imgW, imgH, cols, aspect)
		if rows > maxRows {
			rows = maxRows
		}
	}
	return cols, rows
}

// videoModalBox sizes the video modal, reserving one content row for the progress
// bar under the image.
func (m RootModel) videoModalBox(imgW, imgH int) (int, int) {
	return m.modalImageBox(imgW, imgH, 1)
}

// openVideoSourceCmd obtains a progressive capability before probing. When
// knownW and knownH are positive, ffprobe is skipped entirely so playback
// starts immediately. Failure falls back once to the full-file path.
func openVideoSourceCmd(ctx context.Context, o Owner, chatID int64, msgID int, tmpDir string, target *videoPlayer, localOnly bool, knownW, knownH int) tea.Cmd {
	seq := target.streamSeq
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		var path string
		var err error
		release := func() {}
		if localOnly {
			path, err = o.SaveMedia(ctx, chatID, msgID, domain.DocFull, tmpDir, "")
			if err == nil && path != "" {
				var once sync.Once
				release = func() { once.Do(func() { _ = os.Remove(path) }) }
			}
		} else {
			path, release, err = playbackSource(ctx, o, chatID, msgID, tmpDir, seq)
		}
		if err != nil {
			return videoProbedMsg{target: target, err: err}
		}
		progressive := strings.HasPrefix(path, "http://127.0.0.1:")
		if knownW > 0 && knownH > 0 {
			if ctx.Err() != nil {
				release()
				return nil
			}
			return videoProbedMsg{target: target, path: path, w: knownW, h: knownH, release: release, progressive: progressive}
		}
		probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		meta, probeErr := vmedia.ProbeVideo(probeCtx, path)
		cancel()
		if probeErr != nil && progressive && ctx.Err() == nil {
			release()
			return openVideoSourceCmd(ctx, o, chatID, msgID, tmpDir, target, true, 0, 0)()
		}
		if ctx.Err() != nil {
			release()
			return nil
		}
		w, h := 1920, 1080
		if probeErr == nil && meta.Width > 0 && meta.Height > 0 {
			w, h = meta.Width, meta.Height
		}
		return videoProbedMsg{target: target, path: path, w: w, h: h, release: release, progressive: progressive}
	}
}

// videoPlayerKey is the stable KittyStore key for the modal's image id, distinct
// from any message photo/document id.
const videoPlayerKey int64 = -1000

func mustCellW() float64 { w, _ := media.CellPx(); return w }
func mustCellH() float64 { _, h := media.CellPx(); return h }

// transmitFrameToID writes a Kitty transmit-and-place for a specific id via
// tea.Raw using fast PNG encoding.
func transmitFrameToID(id uint32, frame image.Image, cols, rows int) tea.Cmd {
	return func() tea.Msg {
		seq, err := media.TransmitFrameSeq(id, frame, cols, rows)
		if err != nil {
			return nil
		}
		return tea.Raw(seq)()
	}
}

// encodeFrameCmd encodes a modal frame as a Kitty transmit-and-place under id,
// for handleVideoFrameEncoded to write.
func encodeFrameCmd(gen int, id uint32, frame image.Image, cols, rows int) tea.Cmd {
	return func() tea.Msg {
		seq, err := media.TransmitFrameSeq(id, frame, cols, rows)
		if err != nil {
			// Reported all the same, with nothing to write, so the modal stops
			// waiting for this frame and takes the next.
			return videoFrameEncodedMsg{gen: gen, id: id}
		}
		return videoFrameEncodedMsg{gen: gen, id: id, seq: seq}
	}
}

// handleVideoFrameEncoded writes an encoded frame, then reports it written.
// A frame that failed to encode is dropped, and so is one encoded for an id
// that is no longer the back one: it would be written under the id on screen.
func (m RootModel) handleVideoFrameEncoded(msg videoFrameEncodedMsg) (RootModel, tea.Cmd) {
	if m.videoPlayer == nil || msg.gen != m.videoPlayer.gen {
		return m, nil
	}
	if msg.seq == "" || msg.id != m.kittyStore.BackIDFor(videoPlayerKey) {
		m.videoPlayer.inFlight = false
		return m, nil
	}
	seq, gen := msg.seq, msg.gen
	return m, tea.Sequence(
		func() tea.Msg { return tea.Raw(seq)() },
		func() tea.Msg { return videoFrameWrittenMsg{gen: gen} },
	)
}

// handleVideoFrameWritten marks the frame written behind ready to be shown.
func (m RootModel) handleVideoFrameWritten(msg videoFrameWrittenMsg) (RootModel, tea.Cmd) {
	if m.videoPlayer == nil || msg.gen != m.videoPlayer.gen {
		return m, nil
	}
	m.kittyStore.MarkBackTransmitted(videoPlayerKey, m.videoPlayer.cols)
	m.videoPlayer.inFlight = false
	m.videoPlayer.writtenAt = m.clock()
	return m, nil
}

// selectedVideoInfo returns the selected message's video duration (seconds) and
// sender display name, or zero values if unknown.
func (m RootModel) selectedVideoInfo() (int, string) {
	if m.chat == nil {
		return 0, ""
	}
	msg, ok := m.windowMessage(m.chat.SelectedMessageID())
	if !ok {
		return 0, ""
	}
	dur := 0
	if msg.Media != nil {
		dur = msg.Media.Duration
	}
	return dur, msg.SenderName
}

// openVideoModal opens the modal shell immediately (so the loading spinner shows
// while the stream or file opens) and kicks off progressive loading.
func (m RootModel) openVideoModal(ref domain.DocumentRef, msgID, durSecs int, sender string) (RootModel, tea.Cmd) {
	var closeCmd tea.Cmd
	m, closeCmd = m.closeVideoPlayer()
	m.cancelExternalVideo()
	ctx, cancel := context.WithCancel(m.ctx)
	knownW, knownH := ref.Width, ref.Height
	if knownW <= 0 || knownH <= 0 {
		if thumb, ok := m.imageCache.Get(ref.ID); ok && thumb != nil {
			b := thumb.Bounds()
			if b.Dx() > 0 && b.Dy() > 0 {
				knownW, knownH = b.Dx(), b.Dy()
			}
		}
	}
	boxW, boxH := 16, 9
	if knownW > 0 && knownH > 0 {
		boxW, boxH = knownW, knownH
	}
	cols, rows := m.videoModalBox(boxW, boxH)
	vp := &videoPlayer{
		docID:     ref.ID,
		streamSeq: playbackSequence.Add(1),
		ctx:       ctx,
		cancel:    cancel,
		chatID:    m.currentChatID,
		msgID:     msgID,
		durSecs:   durSecs,
		title:     sender,
		cols:      cols,
		rows:      rows,
	}
	m.videoPlayer = vp
	return m, tea.Batch(closeCmd, openVideoSourceCmd(ctx, m.owner, m.currentChatID, msgID, m.tmpDir, vp, false, knownW, knownH))
}

// openVideoModalAlbum opens a video that is part of an album, recording the full
// album and current index so left/right can page across parts.
func (m RootModel) openVideoModalAlbum(ref domain.DocumentRef, msgID, durSecs int, sender string, album []components.GroupMediaRef, idx int) (RootModel, tea.Cmd) {
	m, cmd := m.openVideoModal(ref, msgID, durSecs, sender)
	if m.videoPlayer != nil {
		m.videoPlayer.album = album
		m.videoPlayer.albumIdx = idx
	}
	return m, cmd
}

// handleVideoProbed sizes the box to the real aspect and opens the frame stream.
func (m RootModel) handleVideoProbed(msg videoProbedMsg) (RootModel, tea.Cmd) {
	if m.videoPlayer == nil || m.videoPlayer != msg.target {
		if msg.release != nil {
			msg.release()
		}
		return m, nil
	}
	if msg.err != nil {
		var closeCmd tea.Cmd
		m, closeCmd = m.closeVideoPlayer()
		return m, tea.Batch(closeCmd, func() tea.Msg { return errStatus("play video", msg.err) })
	}
	m.videoPlayer.path = msg.path
	m.videoPlayer.release = msg.release
	m.videoPlayer.progressive = msg.progressive
	cols, rows := m.videoModalBox(msg.w, msg.h)
	m.videoPlayer.cols = cols
	m.videoPlayer.rows = rows
	w := min(int(float64(cols)*mustCellW()+0.5), 2048)
	h := min(int(float64(rows)*mustCellH()+0.5), 2048)
	src, err := vmedia.OpenFrameSource(m.videoPlayer.ctx, msg.path, w, h, videoFPS)
	if err != nil {
		return m.videoDecodeFailed(err)
	}
	m.videoPlayer.source = src
	m.videoPlayer.playing = true
	m.videoPlayer.posFrames = 0
	m.videoGeneration++
	m.videoPlayer.gen = m.videoGeneration
	// Kick off frame 1 immediately rather than waiting a full tick interval.
	vp := m.videoPlayer
	vp.readPending = true
	readCmd := func() tea.Msg {
		frame, ok := src.Next()
		var err error
		if !ok {
			err = src.Err()
		}
		return videoFrameMsg{target: vp, source: src, frame: frame, ok: ok, err: err}
	}
	return m, tea.Batch(readCmd, videoTickCmd(vp.gen))
}

// handleVideoTick swaps the frame written behind on a prior tick onto screen
// (#331), and kicks off an async frame read when none is pending so a slow
// network read never blocks close, pause, or album paging.
func (m RootModel) handleVideoTick(msg videoTickMsg) (RootModel, tea.Cmd) {
	vp := m.videoPlayer
	if vp == nil || vp.source == nil || msg.gen != vp.gen || !vp.playing {
		return m, nil
	}
	// The terminal is given a frame's time after the write to decode it.
	if m.kittyStore.BackReady(videoPlayerKey) && m.clock().Sub(vp.writtenAt) >= videoFrameInterval {
		m.kittyStore.Swap(videoPlayerKey)
		vp.frame = vp.behind
		m.imageCache.Add(videoPlayerKey, vp.frame)
	}
	if vp.readPending {
		return m, videoTickCmd(vp.gen)
	}
	vp.readPending = true
	src := vp.source
	readCmd := func() tea.Msg {
		frame, ok := src.Next()
		var err error
		if !ok {
			err = src.Err()
		}
		return videoFrameMsg{target: vp, source: src, frame: frame, ok: ok, err: err}
	}
	return m, tea.Batch(readCmd, videoTickCmd(vp.gen))
}

func (m RootModel) videoDecodeFailed(err error) (RootModel, tea.Cmd) {
	vp := m.videoPlayer
	if vp != nil && vp.progressive && vp.ctx != nil && vp.ctx.Err() == nil {
		if vp.source != nil {
			_ = vp.source.Close()
			vp.source = nil
		}
		if vp.release != nil {
			vp.release()
			vp.release = nil
		}
		vp.progressive = false
		return m, openVideoSourceCmd(vp.ctx, m.owner, vp.chatID, vp.msgID, m.tmpDir, vp, true, 0, 0)
	}
	var closeCmd tea.Cmd
	m, closeCmd = m.closeVideoPlayer()
	return m, tea.Batch(closeCmd, func() tea.Msg { return errStatus("play video", err) })
}

func (m RootModel) handleVideoFrame(msg videoFrameMsg) (RootModel, tea.Cmd) {
	vp := m.videoPlayer
	if vp == nil || vp != msg.target || vp.source != msg.source {
		return m, nil
	}
	vp.readPending = false
	if !msg.ok {
		_ = vp.source.Close()
		vp.source = nil
		if msg.err != nil || vp.posFrames == 0 {
			err := msg.err
			if err == nil {
				err = errors.New("video produced no frames")
			}
			return m.videoDecodeFailed(err)
		}
		w := min(int(float64(vp.cols)*mustCellW()+0.5), 2048)
		h := min(int(float64(vp.rows)*mustCellH()+0.5), 2048)
		src, err := vmedia.OpenFrameSource(vp.ctx, vp.path, w, h, videoFPS)
		if err != nil {
			return m.videoDecodeFailed(err)
		}
		vp.source = src
		vp.posFrames = 0
		return m, nil
	}
	if !vp.playing {
		return m, nil
	}
	// The stream keeps time whether or not this frame is shown.
	vp.posFrames++
	// One frame at a time: while the back id is taken, drop this frame (#331).
	if vp.inFlight || m.kittyStore.BackReady(videoPlayerKey) {
		return m, nil
	}
	vp.inFlight = true
	vp.behind = msg.frame
	id := m.kittyStore.BackIDFor(videoPlayerKey)
	return m, encodeFrameCmd(vp.gen, id, msg.frame, vp.cols, vp.rows)
}

// clock is the time animations are timed by.
func (m RootModel) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// videoSpinnerGlyph returns the loading-spinner glyph for the given index,
// reusing the GIF spinner frames.
func videoSpinnerGlyph(idx int) string {
	return gifSpinnerFrames[idx%len(gifSpinnerFrames)]
}

// updateVideoSpinner advances the modal's loading spinner while no frame has been
// shown yet. Driven off the existing SpinnerTickMsg cadence — no extra ticker.
func (m *RootModel) updateVideoSpinner() {
	if m.videoPlayer != nil && m.videoPlayer.frame == nil {
		m.videoPlayer.spinnerIdx++
	}
}

// togglePlay flips play/pause and bumps gen so a pending tick from before a
// rapid pause/resume cannot create a duplicate 15 fps loop.
func (m RootModel) togglePlay() RootModel {
	if m.videoPlayer != nil {
		m.videoPlayer.playing = !m.videoPlayer.playing
		m.videoPlayer.gen++
	}
	return m
}

// closeVideoPlayer tears down the overlay, stops ffmpeg, deletes its Kitty
// placements (front and back), and drops the frame.
func (m RootModel) closeVideoPlayer() (RootModel, tea.Cmd) {
	if m.videoPlayer == nil {
		return m, nil
	}
	if m.videoPlayer.cancel != nil {
		m.videoPlayer.cancel()
	}
	if m.videoPlayer.source != nil {
		_ = m.videoPlayer.source.Close()
	}
	if m.videoPlayer.release != nil {
		m.videoPlayer.release()
	}
	m.videoPlayer.gen++
	m.imageCache.Remove(videoPlayerKey)
	var cmd tea.Cmd
	if m.imageMode == media.ModeKitty {
		if seq := m.kittyStore.DeleteLiveSeq([]int64{videoPlayerKey}); seq != "" {
			cmd = func() tea.Msg { return tea.Raw(seq)() }
		}
	}
	// A frame written behind belongs to this video: the next one opened
	// must not swap it in.
	m.kittyStore.Untransmit(videoPlayerKey)
	m.videoPlayer = nil
	return m, cmd
}

// handleVideoPlayerKey handles keys while the modal is open: q/esc close, o opens
// the external player (or Quick Look on macOS), space toggles play/pause.
func (m RootModel) handleVideoPlayerKey(keyStr string) (RootModel, tea.Cmd) {
	// Normalize so the keys work regardless of keyboard layout (e.g. Russian).
	switch keys.NormalizeKey(keyStr) {
	case "esc":
		return m.closeVideoPlayer()
	case "right", "l":
		return m.pageModal(1)
	case "left", "h":
		return m.pageModal(-1)
	case "o":
		if m.videoPlayer != nil {
			msgID, title := m.videoPlayer.msgID, m.videoPlayer.title
			var closeCmd tea.Cmd
			m, closeCmd = m.closeVideoPlayer()
			var extCmd tea.Cmd
			m, extCmd = m.startVideoExternal(msgID, title)
			return m, tea.Batch(closeCmd, extCmd)
		}
		return m, nil
	case " ", "space":
		m = m.togglePlay()
		if m.videoPlayer != nil && m.videoPlayer.playing {
			return m, videoTickCmd(m.videoPlayer.gen)
		}
		return m, nil
	}
	return m, nil
}

// videoFooterHints renders the modal hint bar in the app's status-bar style; the
// space action reflects the current state (pause while playing, play while paused).
func videoFooterHints(playing, hasAlbum bool) string {
	space := "play"
	if playing {
		space = "pause"
	}
	hints := [][2]string{{"space", space}}
	if hasAlbum {
		hints = append(hints, [2]string{"←/→", "browse"})
	}
	hints = append(hints, [2]string{"o", "external"}, [2]string{"esc", "close"})
	return components.OverlayHint(hints, nil)
}

// videoProgressRow renders a full-width filled bar for posFrames/totalFrames.
func videoProgressRow(posFrames, totalFrames, width int) string {
	if width < 1 {
		width = 1
	}
	frac := 0.0
	if totalFrames > 0 {
		frac = float64(posFrames) / float64(totalFrames)
		if frac > 1 {
			frac = 1
		}
	}
	filled := int(frac*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	return strings.Repeat("▰", filled) + strings.Repeat("▱", width-filled)
}

// modalBorder builds one border edge of width innerW+2: a corner, an optional
// left label, a mid-char fill, an optional right label, and the closing corner.
// Labels are dropped (right first, then left) when they would exceed innerW.
func modalBorder(cornerL, mid, cornerR, leftLabel, rightLabel string, innerW int) string {
	ll := lipgloss.Width(leftLabel)
	rl := lipgloss.Width(rightLabel)
	if ll+rl > innerW {
		rightLabel, rl = "", 0
	}
	if ll+rl > innerW {
		leftLabel, ll = "", 0
	}
	fill := innerW - ll - rl
	if fill < 0 {
		fill = 0
	}
	return cornerL + leftLabel + strings.Repeat(mid, fill) + rightLabel + cornerR
}

// modalBoxLines renders the bordered modal: top border with the title on it,
// content rows (each = left border + content row + right border), and a bottom
// border with hints on the left and rightLabel on the right. Each line is
// innerW+2 display cells wide.
func modalBoxLines(content []string, innerW int, title, hints, rightLabel string) []string {
	bd := lipgloss.RoundedBorder()
	lines := make([]string, 0, len(content)+2)
	lines = append(lines, modalBorder(bd.TopLeft, bd.Top, bd.TopRight, label(title), "", innerW))
	for _, c := range content {
		lines = append(lines, bd.Left+c+bd.Right)
	}
	lines = append(lines, modalBorder(bd.BottomLeft, bd.Bottom, bd.BottomRight, label(hints), label(rightLabel), innerW))
	return lines
}

// label wraps a non-empty border label in single spaces; empty stays empty.
func label(s string) string {
	if s == "" {
		return ""
	}
	return " " + s + " "
}

// videoPlayerView composites the bordered modal over base (the chat), centered.
// Geometry uses the known cols/rows + integer stamping so Kitty placeholders are
// never measured with lipgloss.
func (m RootModel) videoPlayerView(base string) string {
	vp := m.videoPlayer
	if vp == nil {
		return base
	}
	// Image rows, or a spinner while still loading.
	var content []string
	if vp.frame != nil {
		id := m.kittyStore.IDFor(videoPlayerKey)
		content = media.PlaceholderLines(id, vp.cols, vp.rows)
	} else {
		blank := theme.Pad(vp.cols)
		content = make([]string, vp.rows)
		for i := range content {
			content[i] = blank
		}
		if vp.rows > 0 {
			// Center "loading…" both vertically (middle row) and horizontally.
			line := theme.S().Body.Render(videoSpinnerGlyph(vp.spinnerIdx) + " opening video…")
			if lp := (vp.cols - lipgloss.Width(line)) / 2; lp > 0 {
				line = theme.Pad(lp) + line
			}
			line += theme.PadTo(lipgloss.Width(line), vp.cols)
			content[vp.rows/2] = line
		}
	}
	// Progress bar row under the image (inside the box).
	content = append(content, videoProgressRow(vp.posFrames, vp.durSecs*videoFPS, vp.cols))

	posSecs := vp.posFrames / videoFPS
	timeStr := fmtClock(posSecs) + " / " + fmtClock(vp.durSecs)
	box := modalBoxLines(content, vp.cols, vp.title, videoFooterHints(vp.playing, len(vp.album) > 1), timeStr)

	boxW := vp.cols + 2
	left := (m.width - boxW) / 2
	if left < 0 {
		left = 0
	}
	top := (m.height - len(box)) / 2
	if top < 0 {
		top = 0
	}
	return stampBoxOverlay(base, box, top, left, boxW, m.height)
}
