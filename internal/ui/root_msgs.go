package ui

import (
	"image"

	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

type PhotoReadyMsg struct {
	PhotoID int64
	Image   image.Image
}

// gifFileReadyMsg carries the file path of a downloaded GIF (the full MP4),
// ready to be decoded into frames. cached indicates the file lives in the
// persistent media cache and must not be deleted after decoding.
type gifFileReadyMsg struct {
	docID     int64
	msgID     int
	path      string
	cached    bool
	isSticker bool
	w         int
	h         int
}

// gifFramesReadyMsg carries the decoded frames of a GIF, ready to cache and loop.
type gifFramesReadyMsg struct {
	docID  int64
	frames []image.Image
}

// gifTickMsg advances the active GIF animation by one frame. gen guards against
// stale ticks from a previous selection.
type gifTickMsg struct {
	gen int
}

// videoProbedMsg carries a prepared local path or progressive URL. target
// identifies this exact open, including close/reopen of the same document.
type videoProbedMsg struct {
	target      *videoPlayer
	path        string
	w, h        int
	release     func()
	progressive bool
	err         error
}

type videoFrameMsg struct {
	target *videoPlayer
	source frameSource
	frame  image.Image
	ok     bool
	err    error
}

// videoTickMsg advances the modal video by one frame. gen drops stale ticks.
type videoTickMsg struct{ gen int }

// videoFrameEncodedMsg carries a modal frame encoded for the terminal, to be
// written under the back id; gen drops one from a closed or reopened modal.
type videoFrameEncodedMsg struct {
	gen int
	id  uint32 // the image id the frame was encoded for
	seq string
}

// videoFrameWrittenMsg reports that a modal frame is written under the back
// id, so the next tick may show it (#331).
type videoFrameWrittenMsg struct{ gen int }

type FullPhotoReadyMsg struct {
	PhotoID int64
	Image   image.Image
}

// kittyEncodedMsg reports that a photo's Kitty placement was encoded
// successfully and carries the sequence to write to the terminal. It is emitted
// only on encode success, so a failed encode never advances to marking the image
// ready (which would leave the cell blank while the store falsely reports Ready).
// See issue #95.
type kittyEncodedMsg struct {
	photoID int64
	id      uint32 // the image id the photo was encoded for
	cols    int
	rows    int
	seq     string
	// behind says the frame goes under the photo's back id, to be swapped in
	// at the next tick of its animation (#331).
	behind bool
	// payload and frameIdx cache encoded GIF frames for loop 2+ reuse.
	payload  string
	frameIdx int
}

// gifFrameFailedMsg reports that a frame of an animated photo failed to
// encode, so its animation stops waiting for it (#331).
type gifFrameFailedMsg struct{ photoID int64 }

// gifLoadFailedMsg reports that fetching or decoding a GIF/video sticker failed
// so the loading spinner does not run forever.
type gifLoadFailedMsg struct{ docID int64 }

// fullPhotoFailedMsg reports that fetching/decoding a full-quality photo failed
// while the viewer had no preview image yet.
type fullPhotoFailedMsg struct{ photoID int64 }

// kittyTransmittedMsg is emitted after a photo's Kitty virtual placement has
// been written to the terminal. Only then is the image marked ready, so the
// placeholder grid is never painted before the placement exists.
type kittyTransmittedMsg struct {
	photoID int64
	cols    int
	behind  bool
}

// voicePlayReadyMsg carries a downloaded voice file ready to be played.
type voicePlayReadyMsg struct {
	docID int64
	data  []byte
}

// voiceTickMsg drives the voice playback position/playhead updates.
type voiceTickMsg struct{ gen int }

// retransmitTickMsg fires after the photo-width debounce window. Only the tick
// whose gen matches the latest scheduled one performs the retransmit; earlier
// ticks were superseded by a newer width change.
type retransmitTickMsg struct {
	gen int
}

type clearTypingMsg struct{ serial int }

// msgHighlightFadeMsg advances the jump-to message-bubble highlight fade by one
// step. serial guards against stale ticks from a superseded highlight.
type msgHighlightFadeMsg struct{ serial int }

// chatHighlightFadeMsg advances the chat-list row highlight fade by one step.
// serial guards against stale ticks from a superseded highlight.
type chatHighlightFadeMsg struct{ serial int }

// StatusErrMsg surfaces a transient, severity-tagged error in the status bar.
type StatusErrMsg struct {
	Text string
	Sev  components.Severity
}

// ClearStatusErrMsg clears the status-bar error identified by Serial.
type ClearStatusErrMsg struct{ Serial int }

// documentOpenDoneMsg reports completion of an external-player document open
// started via startDocumentOpen. serial identifies the status-bar download
// indicator to clear. errText is empty on success; on failure it carries the
// error text and sev its severity.
type documentOpenDoneMsg struct {
	serial  int
	errText string
	sev     components.Severity
}

// fileDownloadDoneMsg reports completion of a file download started via
// startFileDownload. serial identifies the status-bar download indicator to
// clear. text is the "Saved to <path>" confirmation on success or the error
// text on failure, with sev distinguishing them.
type fileDownloadDoneMsg struct {
	serial int
	text   string
	sev    components.Severity
}

// chatLoadErrMsg reports a failed chat-open history load.
type chatLoadErrMsg struct {
	chatID int64
	text   string
}
