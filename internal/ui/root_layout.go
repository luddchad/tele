package ui

import (
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/layout"
)

// foldersSidebarW is the fixed width of the folders sidebar box (mirrors the
// literal used in root_view.go and the WindowSizeMsg handler).
const foldersSidebarW = 18

// paneLayout holds the on-screen content rectangles (inside the pane borders)
// of the main-screen panes. It is the single source of truth for pane geometry,
// shared by the resize plumbing and mouse hit-testing.
type paneLayout struct {
	hasFolders bool
	folders    components.Rect // valid only when hasFolders is true
	chatList   components.Rect
	messages   components.Rect // message-list sub-rect of the chat pane
	composer   components.Rect // composer sub-rect of the chat pane
	statusBar  components.Rect
}

// computeLayout returns the content rectangles of the main-screen panes for a
// terminal of the given size. composerHeight is the composer's visual height in
// rows. Each pane is drawn in a bordered box, so its content rect is inset by
// one cell on every side; the pane content height is height-3 (one status-bar
// row plus a top and bottom border).
func computeLayout(width, height, composerHeight int, folderBarVisible bool) paneLayout {
	return computeLayoutWithSidebar(width, height, composerHeight, folderBarVisible, false)
}

func computeLayoutWithSidebar(width, height, composerHeight int, folderBarVisible, sidebarHidden bool) paneLayout {
	contentH := height - 3
	if contentH < 0 {
		contentH = 0
	}
	msgH := contentH - composerHeight
	if msgH < 0 {
		msgH = 0
	}
	lay := paneLayout{
		hasFolders: folderBarVisible && !sidebarHidden,
		statusBar:  components.Rect{Top: height - 1, Left: 0, Height: 1, Width: width},
	}
	if sidebarHidden {
		chatInnerW := width - 2
		if chatInnerW < 0 {
			chatInnerW = 0
		}
		lay.messages = components.Rect{Top: 1, Left: 1, Height: msgH, Width: chatInnerW}
		lay.composer = components.Rect{Top: 1 + msgH, Left: 1, Height: composerHeight, Width: chatInnerW}
		return lay
	}
	if folderBarVisible {
		_, chatlistW, chatW := layout.SplitThree(width, foldersSidebarW, 0.30)
		chatListLeft := foldersSidebarW
		chatLeft := foldersSidebarW + chatlistW
		lay.folders = components.Rect{Top: 1, Left: 1, Height: contentH, Width: foldersSidebarW - 2}
		lay.chatList = components.Rect{Top: 1, Left: chatListLeft + 1, Height: contentH, Width: chatlistW - 2}
		lay.messages = components.Rect{Top: 1, Left: chatLeft + 1, Height: msgH, Width: chatW - 2}
		lay.composer = components.Rect{Top: 1 + msgH, Left: chatLeft + 1, Height: composerHeight, Width: chatW - 2}
	} else {
		leftW, rightW := layout.SplitHorizontal(width, height, 0.30)
		chatLeft := leftW
		lay.chatList = components.Rect{Top: 1, Left: 1, Height: contentH, Width: leftW - 2}
		lay.messages = components.Rect{Top: 1, Left: chatLeft + 1, Height: msgH, Width: rightW - 2}
		lay.composer = components.Rect{Top: 1 + msgH, Left: chatLeft + 1, Height: composerHeight, Width: rightW - 2}
	}
	return lay
}

func (m RootModel) currentLayout() paneLayout {
	return computeLayoutWithSidebar(m.width, m.height, m.chat.ComposerHeight(),
		m.hasVisibleFolders(), m.sidebarHidden)
}

func (m *RootModel) applyLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	lay := m.currentLayout()
	if lay.hasFolders && m.folderBar != nil {
		m.folderBar.SetSize(lay.folders.Width, lay.folders.Height)
	}
	if !m.sidebarHidden {
		m.chatList.SetSize(lay.chatList.Width, lay.chatList.Height)
		if m.forum != nil {
			m.forum.SetSize(lay.chatList.Width, lay.chatList.Height)
			m.syncTopicListWindow()
		}
		m.syncChatListWindow()
	}
	m.chat.SetSize(lay.messages.Width, lay.messages.Height+lay.composer.Height)
}
