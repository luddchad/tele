package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

// clipboardImagePastedMsg reports a file-manager paste, clipboard image, or
// clipboard extraction failure. Plain text continues to use tea.PasteMsg.
type clipboardImagePastedMsg struct {
	paths  []string
	isTemp bool
	err    error
}

// readClipboardForComposerCmd runs off the update loop. It checks copied files
// first (macOS Finder puts both a file URL and the file's icon thumbnail on the
// pasteboard, so files must win over images), then clipboard images, and
// finally plain text. A single tea.Cmd yields one message, so the error path
// defers its text fallback to the handler.
func readClipboardForComposerCmd(tmpDir string) tea.Cmd {
	return func() tea.Msg {
		paths, fileErr := clipFileReader()
		if len(paths) > 0 {
			return clipboardImagePastedMsg{paths: paths}
		}
		data, ext, imageErr := clipImageReader.ReadImage()
		if len(data) > 0 {
			path, werr := writeTempMediaFile(data, tmpDir, ext)
			return clipboardImagePastedMsg{paths: []string{path}, isTemp: werr == nil, err: werr}
		}
		if fileErr != nil {
			return clipboardImagePastedMsg{err: fileErr}
		}
		if imageErr != nil {
			return clipboardImagePastedMsg{err: imageErr}
		}
		str, err := clipboardRead()
		if err != nil || str == "" {
			return nil
		}
		return tea.PasteMsg{Content: str}
	}
}

func (m RootModel) handleClipboardImagePasted(msg clipboardImagePastedMsg) (RootModel, tea.Cmd) {
	if msg.err != nil {
		toast := func() tea.Msg {
			return StatusErrMsg{Text: "clipboard paste failed", Sev: components.SeverityWarning}
		}
		return m, tea.Batch(toast, readClipboardCmd())
	}
	if len(msg.paths) > 0 {
		if msg.isTemp {
			return m.stageTempAttachmentFromPaths(msg.paths)
		}
		return m.stageAttachmentsFromPaths(msg.paths)
	}
	return m, nil
}
