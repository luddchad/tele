package ui

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/audio"
	"github.com/sorokin-vladimir/tele/internal/domain"
	vmedia "github.com/sorokin-vladimir/tele/internal/media"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/screens"
)

// createTempMediaFile creates an empty private (0600) temp file in tmpDir with
// the given extension. The caller owns the returned file and must Close it.
func createTempMediaFile(tmpDir, ext string) (*os.File, error) {
	f, err := os.CreateTemp(tmpDir, "tele-media-*"+ext)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(f.Name(), 0600)
	return f, nil
}

// writeTempMediaFile writes data to a private (0600) temp file in tmpDir with
// the given extension and returns its path.
func writeTempMediaFile(data []byte, tmpDir, ext string) (string, error) {
	f, err := createTempMediaFile(tmpDir, ext)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// openPathCommand builds the OS-specific command that hands a file to the
// default application for the given GOOS.
func openPathCommand(goos, name string) *exec.Cmd {
	switch goos {
	case "darwin":
		return exec.Command("open", name)
	case "windows":
		// Empty title arg keeps `start` from treating a quoted path as a title.
		return exec.Command("cmd", "/c", "start", "", name)
	default:
		return exec.Command("xdg-open", name)
	}
}

func startAndReap(name string) {
	cmd := openPathCommand(runtime.GOOS, name)
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// openPath hands a file to the OS default application. It is a variable so
// tests can stub out the external launch.
var openPath = startAndReap

// openURL hands a URL to the OS default handler (typically the web browser),
// reusing the same platform launcher as openPath. Variable so tests can stub it.
var openURL = startAndReap

// openURLCmd opens url off the update loop.
func openURLCmd(url string) tea.Cmd {
	return func() tea.Msg {
		openURL(url)
		return nil
	}
}

// handleOpen acts on the "open" action for the selected message: nothing when
// there is no openable target, opens directly for a single target, or presents
// the picker when several targets compete (media plus links).
func (m RootModel) handleOpen() (tea.Model, tea.Cmd) {
	if m.chat != nil {
		if _, _, ok := m.chat.SelectedMessagePoll(); ok {
			return m.openPollModal()
		}
	}
	targets := m.chat.SelectedMessageOpenTargets()
	switch len(targets) {
	case 0:
		return m, nil
	case 1:
		return m.openTarget(targets[0])
	default:
		m.openPicker = components.NewOpenPicker(targets, m.chat.PhotoContentCols())
		m.openPicker.SetMaxHeight(max(m.chat.MessageListHeight()-2, 5))
		return m, nil
	}
}

// openTarget acts on a single open-target of the selected message: links go to
// the browser, media to the in-app modal (external-player fallback for video).
func (m RootModel) openTarget(t components.OpenTarget) (tea.Model, tea.Cmd) {
	if t.PartIndex > 0 {
		return m.openAlbumPart(t.PartIndex)
	}
	switch t.Kind {
	case components.OpenTargetLink:
		return m, openURLCmd(t.URL)
	case components.OpenTargetBotButton:
		if t.Button == nil {
			return m, nil
		}
		btn := *t.Button
		switch btn.Kind {
		case domain.BotButtonURL:
			return m, openURLCmd(btn.URL)
		case domain.BotButtonCopy:
			return m, copyToClipboardCmd(btn.CopyText)
		case domain.BotButtonReply:
			return m.handleSendMsg(screens.SendMsgRequest{
				ChatID:  m.currentChatID,
				TopicID: m.currentTopicID,
				Text:    btn.Text,
			})
		case domain.BotButtonCallback:
			if m.owner == nil {
				return m, nil
			}
			ctx, owner, chatID, msgID := m.ctx, m.owner, m.currentChatID, t.MsgID
			data := append([]byte(nil), btn.Data...)
			label := btn.Text
			return m, func() tea.Msg {
				ans, err := owner.ClickBotButton(ctx, chatID, msgID, data)
				return botCallbackAnswerMsg{label: label, ans: ans, err: err}
			}
		}
	case components.OpenTargetVideo:
		if ref, ok := m.chat.SelectedMessageVideo(); ok {
			if useInAppVideoPlayer(m.imageMode, vmedia.HasFFmpeg()) {
				dur, sender := m.selectedVideoInfo()
				return m.openVideoModal(ref, m.chat.SelectedMessageID(), dur, sender)
			}
			return m.startVideoExternal(m.chat.SelectedMessageID(), m.selectedDownloadLabel())
		}
	case components.OpenTargetPhoto:
		if ref, ok := m.chat.SelectedMessagePhoto(); ok {
			sender, date := m.selectedPhotoInfo()
			return m.openPhotoModal(ref, m.chat.SelectedMessageID(), sender, date)
		}
	}
	return m, nil
}

// openAlbumPart opens media part i (1-based) of the selected album, seeded with
// the whole album so the modal can page across parts: photos and videos in the
// in-app modal, generic files via the download/open path.
func (m RootModel) openAlbumPart(i int) (tea.Model, tea.Cmd) {
	parts := m.chat.SelectedGroupMedia()
	idx := i - 1
	if idx < 0 || idx >= len(parts) {
		return m, nil
	}
	p := parts[idx]
	switch {
	case p.Photo != nil:
		return m.openPhotoModalAlbum(*p.Photo, p.MsgID, p.Sender, p.Date, parts, idx)
	case p.Doc != nil && p.Kind.IsVideo():
		if useInAppVideoPlayer(m.imageMode, vmedia.HasFFmpeg()) {
			return m.openVideoModalAlbum(*p.Doc, p.MsgID, p.DurSecs, p.Sender, parts, idx)
		}
		return m.startVideoExternal(p.MsgID, p.Sender)
	case p.Doc != nil:
		return m.startDocumentOpen(p.MsgID, p.Sender)
	}
	return m, nil
}

type botCallbackAnswerMsg struct {
	label string
	ans   domain.BotCallbackAnswer
	err   error
}

func (m RootModel) handleBotCallbackAnswer(msg botCallbackAnswerMsg) (RootModel, tea.Cmd) {
	if msg.err != nil {
		return m, func() tea.Msg { return errStatus("button", msg.err) }
	}
	var cmds []tea.Cmd
	if msg.ans.URL != "" {
		cmds = append(cmds, openURLCmd(msg.ans.URL))
	}
	if msg.ans.Message != "" {
		cmds = append(cmds, func() tea.Msg {
			return StatusErrMsg{Text: msg.ans.Message, Sev: components.SeverityInfo}
		})
	} else {
		m.statusBar.SetStatus("Pressed " + msg.label)
	}
	return m, tea.Batch(cmds...)
}

// SetURLOpenerForTest swaps the URL opener and returns a restore func, so tests
// can capture opened URLs without launching a browser.
func SetURLOpenerForTest(fn func(string)) func() {
	prev := openURL
	openURL = fn
	return func() { openURL = prev }
}

func openInViewer(img image.Image, tmpDir string) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		return
	}
	name, err := writeTempMediaFile(buf.Bytes(), tmpDir, ".jpg")
	if err != nil {
		return
	}
	openPath(name)
}

// handlePlayVoice toggles or starts in-app playback of the selected voice
// message. Degrades silently when no audio device is available.
func (m RootModel) handlePlayVoice() (RootModel, tea.Cmd) {
	ref, ok := m.chat.SelectedMessageVoice()
	if !ok {
		return m, nil
	}
	if m.voicePlayer == nil {
		pl, err := audio.NewPlayer()
		if err != nil {
			return m, nil // no audio device
		}
		m.voicePlayer = pl
	}
	if m.voicePlayer.Toggle(ref.ID) {
		m.voiceTickGen++
		if !m.voicePlayer.Paused() {
			return m, voiceTickCmd(m.voiceTickGen)
		}
		return m, nil // paused: stop ticking until resumed
	}
	return m, fetchVoiceCmd(m.ctx, m.owner, m.currentChatID, m.chat.SelectedMessageID(), ref.ID)
}
